package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractEmbeddedUI(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "ui")
	index, err := extractEmbeddedUI(dest)
	if err != nil {
		t.Fatalf("extractEmbeddedUI: %v", err)
	}
	if want := filepath.Join(dest, "index.html"); index != want {
		t.Fatalf("index path = %q, want %q", index, want)
	}
	for _, rel := range []string{"index.html", "css/app.css", "js/app.js"} {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read extracted %s: %v", rel, err)
		}
		want, err := embeddedUI.ReadFile("ui/" + rel)
		if err != nil {
			t.Fatalf("read embedded %s: %v", rel, err)
		}
		if string(got) != string(want) {
			t.Fatalf("extracted %s differs from embedded copy", rel)
		}
	}
	// Second extraction (files already present and identical) must succeed.
	if _, err := extractEmbeddedUI(dest); err != nil {
		t.Fatalf("second extractEmbeddedUI: %v", err)
	}
}
