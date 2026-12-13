package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The tool writes a file for each domain, removes only the JSON files it had written before, and writes nothing for data the loader refuses.
func TestEachDomainIsWrittenAndOnlyItsOwnFilesAreReplaced(t *testing.T) {
	out := t.TempDir()
	for _, name := range []string{"stale.json", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := run("../../../data", out); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	want := []string{
		"actions.json",
		"economy.json",
		"enhance.json",
		"exp-curve.json",
		"interest.json",
		"keep.txt",
		"limits.json",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("wrote %v, want %v", got, want)
	}
}

func TestBadDataWritesNothing(t *testing.T) {
	out := t.TempDir()
	if err := run(t.TempDir(), out); err == nil {
		t.Fatal("an empty data folder was accepted")
	}
	if err := run("../../../data", ""); err == nil {
		t.Fatal("no -out was accepted")
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("wrote %d files for data the loader refused", len(entries))
	}
}
