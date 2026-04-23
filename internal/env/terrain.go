package env

import (
	"fmt"
	"math"
	"time"
)

const terrainGridDeg = 0.001

type Terrain struct {
	Seed    int64
	SafetyM float64
	// PreScanMaxSamples bounds pre-scan work per command to avoid pathological request cost.
	// Zero or negative uses a safe default.
	PreScanMaxSamples int
	inClamp bool
}

func (t *Terrain) Apply(s Snapshot, dt time.Duration) (Snapshot, []string) {
	out := s
	minAlt := t.MinAltitude(s.Lat, s.Lon)
	projectedAlt := s.Alt + s.VUp*dt.Seconds()

	var warnings []string
	if projectedAlt < minAlt {
		if dt > 0 {
			out.VUp = (minAlt - s.Alt) / dt.Seconds()
		}
		if !t.inClamp {
			t.inClamp = true
			warnings = append(warnings, "TERRAIN_CLAMP_ENTER: altitude clamped to terrain safety minimum")
		}
	} else if t.inClamp {
		t.inClamp = false
		warnings = append(warnings, "TERRAIN_CLAMP_EXIT: altitude no longer clamped")
	}
	return out, warnings
}

func (t *Terrain) MinAltitude(lat, lon float64) float64 {
	return t.height(lat, lon) + t.SafetyM
}

func (t *Terrain) PreScan(cmd Command) []string {
	budget := t.PreScanMaxSamples
	if budget <= 0 {
		budget = 50_000
	}
	switch cmd.Kind {
	case "goto":
		if cmd.Start == nil || cmd.Target == nil {
			return nil
		}
		violates, exhausted := segmentViolates(*cmd.Start, *cmd.Target, t.MinAltitude, &budget)
		if violates {
			return []string{"terrain below safety on goto segment"}
		}
		if exhausted {
			return []string{"terrain pre-scan budget exhausted; warning coverage is partial"}
		}
	case "trajectory":
		if cmd.Start == nil || len(cmd.Waypoints) == 0 {
			return nil
		}
		warnings := make([]string, 0)
		prev := *cmd.Start
		for idx, wp := range cmd.Waypoints {
			violates, exhausted := segmentViolates(prev, wp, t.MinAltitude, &budget)
			if violates {
				warnings = append(warnings, fmt.Sprintf("terrain below safety on segment %d", idx+1))
			}
			if exhausted {
				warnings = append(warnings, "terrain pre-scan budget exhausted; warning coverage is partial")
				return warnings
			}
			prev = wp
		}
		return warnings
	}
	return nil
}

func (t *Terrain) height(lat, lon float64) float64 {
	x := lat / terrainGridDeg
	y := lon / terrainGridDeg

	x0 := math.Floor(x)
	y0 := math.Floor(y)
	fx := x - x0
	fy := y - y0

	v00 := t.nodeValue(int64(x0), int64(y0))
	v10 := t.nodeValue(int64(x0)+1, int64(y0))
	v01 := t.nodeValue(int64(x0), int64(y0)+1)
	v11 := t.nodeValue(int64(x0)+1, int64(y0)+1)

	i1 := lerp(v00, v10, fx)
	i2 := lerp(v01, v11, fx)
	return lerp(i1, i2, fy) * 1500
}

func (t *Terrain) nodeValue(x, y int64) float64 {
	// Lightweight deterministic lattice hash -> [0,1] pseudo-noise.
	h := uint64(t.Seed)
	h ^= uint64(x)*0x9e3779b185ebca87 + 0x85ebca77c2b2ae63
	h ^= uint64(y)*0xc2b2ae3d27d4eb4f + 0x27d4eb2f165667c5
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h&0xFFFFFF) / float64(0xFFFFFF)
}

func segmentViolates(a, b Point, minFn func(lat, lon float64) float64, budget *int) (violates bool, exhausted bool) {
	dist := horizontalMeters(a, b)
	steps := int(math.Ceil(dist / 500.0))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		if budget != nil {
			if *budget <= 0 {
				return false, true
			}
			*budget--
		}
		t := float64(i) / float64(steps)
		lat := lerp(a.Lat, b.Lat, t)
		lon := lerp(a.Lon, b.Lon, t)
		alt := lerp(a.Alt, b.Alt, t)
		if alt < minFn(lat, lon) {
			return true, false
		}
	}
	return false, false
}

func horizontalMeters(a, b Point) float64 {
	const earthRadius = 6_371_000.0
	latMid := (a.Lat + b.Lat) * 0.5 * math.Pi / 180.0
	dx := (b.Lon - a.Lon) * math.Cos(latMid) * earthRadius * math.Pi / 180.0
	dy := (b.Lat - a.Lat) * earthRadius * math.Pi / 180.0
	return math.Hypot(dx, dy)
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}
