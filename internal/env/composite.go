package env

import "time"

type Composite struct {
	effects []Environment
}

func NewComposite(effects ...Environment) Composite {
	c := Composite{
		effects: make([]Environment, 0, len(effects)),
	}
	for _, effect := range effects {
		if effect != nil {
			c.effects = append(c.effects, effect)
		}
	}
	return c
}

func (c Composite) Apply(s Snapshot, dt time.Duration) (Snapshot, []string) {
	out := s
	var warnings []string
	for _, effect := range c.effects {
		adjusted, ws := effect.Apply(out, dt)
		out = adjusted
		if len(ws) > 0 {
			warnings = append(warnings, ws...)
		}
	}
	return out, warnings
}

func (c Composite) MinAltitude(lat, lon float64) float64 {
	minAlt := -1e9
	for _, effect := range c.effects {
		if v := effect.MinAltitude(lat, lon); v > minAlt {
			minAlt = v
		}
	}
	return minAlt
}

func (c Composite) PreScan(cmd Command) []string {
	var warnings []string
	for _, effect := range c.effects {
		ws := effect.PreScan(cmd)
		if len(ws) > 0 {
			warnings = append(warnings, ws...)
		}
	}
	return warnings
}
