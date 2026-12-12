package main

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func scrape(url string) ([]byte, error) {
	res, err := http.Get(url) //nolint:gosec // the operator names the address
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", url, res.StatusCode)
	}
	return io.ReadAll(res.Body)
}

// series names a tick series: its map, and a region's channel after it.
func series(labels map[string]string) string {
	if c := labels["channel"]; c != "" && c != "0" {
		return labels["map"] + "/" + c
	}
	return labels["map"]
}

func report(ops string) error {
	raw, err := scrape(ops + "/metrics")
	if err != nil {
		return err
	}
	return render(os.Stdout, raw)
}

// labelsOf is a series' labels by name.
func labelsOf(m *dto.Metric) map[string]string {
	labels := make(map[string]string, len(m.GetLabel()))
	for _, l := range m.GetLabel() {
		labels[l.GetName()] = l.GetValue()
	}
	return labels
}

// histOf is a histogram as quantile reads it: its buckets cumulative by upper bound, with one for +Inf.
func histOf(h *dto.Histogram) *hist {
	out := newHist()
	out.count, out.sum = float64(h.GetSampleCount()), h.GetSampleSum()
	for _, b := range h.GetBucket() {
		out.buckets[b.GetUpperBound()] += float64(b.GetCumulativeCount())
	}
	if _, ok := out.buckets[math.Inf(1)]; !ok {
		out.buckets[math.Inf(1)] = out.count // the exposition may leave the +Inf bucket to the count
	}
	return out
}

// add folds another series of the same histogram in.
func (h *hist) add(o *hist) {
	h.count += o.count
	h.sum += o.sum
	for le, c := range o.buckets {
		h.buckets[le] += c
	}
}

// render prints the tick percentiles by map, the item grants' batches and transactions, and the players online, from a scrape of /metrics.
func render(w io.Writer, raw []byte) error {
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(strings.NewReader(string(raw)))
	if err != nil {
		return fmt.Errorf("the metrics are not in the text format: %w", err)
	}
	byMap := map[string]*hist{}
	for _, m := range families["finga_tick_duration_seconds"].GetMetric() {
		name := series(labelsOf(m))
		if byMap[name] == nil {
			byMap[name] = newHist()
		}
		byMap[name].add(histOf(m.GetHistogram()))
	}
	overruns := map[string]float64{}
	for _, m := range families["finga_tick_overruns_total"].GetMetric() {
		overruns[series(labelsOf(m))] = m.GetCounter().GetValue()
	}
	batches := newHist() // drops per grant call
	for _, m := range families["finga_item_calls_batch_size"].GetMetric() {
		batches.add(histOf(m.GetHistogram()))
	}
	grants := newHist() // the item module's AddMany transactions
	for _, m := range families["finga_db_tx_duration_seconds"].GetMetric() {
		if l := labelsOf(m); l["module"] == "item" && l["operation"] == "AddMany" {
			grants.add(histOf(m.GetHistogram()))
		}
	}
	if m := families["finga_players_online"].GetMetric(); len(m) > 0 {
		fmt.Fprintf(w, "finga_players_online %s\n", strconv.FormatFloat(m[0].GetGauge().GetValue(), 'f', -1, 64))
	}
	all := newHist()
	names := make([]string, 0, len(byMap))
	for name, h := range byMap {
		names = append(names, name)
		all.add(h)
	}
	sort.Strings(names)
	line := func(name string, h *hist) {
		fmt.Fprintf(
			w,
			"%-8s ticks %8.0f  p50 %s  p99 %s  overruns %.0f\n",
			name,
			h.count,
			percentile(h, 0.50),
			percentile(h, 0.99),
			overruns[name],
		)
	}
	for _, name := range names {
		line(name, byMap[name])
	}
	line("all", all)
	if batches.count > 0 {
		fmt.Fprintf(
			w,
			"\ngrant calls %.0f  drops per call: mean %.2f  p50 %s  p95 %s  max %s\n",
			batches.count,
			batches.sum/batches.count,
			drops(batches.quantile(0.50)),
			drops(batches.quantile(0.95)),
			drops(batches.quantile(1)),
		)
	}
	if grants.count > 0 {
		fmt.Fprintf(
			w,
			"item AddMany transactions %.0f  p50 %s  p99 %s\n",
			grants.count,
			percentile(grants, 0.50),
			percentile(grants, 0.99),
		)
	}
	return nil
}

// hist is a Prometheus histogram as /metrics shows it.
type hist struct {
	buckets map[float64]float64 // le → cumulative count
	count   float64
	sum     float64
}

func newHist() *hist { return &hist{buckets: map[float64]float64{}} }

// quantile interpolates within the bucket that crosses the rank, as histogram_quantile does; over is a rank past the last finite bound, which v then is.
func (h *hist) quantile(q float64) (v, bound float64, over, ok bool) {
	if h.count == 0 {
		return 0, 0, false, false
	}
	les := make([]float64, 0, len(h.buckets))
	for le := range h.buckets {
		les = append(les, le)
	}
	sort.Float64s(les)
	rank := q * h.count
	prevLE, prevCount := 0.0, 0.0
	for _, le := range les {
		c := h.buckets[le]
		if c >= rank {
			if math.IsInf(le, 1) {
				return prevLE, prevLE, true, true
			}
			frac := 0.0
			if c > prevCount {
				frac = (rank - prevCount) / (c - prevCount)
			}
			return prevLE + (le-prevLE)*frac, le, false, true
		}
		prevLE, prevCount = le, c
	}
	return 0, 0, false, false
}

// percentile is a quantile of seconds, in milliseconds.
func percentile(h *hist, q float64) string {
	v, bound, over, ok := h.quantile(q)
	switch {
	case !ok:
		return "n/a"
	case over:
		return fmt.Sprintf("> %.1f ms", v*1000)
	}
	return fmt.Sprintf("%.2f ms (bucket ≤ %s ms)", v*1000, strconv.FormatFloat(math.Round(bound*1e6)/1e3, 'f', -1, 64))
}

// drops is a quantile of drops per call as its bucket: a count interpolated within a bucket, as from 0 in the first, could read as a call with no drop.
func drops(v, bound float64, over, ok bool) string {
	switch {
	case !ok:
		return "n/a"
	case over:
		return fmt.Sprintf("> %.0f", v)
	}
	return fmt.Sprintf("≤ %.0f", bound)
}
