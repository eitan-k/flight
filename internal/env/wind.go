package env

import (
	"math"
	"time"
)

type Wind struct {
	SpeedMS float64
	FromDeg float64
}

func (w Wind) Apply(s Snapshot, _ time.Duration) (Snapshot, []string) {
	out := s
	rad := w.FromDeg * math.Pi / 180.0
	windNorth := -w.SpeedMS * math.Cos(rad)
	windEast := -w.SpeedMS * math.Sin(rad)
	out.VNorth += windNorth
	out.VEast += windEast
	return out, nil
}

func (Wind) MinAltitude(_, _ float64) float64 {
	return -1e9
}

func (Wind) PreScan(_ Command) []string {
	return nil
}
