package control

import "demo/engine"

// Steer builds values instead of reaching into other packages' state.
func Steer(e *engine.Engine, s engine.Settings) engine.Report {
	e.Throttle(s.Speed)
	// A value the function holds: changing a copy changes nothing outside.
	s.Gear = 2
	local := engine.Settings{Speed: 1}
	local.Gear = s.Gear
	report := engine.Report{Total: e.Speed()}
	report.Lines = append(report.Lines, "steered")
	report.Total++
	return report
}

// Shift returns a changed copy: a receiver of the parameter's own value.
func Shift(s engine.Settings) engine.Settings {
	s.Speed++
	return s
}

// Configure builds the options it returns: a composite literal, its address and a zero value, then field sets.
func Configure() (*engine.Options, engine.Options) {
	options := &engine.Options{}
	options.Retries = 3
	options.Name = "pilot"
	var copied engine.Options
	copied.Retries = 1
	return options, copied
}

// Relaxed changes copies: of a value a call returned, of one a pointer led to, and of its own parameter.
func Relaxed(from *engine.Limits, given engine.Limits) []engine.Limits {
	called := engine.Defaults()
	called.Max = 16
	copied := *from
	copied.Max = 32
	given.Max *= 2
	return []engine.Limits{called, copied, given}
}

// Presets are built in function literals of the package, after a function of the file.
var Presets = map[string]func() *engine.Limits{
	"fast": func() *engine.Limits {
		limits := &engine.Limits{}
		limits.Max = 64
		return limits
	},
}

// Named fills in the value it returns.
func Named() (limits engine.Limits) {
	limits.Max = 4
	return
}

// Stalled reads the error's fields.
func Stalled(err *engine.StallError) bool { return err.RPM == 0 }

// Send reads a field nothing changes after the port is built.
func Send(p *engine.Port) int { return p.Handle + 1 }

// Label reads a record's fields.
func Label(k engine.Key) string { return k.Unit + string(rune(k.Slot)) }
