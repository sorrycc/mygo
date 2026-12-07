package ui

import (
	"slices"
	"sort"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TextBlock shows paragraphs First to Last of a text area, its lines, as
// one box Height high in place of their text, which DrawBlocks paints, as
// a live preview of Markdown shows a table it renders. Their text takes no
// room, while the caret and the selection still go over it. A Height of 0
// collapses them, as a fold does.
type TextBlock struct {
	First, Last int
	Height      float32
}

// TextGap puts Height of room above paragraph Para of a text area, its
// text below it, as a document leaves above a heading. The room is the
// paragraph's: the caret and the selection go over its text alone, and a
// click in the room lands on its first line.
type TextGap struct {
	Para   int
	Height float32
}

// areaExtras are a text area's blocks and gaps, sorted and apart, and how
// it paints them and its inline objects.
type areaExtras struct {
	blockCalls [][]TextBlock
	gapCalls   [][]TextGap
	blocks     []TextBlock
	gaps       []TextGap
	blockFn    func(p *Painter, b TextBlock, r Rect)
	objectFn   func(p *Painter, at int, r Rect)
}

func (ed *textEdit) extras() *areaExtras {
	if ed.ex == nil {
		ed.ex = &areaExtras{}
	}
	return ed.ex
}

// TextBlocks shows runs of the area's paragraphs as boxes: a list, or a
// function, signal or memo giving it, which the area follows. Calls add
// up; a block that overlaps one given before it is left out.
func (t *TextAreaElement) TextBlocks[V ListValue[TextBlock]](v V) *TextAreaElement {
	ed := t.ed
	ex := ed.extras()
	call := len(ex.blockCalls)
	ex.blockCalls = append(ex.blockCalls, nil)
	bindItems(v, func(list []TextBlock) {
		if ed.e.n(ed.id).flags&flagRemoved != 0 {
			return
		}
		ex.blockCalls[call] = append(ex.blockCalls[call][:0], list...)
		ex.blocks = ex.blocks[:0]
		for _, c := range ex.blockCalls {
			for _, b := range c {
				if b.Last < b.First || b.First < 0 {
					continue
				}
				k := sort.Search(len(ex.blocks), func(i int) bool { return ex.blocks[i].First > b.Last })
				if k > 0 && ex.blocks[k-1].Last >= b.First {
					continue
				}
				ex.blocks = slices.Insert(ex.blocks, k, b)
			}
		}
		ed.extrasChanged()
	})
	return t
}

// TextGaps puts room above paragraphs of the area: a list, or a function,
// signal or memo giving it, which the area follows. Calls add up; a gap
// for a paragraph that has one is left out, as is one for a paragraph of
// a TextBlock.
func (t *TextAreaElement) TextGaps[V ListValue[TextGap]](v V) *TextAreaElement {
	ed := t.ed
	ex := ed.extras()
	call := len(ex.gapCalls)
	ex.gapCalls = append(ex.gapCalls, nil)
	bindItems(v, func(list []TextGap) {
		if ed.e.n(ed.id).flags&flagRemoved != 0 {
			return
		}
		ex.gapCalls[call] = append(ex.gapCalls[call][:0], list...)
		ex.gaps = ex.gaps[:0]
		for _, c := range ex.gapCalls {
			for _, g := range c {
				if g.Para < 0 || g.Height <= 0 {
					continue
				}
				k := sort.Search(len(ex.gaps), func(i int) bool { return ex.gaps[i].Para >= g.Para })
				if k < len(ex.gaps) && ex.gaps[k].Para == g.Para {
					continue
				}
				ex.gaps = slices.Insert(ex.gaps, k, g)
			}
		}
		ed.extrasChanged()
	})
	return t
}

// DrawBlocks paints the TextBlocks of the area that show with p, after
// the text before them: fn gets each and its box, in window DIPs, as wide
// as the area's content. fn only paints: it does not track signals.
func (t *TextAreaElement) DrawBlocks(fn func(p *Painter, b TextBlock, r Rect)) *TextAreaElement {
	t.ed.extras().blockFn = fn
	t.ed.e.mark(t.ed.id, dirtyPaint)
	return t
}

// DrawObjects paints the inline objects of the area's TextRanges
// (TextRange.ObjectWidth) that show with p: fn gets the rune of each, in
// the text, and its box, in window DIPs. fn only paints: it does not track
// signals.
func (t *TextAreaElement) DrawObjects(fn func(p *Painter, at int, r Rect)) *TextAreaElement {
	t.ed.extras().objectFn = fn
	t.ed.e.mark(t.ed.id, dirtyPaint)
	return t
}

// TextAnchorCaret returns the selection of the area as offsets in runes
// into its text, from where it was started to its caret: the anchor is
// after the caret when the selection was made backwards.
func (t *TextAreaElement) TextAnchorCaret() (anchor, caret int) { return t.ed.anchor, t.ed.caret }

// TextAnchorCaret returns the selection of the input as TextAreaElement's
// does.
func (t *TextInputElement) TextAnchorCaret() (anchor, caret int) { return t.ed.anchor, t.ed.caret }

// Caret returns where the caret before rune i of the text stands, in the
// area's content as Top measures it, and how high it is, as the area lays
// the text out: in a text of mixed fonts, where a block cursor or a mark
// goes. It lays the line out if the area has not; ok is false before the
// area was first laid out.
func (l TextLines) Caret(i int) (x, y, h float32, ok bool) {
	ed := l.ed
	if ed == nil || ed.width < 0 || len(ed.paras) == 0 {
		return 0, 0, 0, false
	}
	x, y, h = ed.caretXY(max(0, min(i, ed.n())))
	return x, y, h, true
}

// extrasChanged lays out anew the paragraphs whose block or gap changed.
func (ed *textEdit) extrasChanged() {
	for k := range ed.paras {
		pa := &ed.paras[k]
		if !pa.ok {
			continue
		}
		blk, in := ed.blockHeight(k)
		if in != pa.inBlk || blk != pa.blk || ed.gapAbove(k) != pa.gap {
			pa.ok = false
		}
	}
	ed.reindex()
	ed.geo++
	ed.e.mark(ed.id, dirtyLayout|dirtyPaint)
}

// blockAt returns the TextBlock holding paragraph p.
func (ed *textEdit) blockAt(p int) (int, bool) {
	if ed.ex == nil {
		return 0, false
	}
	bs := ed.ex.blocks
	k := sort.Search(len(bs), func(i int) bool { return bs[i].Last >= p })
	if k < len(bs) && bs[k].First <= p {
		return k, true
	}
	return 0, false
}

// blockHeight returns how high paragraph p shows as of a TextBlock: the
// block's height for its first, 0 for the others.
func (ed *textEdit) blockHeight(p int) (float32, bool) {
	k, ok := ed.blockAt(p)
	if !ok {
		return 0, false
	}
	if b := ed.ex.blocks[k]; b.First == p {
		return max(b.Height, 0), true
	}
	return 0, true
}

// gapAbove returns the room above paragraph p (TextGaps), 0 for none.
func (ed *textEdit) gapAbove(p int) float32 {
	if ed.ex == nil {
		return 0
	}
	gs := ed.ex.gaps
	k := sort.Search(len(gs), func(i int) bool { return gs[i].Para >= p })
	if k < len(gs) && gs[k].Para == p {
		if _, in := ed.blockAt(p); !in {
			return gs[k].Height
		}
	}
	return 0
}

// collapsedLayout returns a copy of l whose lines take no room but the first,
// h high, as a paragraph of a TextBlock shows.
func collapsedLayout(l *text.Layout, h float32) *text.Layout {
	c := *l
	c.Lines = slices.Clone(l.Lines)
	for i := range c.Lines {
		line := &c.Lines[i]
		line.Y, line.Height, line.Baseline, line.Ascent, line.Descent = 0, 0, 0, 0, 0
	}
	if len(c.Lines) > 0 {
		c.Lines[0].Height, c.Lines[0].Ascent = h, h
	}
	c.Height = h
	return &c
}

// lowered returns a copy of l with gap of room above its first line, its
// lines and glyphs moved down by it, as a paragraph with a TextGap shows.
func lowered(l *text.Layout, gap float32) *text.Layout {
	c := *l
	c.Lines = slices.Clone(l.Lines)
	for i := range c.Lines {
		line := &c.Lines[i]
		line.Y += gap
		line.Baseline += gap
	}
	c.Height += gap
	return &c
}

// paintExtras paints the decorations of the ranges of paragraph k, laid
// out in l at (x, y), its inline objects and its block.
func (ed *textEdit) paintExtras(p *Painter, k int, l *text.Layout, rp *rangePaint, x, y float32, color style.Color) {
	if rp != nil {
		rp.decorations(p, l, x, y, color)
	}
	ex := ed.ex
	if ex == nil {
		return
	}
	if ex.objectFn != nil && rp != nil {
		a, _ := ed.edges(k)
		for li := range l.Lines {
			line := &l.Lines[li]
			for _, g := range line.Glyphs {
				if !g.Object || g.Advance <= hiddenWidth*2 {
					continue
				}
				r := rp.objectAt(g.Cluster)
				if r == nil {
					continue
				}
				box := Rect{x + g.X, y + line.Baseline - r.ObjectHeight, g.Advance, r.ObjectHeight + r.ObjectDescent}
				ex.objectFn(p, a+ed.textIndex(k, g.Cluster), box)
			}
		}
	}
	if ex.blockFn != nil {
		if i, ok := ed.blockAt(k); ok && ex.blocks[i].First == k {
			ex.blockFn(p, ex.blocks[i], Rect{x, y, ed.width, l.Height})
		}
	}
}

// textIndex returns the rune of paragraph k's text at rune i of its
// layout, which may hold an input method's composition.
func (ed *textEdit) textIndex(k, i int) int {
	if ed.composing != "" && k == ed.paraOf(ed.caret) {
		at := ed.caret - ed.start(k)
		if n := len([]rune(ed.composing)); i >= at+n {
			return i - n
		} else if i > at {
			return at
		}
	}
	return i
}

// objectAt returns the run holding rune r of the layout if it is an
// object, else nil.
func (rp *rangePaint) objectAt(r int) *TextRange {
	if k := rp.at(r); k >= 0 && rp.runs[k].ObjectWidth > 0 && !rp.runs[k].Hidden {
		return &rp.runs[k]
	}
	return nil
}

// decorations draws the underlines and strikethroughs of the runs of l,
// laid out at (x, y): in a run's DecorationColor, else its color, else c.
func (rp *rangePaint) decorations(p *Painter, l *text.Layout, x, y float32, c style.Color) {
	from := 0
	for k, st := range rp.styles {
		r := &rp.runs[k]
		if r.Underline || r.Strikethrough {
			dc := c
			switch {
			case r.DecorationColor.A > 0:
				dc = r.DecorationColor
			case r.Color.A > 0:
				dc = r.Color
			}
			p.decorate(l, x, y, from, st.End, dc, r.Underline, r.Strikethrough)
		}
		from = st.End
	}
}
