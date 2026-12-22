package window

import "testing"

func TestMostOverlap(t *testing.T) {
	screens := []rect{{0, 0, 1920, 1080}, {1920, 0, 2560, 1440}}
	for _, c := range []struct {
		win  rect
		want int
	}{
		{rect{100, 100, 800, 600}, 0},
		{rect{1800, 100, 800, 600}, 1},
		{rect{-5000, 0, 800, 600}, -1},
	} {
		if got := mostOverlap(c.win, screens); got != c.want {
			t.Errorf("mostOverlap(%v) = %d, want %d", c.win, got, c.want)
		}
	}
}
