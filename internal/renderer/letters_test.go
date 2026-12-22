package renderer

import "testing"

func TestEveryListedGlyphIsDrawn(t *testing.T) {
	for _, c := range glyphOrder {
		art, ok := glyphArt[c]
		if !ok && c != ' ' {
			t.Errorf("no art for %q", c)
		}
		for _, row := range art {
			if ok && len(row) != 8 {
				t.Errorf("%q: row %q is not 8 wide", c, row)
			}
		}
	}
	for c := byte('A'); c <= 'Z'; c++ {
		if glyphOrder[glyphColumn(c)] != c {
			t.Errorf("%q is missing from the atlas", c)
		}
	}
}
