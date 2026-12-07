package ui

import (
	"slices"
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
