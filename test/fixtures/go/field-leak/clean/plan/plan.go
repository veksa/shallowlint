package plan

import "demo/engine"

func Gear(s engine.Settings) int { return s.Gear + s.Speed }

func Total(r engine.Report) int { return r.Total }

func Retry(err *engine.StallError) int { return err.RPM + 1 }

func Slot(k engine.Key) int { return k.Slot }

func Channel(p *engine.Port) int { return p.Handle }
