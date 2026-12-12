package main

import (
	"bytes"
	"strings"
	"testing"
)

const exposition = `# HELP finga_tick_duration_seconds How long a tick took.
# TYPE finga_tick_duration_seconds histogram
finga_tick_duration_seconds_bucket{map="willowmere",channel="0",le="0.0005"} 90
finga_tick_duration_seconds_bucket{map="willowmere",channel="0",le="0.001"} 99
finga_tick_duration_seconds_bucket{map="willowmere",channel="0",le="+Inf"} 100
finga_tick_duration_seconds_sum{map="willowmere",channel="0"} 0.03
finga_tick_duration_seconds_count{map="willowmere",channel="0"} 100
finga_tick_duration_seconds_bucket{map="a,b}=c \"quoted\"",channel="2",le="0.0005"} 10
finga_tick_duration_seconds_bucket{map="a,b}=c \"quoted\"",channel="2",le="+Inf"} 10
finga_tick_duration_seconds_sum{map="a,b}=c \"quoted\"",channel="2"} 0.001
finga_tick_duration_seconds_count{map="a,b}=c \"quoted\"",channel="2"} 10
# TYPE finga_tick_overruns_total counter
finga_tick_overruns_total{map="willowmere",channel="0"} 3
# TYPE finga_item_calls_batch_size histogram
finga_item_calls_batch_size_bucket{le="1"} 8
finga_item_calls_batch_size_bucket{le="32"} 9
finga_item_calls_batch_size_bucket{le="+Inf"} 10
finga_item_calls_batch_size_sum 14
finga_item_calls_batch_size_count 10
# TYPE finga_db_tx_duration_seconds histogram
finga_db_tx_duration_seconds_bucket{module="item",operation="AddMany",le="0.01"} 5
finga_db_tx_duration_seconds_bucket{module="item",operation="AddMany",le="+Inf"} 5
finga_db_tx_duration_seconds_sum{module="item",operation="AddMany"} 0.02
finga_db_tx_duration_seconds_count{module="item",operation="AddMany"} 5
finga_db_tx_duration_seconds_bucket{module="character",operation="Create",le="0.01"} 99
finga_db_tx_duration_seconds_bucket{module="character",operation="Create",le="+Inf"} 99
finga_db_tx_duration_seconds_sum{module="character",operation="Create"} 0.5
finga_db_tx_duration_seconds_count{module="character",operation="Create"} 99
# TYPE finga_players_online gauge
finga_players_online 17
`

func TestTheReportReadsTheExpositionAsPrometheusWritesIt(t *testing.T) {
	var out bytes.Buffer
	if err := render(&out, []byte(exposition)); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"finga_players_online 17\n",
		"willowmere ticks      100  p50 0.28 ms (bucket ≤ 0.5 ms)  p99 1.00 ms (bucket ≤ 1 ms)  overruns 3\n",
		`a,b}=c "quoted"/2 ticks       10`, // a label holding a comma, a brace, an equals sign and quotes, with its channel
		"all      ticks      110",
		"grant calls 10  drops per call: mean 1.40  p50 ≤ 1  p95 > 32  max > 32", // one call dropped more than the last bucket holds, which only the +Inf count says
		"item AddMany transactions 5",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "transactions 99") || strings.Contains(got, "transactions 104") {
		t.Errorf("another module's transactions counted as the item module's grants:\n%s", got)
	}
}

func TestTheReportRefusesWhatIsNotTheTextFormat(t *testing.T) {
	if err := render(&bytes.Buffer{}, []byte("<html>502 Bad Gateway</html>")); err == nil {
		t.Fatal("a proxy's error page was read as metrics")
	}
}
