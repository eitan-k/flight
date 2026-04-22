package env

import (
	"math"
	"testing"
	"time"
)

func TestWindFrom270ProducesEastwardDrift(t *testing.T) {
	wind := Wind{SpeedMS: 10, FromDeg: 270}
	s := Snapshot{
		VNorth: 100,
		VEast:  0,
	}

	adjusted, warnings := wind.Apply(s, 50*time.Millisecond)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	course := math.Atan2(adjusted.VEast, adjusted.VNorth) * 180 / math.Pi
	if math.Abs(course-5.710593) > 0.15 {
		t.Fatalf("expected course near 5.71 deg, got %.4f", course)
	}
}
