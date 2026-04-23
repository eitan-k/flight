package env

import (
	"math"
	"strings"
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

func TestTerrainHeightIsDeterministicForSeed(t *testing.T) {
	t1 := Terrain{Seed: 42, SafetyM: 30}
	t2 := Terrain{Seed: 42, SafetyM: 30}
	h1 := t1.height(32.1, 34.8)
	h2 := t2.height(32.1, 34.8)
	if math.Abs(h1-h2) > 1e-9 {
		t.Fatalf("expected deterministic terrain height, got %.12f vs %.12f", h1, h2)
	}
}

func TestTerrainPreScanGotoFlagsUnsafeSegment(t *testing.T) {
	terrain := Terrain{Seed: 42, SafetyM: 30}
	cmd := Command{
		Kind: "goto",
		Start: &Point{
			Lat: 32.0853,
			Lon: 34.7818,
			Alt: -200,
		},
		Target: &Point{
			Lat: 32.10,
			Lon: 34.80,
			Alt: -200,
		},
	}
	warnings := terrain.PreScan(cmd)
	if len(warnings) == 0 {
		t.Fatal("expected pre-scan warning for below-terrain segment")
	}
}

func TestTerrainClampEmitsEnterExitOnce(t *testing.T) {
	terrain := Terrain{Seed: 42, SafetyM: 30}
	base := Snapshot{
		Lat: 32.0853,
		Lon: 34.7818,
		Alt: -100,
		VUp: -2,
	}

	_, warnings := terrain.Apply(base, 50*time.Millisecond)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "TERRAIN_CLAMP_ENTER") {
		t.Fatalf("expected one enter warning, got %v", warnings)
	}

	_, warnings = terrain.Apply(base, 50*time.Millisecond)
	if len(warnings) != 0 {
		t.Fatalf("expected no repeated enter warnings, got %v", warnings)
	}

	minAlt := terrain.MinAltitude(base.Lat, base.Lon)
	_, warnings = terrain.Apply(Snapshot{
		Lat: base.Lat,
		Lon: base.Lon,
		Alt: minAlt + 50,
		VUp: 0,
	}, 50*time.Millisecond)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "TERRAIN_CLAMP_EXIT") {
		t.Fatalf("expected one exit warning, got %v", warnings)
	}
}

func TestTerrainPreScanBudgetExhaustedWarns(t *testing.T) {
	terrain := Terrain{
		Seed:              42,
		SafetyM:           30,
		PreScanMaxSamples: 1,
	}
	cmd := Command{
		Kind: "trajectory",
		Start: &Point{
			Lat: 32.0853,
			Lon: 34.7818,
			Alt: 1000,
		},
		Waypoints: []Point{
			{Lat: 32.6853, Lon: 34.7818, Alt: 1000},
			{Lat: 33.2853, Lon: 34.7818, Alt: 1000},
		},
	}
	warnings := terrain.PreScan(cmd)
	if len(warnings) == 0 {
		t.Fatal("expected budget warning for truncated pre-scan")
	}
	foundBudget := false
	for _, w := range warnings {
		if strings.Contains(w, "budget exhausted") {
			foundBudget = true
			break
		}
	}
	if !foundBudget {
		t.Fatalf("expected budget warning, got %v", warnings)
	}
}
