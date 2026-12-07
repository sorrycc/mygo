package ui

import (
	"fmt"
	"reflect"

	"github.com/egoist/mygo/internal/reactive"
)

// kept is an element Keep made, by its key: its node, and the owner of
// what it made with it.
type kept struct {
	el    Element
	owner *reactive.Owner
	// at is the run of the Dynamic around it that last put it in place.
	at uint64
}

// Keep returns the element fn makes, made once: each later call with the
// same key, in the window, puts that element where the call is, in place
// of making it anew. In a part that a Dynamic makes anew each time, an
// element kept keeps what it holds, as the text typed in a field, where
// it is scrolled to, the focus, and its own bindings and effects, which
// fn made with it:
//
//	ui.Dynamic(func() {
//		tick.Get()
//		ui.Text(status())
//		ui.Keep("draft", func() ui.Element { return ui.TextInput(draft) })
//	})
//
// fn makes one element, and what it holds, and returns it; what it reads
// as it does is not followed, as in a view's body. The key is comparable,
// and names one element in the window. An element no call put in place
// as the part around it was made anew goes with that part.
func Keep(key any, fn func() Element) Element {
	c := cur()
	e := c.e
	if key == nil || !reflect.TypeOf(key).Comparable() {
		panic(fmt.Sprintf("ui.Keep: the key %v is not comparable", key))
	}
	if k := e.kept[key]; k != nil {
		if id := k.el.node(); id != 0 && e.alive(k.el.id, k.el.gen) {
			if k.at == e.keepRun {
				panic(fmt.Sprintf("ui.Keep: the key %v is given twice", key))
			}
			k.at = e.keepRun
			if e.n(id).parent != c.parent || e.n(c.parent).last != id {
				e.unlink(id)
				e.insert(c.parent, id, c.before)
			}
			return k.el
		}
		k.owner.Dispose()
		delete(e.kept, key)
	}
	var o *reactive.Owner
	e.owner.Run(func() { o = reactive.NewOwner() })
	var el Element
	o.Run(func() { el = fn() })
	if e.kept == nil {
		e.kept = map[any]*kept{}
	}
	e.kept[key] = &kept{el: el, owner: o, at: e.keepRun}
	return el
}

// sweepKept lets go of what the elements kept that went made with them.
func (e *engine) sweepKept() {
	for key, k := range e.kept {
		if !e.alive(k.el.id, k.el.gen) {
			k.owner.Dispose()
			delete(e.kept, key)
		}
	}
}
