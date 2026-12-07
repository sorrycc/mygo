package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// A TextBlock shows its paragraphs as one box of its height, which
// DrawBlocks paints, and keeps the rest of the text where it was; a gap
// puts room above its paragraph; both follow the signal giving them.
func TestTextBlocksAndGaps(t *testing.T) {
	s := NewSignal("one\ntwo\nthree\nfour\nfive")
	blocks := NewSignalFunc([]TextBlock{{First: 1, Last: 2, Height: 40}}, slices.Equal[[]TextBlock])
	gaps := NewSignalFunc([]TextGap{{Para: 4, Height: 12}}, slices.Equal[[]TextGap])
	var painted []TextBlock
	var area *TextAreaElement
	tt := NewTester(func() {
		area = TextAreaBase(s)
		area.TextBlocks(blocks).TextGaps(gaps).DrawBlocks(func(p *Painter, b TextBlock, r Rect) {
			painted = append(painted, b)
			if r.H != b.Height {
				t.Errorf("block %+v painted %v high", b, r.H)
			}
		})
		area.Style(style.Width(280), style.Height(300)).Label("Input")
	}, 300, 320)
	ed := editOf(t, tt, "Input")
	line := ed.paraTop(1)
	if got := ed.paraTop(3) - ed.paraTop(1); got != 40 {
		t.Errorf("the block takes %v, want 40", got)
	}
	if got := ed.paraTop(5) - ed.paraTop(4); got != line+12 {
		t.Errorf("the gapped line takes %v, want %v", got, line+12)
	}
	if len(painted) == 0 || painted[0] != (TextBlock{First: 1, Last: 2, Height: 40}) {
		t.Errorf("painted blocks %+v", painted)
	}
	blocks.Set(nil)
	gaps.Set(nil)
	tt.Frame()
	if got := ed.paraTop(5); got != 5*line {
		t.Errorf("without blocks and gaps the text is %v high, want %v", got, 5*line)
	}
}

// Hidden runes take no room, the caret still goes over them, and an
// object range takes its width, which DrawObjects paints at its rune.
func TestTextRangesHiddenAndObjects(t *testing.T) {
	s := NewSignal("**bold** x")
	var objects []int
	tt := NewTester(func() {
		TextAreaBase(s).TextRanges([]TextRange{
			{Start: 0, End: 2, Hidden: true},
			{Start: 6, End: 8, Hidden: true},
			{Start: 9, End: 10, ObjectWidth: 30, ObjectHeight: 10},
		}).DrawObjects(func(p *Painter, at int, r Rect) {
			objects = append(objects, at)
			if r.W != 30 || r.H != 10 {
				t.Errorf("object at %d is %vx%v", at, r.W, r.H)
			}
		}).Style(style.Width(280)).Label("Input")
	}, 300, 120)
	ed := editOf(t, tt, "Input")
	x0, _, _ := ed.caretXY(0)
	x2, _, _ := ed.caretXY(2)
	if x2-x0 > 0.01 {
		t.Errorf("the hidden marks take %v", x2-x0)
	}
	x9, _, _ := ed.caretXY(9)
	x10, _, _ := ed.caretXY(10)
	if x10-x9 != 30 {
		t.Errorf("the object takes %v, want 30", x10-x9)
	}
	if len(objects) != 1 || objects[0] != 9 {
		t.Errorf("objects painted at %v, want [9]", objects)
	}
}

// Underlines and strikethroughs follow the runs that set them, in their
// decoration color.
func TestTextRangeDecorations(t *testing.T) {
	deco := style.RGB(0, 200, 0)
	s := NewSignal("under strike")
	tt := NewTester(func() {
		TextAreaBase(s).TextRanges([]TextRange{
			{Start: 0, End: 5, Underline: true, DecorationColor: deco},
			{Start: 6, End: 12, Strikethrough: true, DecorationColor: deco},
		}).Style(style.Width(280)).Label("Input")
	}, 300, 120)
	if ops := fillsIn(tt, deco); len(ops) < 2 {
		t.Errorf("%d decoration lines, want 2", len(ops))
	}
}

// A text area bound to a ScrollState tells where it is scrolled, and
// scrolls where the state's ScrollTo asks.
func TestTextAreaTrackScroll(t *testing.T) {
	s := NewSignal(strings.Repeat("line\n", 200))
	st := NewScrollState()
	tt := NewTester(func() {
		TextAreaBase(s).TrackScroll(st).Style(style.Width(200), style.Height(100)).Label("Input")
	}, 220, 120)
	ed := editOf(t, tt, "Input")
	if st.Y() != 0 || st.MaxY() <= 0 {
		t.Fatalf("at the start Y %v MaxY %v", st.Y(), st.MaxY())
	}
	st.ScrollTo(0, 300)
	tt.Frame()
	tt.Frame()
	if ed.scrollY != 300 || st.Y() != 300 {
		t.Errorf("scrolled to %v, the state reads %v, want 300", ed.scrollY, st.Y())
	}
	tt.Scroll(Point{100, 50}, 0, 50)
	tt.Frame()
	if st.Y() != ed.scrollY || st.Y() == 300 {
		t.Errorf("after the wheel the state reads %v, the area is at %v", st.Y(), ed.scrollY)
	}
}

// Up from the first line of a paragraph with room above it goes to the
// paragraph above, not into the room.
func TestTextGapUp(t *testing.T) {
	s := NewSignal("one\ntwo")
	tt := NewTester(func() {
		TextAreaBase(s).TextGaps([]TextGap{{Para: 1, Height: 30}}).Style(style.Width(200), style.Height(200)).Label("Input")
	}, 220, 220)
	ed := editOf(t, tt, "Input")
	ed.caret, ed.anchor = 5, 5
	if got := ed.vertical(KeyUp); got != 1 {
		t.Errorf("Up from %q went to %d, want 1", "two", got)
	}
}

// AfterInput runs after the handlers of each input event: the click's
// press and release, and the move before them.
func TestAfterInput(t *testing.T) {
	var order []string
	tt := NewTester(func() {
		AfterInput(func() { order = append(order, "after") })
		Button("Go").OnClick(func() { order = append(order, "click") })
	}, 200, 100)
	tt.Click("Go")
	if i := slices.Index(order, "click"); i < 0 || i == len(order)-1 || order[i+1] != "after" {
		t.Errorf("ran %v", order)
	}
}

// OnInput sees a text area's keys and presses before it, and takes those
// it returns true for: a press it takes sends it the moves and release.
func TestOnInput(t *testing.T) {
	s := NewSignal("abc")
	var seen []InputKind
	takeA := true
	tt := NewTester(func() {
		Box().OnInput(func(ev InputEvent) bool {
			seen = append(seen, ev.Kind)
			switch ev.Kind {
			case InputKeyDown:
				return ev.Key == KeyA && takeA
			case InputPointerDown:
				return ev.Button == 1
			}
			return false
		}).Children(func() {
			TextAreaBase(s).Style(style.Width(200), style.Height(80)).Label("Input")
		})
	}, 220, 100)
	tt.Click("Input")
	tt.Type("x")
	if s.Peek() != "abcx" && s.Peek() != "xabc" {
		t.Errorf("typed into %q", s.Peek())
	}
	seen = seen[:0]
	before := s.Peek()
	tt.Key(0, KeyA)
	tt.Type("a")
	if !slices.Contains(seen, InputKeyDown) {
		t.Errorf("saw %v", seen)
	}
	if strings.Count(s.Peek(), "a") != strings.Count(before, "a")+1 {
		t.Errorf("after the key taken and the text typed: %q", s.Peek())
	}
}
