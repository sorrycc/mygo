package ui

import (
	"slices"
	"testing"
	"time"
)

// remadeEachInput is a view whose Dynamic makes its button anew after
// each input, as an app keeping its state outside signals does.
func remadeEachInput(clicks *int) func() {
	return func() {
		tick := NewSignal(0)
		c := Current()
		AfterInput(func() { c.Post(func() { tick.Set(tick.Peek() + 1) }) })
		Dynamic(func() {
			tick.Get()
			Row().Children(func() {
				Text("x")
				Button("Go").OnClick(func() { *clicks++ })
			})
		})
	}
}

func TestDynamicCarriesPress(t *testing.T) {
	clicks := 0
	tt := NewTester(remadeEachInput(&clicks), 200, 100)
	r, _ := tt.Find("Go")
	tt.PressButton(r.Center(), 0, 1)
	tt.Frame()
	tt.ReleaseButton(r.Center(), 0)
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1: the press was lost with the button it pressed", clicks)
	}
}

func TestDynamicCarriesFocus(t *testing.T) {
	clicks := 0
	tt := NewTester(remadeEachInput(&clicks), 200, 100)
	tt.Key(0, KeyTab)
	tt.Frame()
	if !tt.Focused("Go") {
		t.Fatal("Tab did not focus the button")
	}
	tt.Key(0, KeySpace)
	tt.Frame()
	if !tt.Focused("Go") {
		t.Fatal("the focus was lost with the button that had it")
	}
	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1", clicks)
	}
}

func TestDynamicCarriesTooltip(t *testing.T) {
	tick := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			tick.Get()
			Row().Children(func() {
				Text("x")
				Button("Go").Tooltip("Goes on")
			})
		})
	}, 300, 200)
	if err := tt.Hover("Go"); err != nil {
		t.Fatal(err)
	}
	// Frames keep making the button anew while the pointer rests on it.
	for range 20 {
		tick.Set(tick.Peek() + 1)
		tt.Advance(100 * time.Millisecond)
	}
	if !slices.Contains(tt.Texts(), "Goes on") {
		t.Fatalf("the tip of a button made anew each frame never showed: %q", tt.Texts())
	}
}
