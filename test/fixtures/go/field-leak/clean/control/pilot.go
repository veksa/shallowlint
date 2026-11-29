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
