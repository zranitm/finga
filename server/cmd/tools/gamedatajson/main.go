// Command gamedatajson writes the game data as the client reads it, one JSON file per domain, from what the server's
// loader builds, so the client parses no YAML of its own (npm run gamedata).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"finga/internal/shared/gamedata/clientview"
	"finga/internal/shared/gamedata/load"
)

func main() {
	data := flag.String("data", "data", "the data folder")
	out := flag.String("out", "", "the folder to write each domain's <name>.json in")
	flag.Parse()
	if err := run(*data, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gamedatajson:", err)
		os.Exit(1)
	}
}

// run checks the data as the server loads it, then writes each domain to out, whose own files it empties first.
func run(dataDir, out string) error {
	if out == "" {
		return fmt.Errorf("-out is required")
	}
	d, err := load.Dir(dataDir)
	if err != nil {
		return err
	}
	stale, err := filepath.Glob(filepath.Join(out, "*.json"))
	if err != nil {
		return err
	}
	for _, f := range stale { // only its own files: -out may name a folder with others in it
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, dom := range clientview.Domains(d) {
		raw, err := json.Marshal(dom.Value)
		if err != nil {
			return fmt.Errorf("%s: %w", dom.Name, err)
		}
		path := filepath.Join(out, dom.Name+".json")
		if err := os.WriteFile(path, append(bytes.TrimSpace(raw), '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}
