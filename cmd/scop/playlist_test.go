package main

import (
	"slices"
	"testing"
)

func TestPlaylist(t *testing.T) {
	p := playlist{paths: []string{"a", "b", "c"}}
	p.show("b")
	if got, _ := p.next(""); got != "c" {
		t.Errorf("next = %q, want c", got)
	}
	if got, _ := p.next("c"); got != "a" {
		t.Errorf("next after a pending c = %q, want a", got)
	}
	p.show("b")
	if len(p.paths) != 3 {
		t.Errorf("showing a listed model grew the list: %v", p.paths)
	}
	p.remove("a")
	if !slices.Equal(p.paths, []string{"b", "c"}) || p.paths[p.cur] != "b" {
		t.Errorf("after remove: %v cur=%d", p.paths, p.cur)
	}
	p.remove("b")
	p.remove("nope")
	if len(p.paths) != 2 {
		t.Errorf("removed the model on screen: %v", p.paths)
	}
	p.remove("c")
	if _, ok := p.next(""); ok {
		t.Error("next on a single entry should report false")
	}
}
