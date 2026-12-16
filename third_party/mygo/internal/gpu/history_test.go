package gpu

import (
	"image"
	"testing"
)

func TestHistoryOfBufferAges(t *testing.T) {
	a, b, c := image.Rect(0, 0, 10, 10), image.Rect(100, 0, 110, 10), image.Rect(0, 100, 10, 110)
	var h History
	if _, ok := h.Since(1); ok {
		t.Error("knows the changes before any frame")
	}
	h.Add(nil, true)
	h.Add([]image.Rectangle{a}, false)
	h.Add([]image.Rectangle{b}, false)
	h.Add([]image.Rectangle{c}, false)
	for age, want := range map[int][]image.Rectangle{1: {c}, 2: {b, c}, 3: {a, b, c}} {
		got, ok := h.Since(age)
		if !ok || len(got) != len(want) {
			t.Fatalf("age %d: %v, %v, want %v", age, got, ok, want)
		}
		for _, r := range want {
			if !within([]image.Rectangle{r}, got) {
				t.Errorf("age %d lacks %v: %v", age, r, got)
			}
		}
	}
	for _, age := range []int{-1, 0, 4, 5, 100} { // unknown, or past a frame drawn whole
		if got, ok := h.Since(age); ok {
			t.Errorf("age %d: %v, want unknown", age, got)
		}
	}
	h.Reset()
	if _, ok := h.Since(1); ok {
		t.Error("knows the changes of buffers gone")
	}
}
