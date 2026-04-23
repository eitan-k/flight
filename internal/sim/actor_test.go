package sim

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eitan-k/flight/internal/env"
	"github.com/eitan-k/flight/internal/geo"
)

type signalCommand struct {
	once *sync.Once
	ch   chan struct{}
}

func (c signalCommand) ID() string {
	c.once.Do(func() { close(c.ch) })
	return "signal-cmd"
}

func (c signalCommand) Kind() string {
	return "signal"
}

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
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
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

	_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	if st.HeadingDeg > 3.01 {
		t.Fatalf("heading step too large: %.2f", st.HeadingDeg)
	}
}

func TestAccelCap(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	applyCommand(&st, Goto{CommandID: "c3", Lat: st.Lat + 0.2, Lon: st.Lon, Alt: st.Alt}, cfg)
	for i := 0; i < 20; i++ {
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	if st.Speed < 1.95 || st.Speed > 2.05 {
		t.Fatalf("after 1s expected speed ~2m/s got %.3f", st.Speed)
	}
}

func TestArrivalFlipsIdleAndZeroSpeed(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	applyCommand(&st, Goto{CommandID: "c4", Lat: st.Lat, Lon: st.Lon, Alt: st.Alt}, cfg)
	_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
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
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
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
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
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
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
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
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	applyCommand(&st, Goto{CommandID: "g1", Lat: st.Lat + 0.001, Lon: st.Lon + 0.001, Alt: st.Alt}, cfg)
	if st.Active.Kind != "goto" {
		t.Fatalf("expected goto active, got %s", st.Active.Kind)
	}
	if len(st.Active.Waypoints) != 0 {
		t.Fatalf("expected waypoints cleared on override")
	}
}

func TestHoldMidGotoStopsAndFreezes(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	applyCommand(&st, Goto{CommandID: "g-hold", Lat: st.Lat + 0.01, Lon: st.Lon + 0.01, Alt: st.Alt + 100}, cfg)
	for i := 0; i < 40; i++ { // 2s
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	applyCommand(&st, Hold{CommandID: "h1"}, cfg)
	for i := 0; i < 20; i++ { // 1s
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	if st.Active.Kind != "hold" {
		t.Fatalf("expected hold, got %s", st.Active.Kind)
	}
	if st.Speed != 0 {
		t.Fatalf("expected speed zero in hold, got %.3f", st.Speed)
	}
}

func TestStopReturnsToSpawnThenIdle(t *testing.T) {
	cfg := testConfig()
	st := NewInitialState(cfg)
	spawn := st.Spawn
	applyCommand(&st, Trajectory{
		CommandID: "traj-stop",
		Waypoints: []Waypoint{
			{Lat: st.Lat + 0.005, Lon: st.Lon + 0.005, Alt: st.Alt + 120},
			{Lat: st.Lat + 0.006, Lon: st.Lon + 0.004, Alt: st.Alt + 140},
		},
		Loop: -1,
	}, cfg)
	for i := 0; i < 40; i++ {
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
	}
	applyCommand(&st, Stop{CommandID: "s1"}, cfg)
	for i := 0; i < 2600; i++ { // up to 130s simulated
		_ = StepOnce(&st, 50*time.Millisecond, cfg, env.NoEnv{})
		if st.Active.Kind == "idle" {
			break
		}
	}
	if st.Active.Kind != "idle" {
		t.Fatalf("expected idle after stop, got %s", st.Active.Kind)
	}
	if hypot(st.VNorth, st.VEast) >= 0.5 {
		t.Fatalf("expected ground speed < 0.5, got %.3f", hypot(st.VNorth, st.VEast))
	}
	if d, _ := geo.DistanceBearing(st.Lat, st.Lon, spawn.Lat, spawn.Lon); d > cfg.TolHorizM {
		t.Fatalf("expected near spawn, distance %.1f m", d)
	}
}

func TestRunDrainsCommandsUntilDeadline(t *testing.T) {
	cmdCh := make(chan Command, 1)
	signalCh := make(chan struct{}, 1)
	var snap atomic.Pointer[Snapshot]
	cfg := testConfig()
	cfg.Tick = 10 * time.Millisecond
	cfg.DrainDeadline = 120 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, cmdCh, &snap, signalCh, env.NoEnv{}, cfg)
	}()

	// Ensure Run enters select loop before cancellation.
	time.Sleep(15 * time.Millisecond)
	cancel()
	time.Sleep(20 * time.Millisecond)
	handled := make(chan struct{})
	cmdCh <- signalCommand{
		once: &sync.Once{},
		ch:   handled,
	}

	select {
	case <-handled:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("expected command enqueued after cancel to be drained before deadline")
	}

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("run did not stop in expected time")
	}
}
