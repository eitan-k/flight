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

func TestHumidityOneCapsGroundSpeedAtSixtyPercent(t *testing.T) {
	humidity := Humidity{
		Value:    1.0,
		MaxSpeed: 100,
		VzMax:    5,
	}
	s := Snapshot{
		VNorth: 100,
		VEast:  0,
		VUp:    5,
	}
	adjusted, warnings := humidity.Apply(s, 50*time.Millisecond)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	ground := math.Hypot(adjusted.VNorth, adjusted.VEast)
	if math.Abs(ground-60) > 0.01 {
		t.Fatalf("expected ground speed 60, got %.3f", ground)
	}
	if math.Abs(adjusted.VUp-3) > 0.01 {
		t.Fatalf("expected v_up 3, got %.3f", adjusted.VUp)
	}
}
