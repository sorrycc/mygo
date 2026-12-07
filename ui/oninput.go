package ui

import "github.com/egoist/mygo/internal/platform"

// OnInput has fn see the input events of the element before it and the
// elements around it handle them, and take those it returns true for: the
// keys, text, compositions and edit commands while it or an element in it
// has the focus, and the pointer's presses, moves, scrolls and zooms over
// it. A press it takes sends it the pointer's moves and the release,
// wherever they are; a press it leaves to the element sends it those of
// the element's press too. Elements inside it see the events first.
//
// It is for an element that handles its input as the views before 1.0
// did, as a code editor built on a text area that takes some keys and
// presses itself, and leaves the rest to the area.
func (el Element) OnInput(fn func(InputEvent) bool) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.x(id).onInput = fn
		e.inputHooks = true
	}
	return el
}

// interceptInput offers ev to the OnInput functions of the elements it
// goes to, innermost first, and reports whether one took it.
func (e *engine) interceptInput(ev *platform.SurfaceEvent) bool {
	if !e.inputHooks {
		return false
	}
	in := InputEvent{Mods: Modifiers(ev.Mods), Time: e.time()}
	p := Point{float32(ev.X), float32(ev.Y)}
	pointer := true
	switch ev.Kind {
	case platform.PointerDown:
		in.Kind, in.Button, in.Clicks = InputPointerDown, ev.Button, ev.Clicks
	case platform.PointerUp:
		in.Kind, in.Button, in.Clicks = InputPointerUp, ev.Button, ev.Clicks
	case platform.PointerMove:
		in.Kind, in.Button = InputPointerMove, -1
		if e.inputCap != 0 || e.pressed != 0 {
			in.Button = e.inputBtn
		}
	case platform.PointerScroll:
		in.Kind, in.DX, in.DY, in.Precise, in.Momentum = InputScroll, float32(ev.DX), float32(ev.DY), ev.Precise, ev.Momentum
	case platform.PointerZoom:
		in.Kind, in.Scale = InputZoom, float32(ev.Scale)
	case platform.KeyPressed:
		in.Kind, in.Key, in.Physical, in.Repeat = InputKeyDown, Key(ev.Key), Key(ev.PhysicalKey), ev.Repeat
		pointer = false
	case platform.KeyReleased:
		in.Kind, in.Key, in.Physical = InputKeyUp, Key(ev.Key), Key(ev.PhysicalKey)
		pointer = false
	case platform.TextInput:
		in.Kind, in.Text = InputText, ev.Text
		pointer = false
	case platform.TextComposition:
		in.Kind, in.Text, in.Caret = InputCompose, ev.Text, ev.Caret
		pointer = false
	case platform.SurfaceCommand:
		in.Kind, in.Text = InputCommand, ev.Text
		pointer = false
	default:
		return false
	}
	if in.Kind == InputPointerDown {
		e.inputBtn = ev.Button
	}
	var from nodeID
	switch {
	case !pointer:
		from = e.focused
	case e.inputCap != 0 && (in.Kind == InputPointerMove || in.Kind == InputPointerUp):
		if !e.alive(e.inputCap, e.inputCapGen) {
			e.inputCap = 0
			return false
		}
		took := e.offerInput(e.inputCap, in, p)
		if in.Kind == InputPointerUp {
			e.inputCap = 0
		}
		return took || true
	case e.pressed != 0 && (in.Kind == InputPointerMove || in.Kind == InputPointerUp):
		from = e.pressed
	default:
		from, _ = e.hitUnder(p)
	}
	for id := from; id != 0; id = e.n(id).parent {
		x := e.ext[id]
		if x == nil || x.onInput == nil {
			continue
		}
		if e.offerInput(id, in, p) {
			if in.Kind == InputPointerDown {
				e.inputCap, e.inputCapGen = id, e.n(id).gen
			}
			return true
		}
	}
	return false
}

// offerInput gives in to the OnInput function of id, with the pointer at
// p in the window, and reports whether it took it.
func (e *engine) offerInput(id nodeID, in InputEvent, p Point) bool {
	fn := e.ext[id].onInput
	if fn == nil {
		return false
	}
	q := e.unpose(id, p)
	r := e.absRect(id)
	in.X, in.Y = q.X-r.X, q.Y-r.Y
	took := false
	e.handle(func() { took = fn(in) })
	return took
}
