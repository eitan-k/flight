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
	target := Goto{CommandID: "c1", Lat: 32.086, Lon: 34.783, Alt: 1020}
	applyCommand(&st, target, cfg)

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
	applyCommand(&st, Goto{CommandID: "c2", Lat: st.Lat, Lon: st.Lon + 0.1, Alt: st.Alt}, cfg)

	StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	if st.HeadingDeg > 3.01 {
		t.Fatalf("heading step too large: %.2f", st.HeadingDeg)
	}
}

func TestAccelCap(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	applyCommand(&st, Goto{CommandID: "c3", Lat: st.Lat + 0.2, Lon: st.Lon, Alt: st.Alt}, cfg)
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
	applyCommand(&st, Goto{CommandID: "c4", Lat: st.Lat, Lon: st.Lon, Alt: st.Alt}, cfg)
	StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	if st.Active.Kind != "idle" {
		t.Fatalf("expected idle got %s", st.Active.Kind)
	}
	if st.Speed != 0 {
		t.Fatalf("expected zero speed got %.2f", st.Speed)
	}
}

func TestTrajectoryLoopZeroReachesIdle(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	wps := []Waypoint{
		{Lat: st.Lat, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.0002, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.0002, Lon: st.Lon + 0.0002, Alt: st.Alt},
	}
	applyCommand(&st, Trajectory{CommandID: "t0", Waypoints: wps, Loop: 0}, cfg)
	for i := 0; i < 600; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
		if st.Active.Kind == "idle" {
			return
		}
	}
	t.Fatalf("trajectory loop=0 did not complete")
}

func TestTrajectoryFiniteLoopCompletes(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	wps := []Waypoint{
		{Lat: st.Lat, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.00015, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.00015, Lon: st.Lon + 0.00015, Alt: st.Alt},
	}
	applyCommand(&st, Trajectory{CommandID: "t2", Waypoints: wps, Loop: 2}, cfg)
	for i := 0; i < 1400; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	if st.Active.Kind != "idle" {
		t.Fatalf("expected idle after finite loops got %s", st.Active.Kind)
	}
}

func TestTrajectoryInfiniteStaysActive(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	wps := []Waypoint{
		{Lat: st.Lat, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.0002, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.0002, Lon: st.Lon + 0.0002, Alt: st.Alt},
	}
	applyCommand(&st, Trajectory{CommandID: "ti", Waypoints: wps, Loop: -1}, cfg)
	for i := 0; i < 900; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	if st.Active.Kind != "trajectory" {
		t.Fatalf("expected trajectory active got %s", st.Active.Kind)
	}
}

func TestGotoOverridesTrajectory(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	wps := []Waypoint{
		{Lat: st.Lat + 0.0002, Lon: st.Lon, Alt: st.Alt},
		{Lat: st.Lat + 0.0002, Lon: st.Lon + 0.0002, Alt: st.Alt},
		{Lat: st.Lat, Lon: st.Lon + 0.0002, Alt: st.Alt},
	}
	applyCommand(&st, Trajectory{CommandID: "to", Waypoints: wps, Loop: 2}, cfg)
	for i := 0; i < 10; i++ {
		StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	applyCommand(&st, Goto{CommandID: "g1", Lat: st.Lat + 0.001, Lon: st.Lon + 0.001, Alt: st.Alt}, cfg)
	if st.Active.Kind != "goto" {
		t.Fatalf("expected goto active, got %s", st.Active.Kind)
	}
	if len(st.Active.Waypoints) != 0 {
		t.Fatalf("expected waypoints cleared on override")
	}
}
