package plan

import "demo/engine"

func Gear(s engine.Settings) int { return s.Gear + s.Speed }

func Total(r engine.Report) int { return r.Total }
