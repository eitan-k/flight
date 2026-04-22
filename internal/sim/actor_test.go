package sim

import (
	"testing"
	"time"

	"flightsim/internal/env"
)

func testConfig() Config {
	return Config{
		StartLat:     32.0853,
		StartLon:     34.7818,
		StartAlt:     1000,
		TurnRateDPS:  60,
		VzMax:        5,
		VzPGain:      0.5,
		AccelMax:     2,
		DefaultSpeed: 100,
		TolHorizM:    50,
		TolVertM:     10,
		Now:          time.Now,
	}
}

func TestGotoConvergesToTarget(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	target := LatLonAlt{Lat: 32.086, Lon: 34.783, Alt: 1020}
	st.gotoTarget = &target
	st.targetSpeed = 50
	st.Active = Active{Kind: "goto", CommandID: "c1", Target: &target}

	for i := 0; i < 1200; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
		if st.Active.Kind == "idle" {
			return
		}
	}
	t.Fatalf("aircraft did not reach target, last state: %+v", st.Active)
}

func TestTurnRateCap(t *testing.T) {
	cfg := testConfig()
	cfg.TurnRateDPS = 60
	st := NewInitialState(cfg)
	target := LatLonAlt{Lat: st.Lat, Lon: st.Lon + 0.1, Alt: st.Alt}
	st.gotoTarget = &target
	st.targetSpeed = 10
	st.Active = Active{Kind: "goto", CommandID: "c2", Target: &target}

	StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	if st.HeadingDeg > 3.01 {
		t.Fatalf("heading step too large: %.2f", st.HeadingDeg)
	}
}

func TestAccelCap(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	target := LatLonAlt{Lat: st.Lat + 0.2, Lon: st.Lon, Alt: st.Alt}
	st.gotoTarget = &target
	st.targetSpeed = 100
	st.Active = Active{Kind: "goto", CommandID: "c3", Target: &target}
	for i := 0; i < 20; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	if st.Speed < 1.95 || st.Speed > 2.05 {
		t.Fatalf("after 1s expected speed ~2m/s got %.3f", st.Speed)
	}
}

func TestArrivalFlipsIdleAndZeroSpeed(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	target := LatLonAlt{Lat: st.Lat, Lon: st.Lon, Alt: st.Alt}
	st.gotoTarget = &target
	st.targetSpeed = 100
	st.Active = Active{Kind: "goto", CommandID: "c4", Target: &target}
	StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	if st.Active.Kind != "idle" {
		t.Fatalf("expected idle got %s", st.Active.Kind)
	}
	if st.Speed != 0 {
		t.Fatalf("expected zero speed got %.2f", st.Speed)
	}
}
