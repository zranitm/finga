package clientview_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"finga/internal/shared/gamedata/clientview"
	"finga/internal/shared/gamedata/load"
)

var update = flag.Bool("update", false, "rewrite testdata from the shipped data")

// Each domain's JSON is pinned as the loader builds it from the shipped data: a tuning change shows here as a changed number, which -update takes, and a change to a view shows as a changed shape.
func TestEachDomainIsWrittenAsTheLoaderBuildsIt(t *testing.T) {
	d, err := load.Dir("../../../../data")
	if err != nil {
		t.Fatal(err)
	}
	for _, dom := range clientview.Domains(d) {
		t.Run(dom.Name, func(t *testing.T) {
			raw, err := json.MarshalIndent(dom.Value, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, '\n')
			path := filepath.Join("testdata", dom.Name+".json")
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, raw, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v; run with -update after a deliberate change", err)
			}
			if !bytes.Equal(raw, want) {
				t.Fatalf("%s differs from its golden; run with -update after a deliberate change:\n%s", dom.Name, raw)
			}
		})
	}
}
