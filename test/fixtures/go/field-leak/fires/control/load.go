package control

import (
	"encoding/json"

	"demo/engine"
)

// Load gives the decoder a pointer to the gauge's level: it writes through it.
func Load(g *engine.Gauge, data []byte) error {
	return json.Unmarshal(data, &g.Level)
}

// LoadAll lists the places to write to by the file that fills them.
func LoadAll(g *engine.Gauge, read func(name string, into any) error) error {
	for name, into := range map[string]any{"level.json": &g.Level} {
		if err := read(name, into); err != nil {
			return err
		}
	}
	return nil
}

// Lower writes through a pointer it keeps in a variable.
func Lower(g *engine.Gauge) {
	level := &g.Level
	*level--
}
