package main

import "slices"

// playlist is the set of models Tab cycles through.
type playlist struct {
	paths []string
	cur   int // index of the model on screen
}

// next returns the path after from, or after the model on screen when from
// is not listed. It reports false when there is nothing else to show.
func (p *playlist) next(from string) (string, bool) {
	i := slices.Index(p.paths, from)
	if i < 0 {
		i = p.cur
	}
	if len(p.paths) < 2 {
		return "", false
	}
	return p.paths[(i+1)%len(p.paths)], true
}

// show marks path as on screen, listing it first if it is new.
func (p *playlist) show(path string) {
	i := slices.Index(p.paths, path)
	if i < 0 {
		i = len(p.paths)
		p.paths = append(p.paths, path)
	}
	p.cur = i
}

// remove forgets a model that failed to load. The one on screen stays.
func (p *playlist) remove(path string) {
	i := slices.Index(p.paths, path)
	if i < 0 || i == p.cur {
		return
	}
	p.paths = slices.Delete(p.paths, i, i+1)
	if i < p.cur {
		p.cur--
	}
}
