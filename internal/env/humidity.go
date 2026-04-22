package env

import (
	"math"
	"time"
)

type Humidity struct {
	Value    float64
	MaxSpeed float64
	VzMax    float64
}

func (h Humidity) Apply(s Snapshot, _ time.Duration) (Snapshot, []string) {
	out := s
	humidity := clamp(h.Value, 0, 1)
	f := 1 - 0.4*humidity

	speedCap := f * h.MaxSpeed
	groundSpeed := math.Hypot(out.VNorth, out.VEast)
	if groundSpeed > speedCap && groundSpeed > 0 {
		scale := speedCap / groundSpeed
		out.VNorth *= scale
		out.VEast *= scale
	}

	vzCap := f * h.VzMax
	out.VUp = clamp(out.VUp, -vzCap, vzCap)
	return out, nil
}

func (Humidity) MinAltitude(_, _ float64) float64 {
	return -1e9
}

func (Humidity) PreScan(_ Command) []string {
	return nil
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
