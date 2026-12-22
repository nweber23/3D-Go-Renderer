package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetch(t *testing.T) {
	const body, sum = "abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/abc" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "abc")

	for range 2 {
		if err := fetch(srv.Client(), srv.URL+"/abc", path, sum); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != body || requests != 1 {
		t.Errorf("content %q after %d requests, want %q after 1", got, requests, body)
	}
	if err := fetch(srv.Client(), srv.URL+"/abc", filepath.Join(dir, "bad"), "00"); err == nil {
		t.Error("want a checksum error")
	}
	if err := fetch(srv.Client(), srv.URL+"/no", filepath.Join(dir, "no"), sum); err == nil {
		t.Error("want an HTTP error")
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("failed downloads left files behind: %v", left)
	}
}
