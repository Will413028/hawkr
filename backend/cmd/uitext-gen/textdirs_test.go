package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTextDirsIncludeModulesAndTheHTTPLayerSetOnly(t *testing.T) {
	root := t.TempDir()
	want := []string{
		"backend/internal/modules/cart/internal/text",
		"backend/internal/httpapi/rpc/internal/text",
	}
	others := []string{
		"backend/internal/httpapi/catalog/internal/text",
		"backend/internal/platform/internal/text",
	}
	for _, d := range append(append([]string{}, want...), others...) {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirs, err := textDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range dirs {
		rel, err := filepath.Rel(root, d)
		if err != nil {
			t.Fatal(err)
		}
		got[filepath.ToSlash(rel)] = true
	}
	if len(got) != len(want) {
		t.Fatalf("文字目錄 = %v，預期只有 %v", got, want)
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("缺 %s", w)
		}
	}
}

func TestTextDirsSkipTheHTTPLayerSetWhenAbsent(t *testing.T) {
	dirs, err := textDirs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 0 {
		t.Fatalf("文字目錄 = %v，預期空", dirs)
	}
}
