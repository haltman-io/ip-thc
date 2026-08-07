package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStringSetAdd(t *testing.T) {
	s := NewStringSet()
	if !s.Add("a") {
		t.Fatal("first Add should return true")
	}
	if s.Add("a") {
		t.Fatal("duplicate Add should return false")
	}
	if s.Add("b") {
		// ok
	}
	if s.Len() != 2 {
		t.Fatalf("expected len 2, got %d", s.Len())
	}
}

func TestStringSetItems(t *testing.T) {
	s := NewStringSet()
	for _, v := range []string{"x", "y", "z"} {
		s.Add(v)
	}
	items := s.Items()
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	seen := map[string]bool{}
	for _, it := range items {
		seen[it] = true
	}
	for _, v := range []string{"x", "y", "z"} {
		if !seen[v] {
			t.Errorf("missing %q in items", v)
		}
	}
}

func TestWriteLinesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")

	if err := WriteLinesFile(path, []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "b\na\n" {
		t.Fatalf("unexpected file content: %q", string(b))
	}
}
