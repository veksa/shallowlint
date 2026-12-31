package plan

import "demo/engine"

func Gear(s engine.Settings) int { return s.Gear + s.Speed }

func Total(r engine.Report) int { return r.Total }

func Retry(err *engine.StallError) int { return err.RPM + 1 }

func Slot(k engine.Key) int { return k.Slot }

func Channel(p *engine.Port) int { return p.Handle }

// View has an optional handle, null when there is none.
type View struct{ Handle *int }

// Of points at the port's handle: a pointer that is only returned in a record changes nothing.
func Of(p *engine.Port) View {
	if p == nil {
		return View{}
	}
	return View{Handle: &p.Handle}
}

// Shown reads through a pointer it keeps in a variable.
func Shown(p *engine.Port) int {
	handle := &p.Handle
	return *handle
}
