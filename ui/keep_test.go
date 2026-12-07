package ui

import (
	"slices"
	"testing"
)

func TestKeepHoldsAcrossDynamicRuns(t *testing.T) {
	tick := NewSignal(0)
	draft := NewSignal("")
	made := 0
	tt := NewTester(func() {
		c := Current()
		AfterInput(func() { c.Post(func() { tick.Set(tick.Peek() + 1) }) })
		Dynamic(func() {
			n := tick.Get()
			Column().Children(func() {
				Textf("run %d", n)
				Keep("draft", func() Element {
					made++
					return TextInput(draft).Label("Draft")
				})
			})
		})
	}, 300, 200)
	if err := tt.Click("Draft"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("hello")
	tt.Frame()
	tt.Type(" world")
	tt.Frame()
	if got := draft.Peek(); got != "hello world" {
		t.Errorf("draft = %q, want %q: the field lost its caret or focus", got, "hello world")
	}
	if made != 1 {
		t.Errorf("the field was made %d times, want once", made)
	}
	if tick.Peek() < 2 {
		t.Fatalf("the part was made anew %d times: the test shows nothing", tick.Peek())
	}
	if !tt.Focused("Draft") {
		t.Error("the field lost the focus")
	}
}

func TestKeepLetsGoOfWhatNoRunKept(t *testing.T) {
	show := NewSignal(true)
	cleaned := 0
	tt := NewTester(func() {
		Dynamic(func() {
			if show.Get() {
				Keep("x", func() Element {
					OnCleanup(func() { cleaned++ })
					return Text("kept")
				})
			}
		})
	}, 200, 100)
	tt.Frame()
	show.Set(false)
	tt.Frame()
	if cleaned != 1 {
		t.Errorf("cleaned = %d, want 1: what Keep made outlived its element", cleaned)
	}
	if slices.Contains(tt.Texts(), "kept") {
		t.Error("the element no run kept still shows")
	}
}
