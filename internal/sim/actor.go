package sim

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/eitan-k/flight/internal/env"
)

func Run(ctx context.Context, in <-chan Command, snap *atomic.Pointer[Snapshot], signal chan<- struct{}, environment env.Environment, cfg Config) {
	c := cfg.withDefaults()
	state := NewInitialState(c)
	initial := SnapshotFromState(state, c.Now())
	snap.Store(&initial)

	ticker := time.NewTicker(c.Tick)
	defer ticker.Stop()

	handleCommand := func(cmd Command) {
		prevID := state.Active.CommandID
		if prevID != "" && prevID != cmd.ID() {
			slog.Info("command.superseded", "command_id", prevID, "by", cmd.ID())
		}
		applyCommand(&state, cmd, c)
		slog.Info("command.received", "command_id", cmd.ID(), "kind", cmd.Kind(), "superseded", prevID)
	}

	for {
		select {
		case <-ctx.Done():
			deadline := time.NewTimer(c.DrainDeadline)
			for {
				select {
				case cmd, ok := <-in:
					if !ok {
						deadline.Stop()
						return
					}
					if cmd != nil {
						handleCommand(cmd)
					}
				case <-deadline.C:
					return
				}
			}
		case cmd := <-in:
			if cmd != nil {
				handleCommand(cmd)
			}
		case <-ticker.C:
			warnings := StepOnce(&state, c.Tick, c, environment)
			out := SnapshotFromState(state, c.Now())
			out.Warnings = warnings
			snap.Store(&out)
			select {
			case signal <- struct{}{}:
			default:
			}
		}
	}
}

func applyCommand(state *AircraftState, cmd Command, cfg Config) {
	switch v := cmd.(type) {
	case Goto:
		state.trajPoints = nil
		state.trajCursor = 0
		state.trajLoops = 0
		state.gotoTarget = &LatLonAlt{Lat: v.Lat, Lon: v.Lon, Alt: v.Alt}
		if v.Speed != nil {
			state.targetSpeed = *v.Speed
		} else {
			state.targetSpeed = cfg.DefaultSpeed
		}
		state.Active = Active{
			Kind:      "goto",
			CommandID: v.CommandID,
			Target:    state.gotoTarget,
		}
	case Trajectory:
		state.gotoTarget = nil
		state.trajPoints = append([]Waypoint(nil), v.Waypoints...)
		state.trajCursor = 0
		state.trajLoops = v.Loop
		if len(state.trajPoints) > 0 {
			wp := state.trajPoints[0]
			state.gotoTarget = &LatLonAlt{Lat: wp.Lat, Lon: wp.Lon, Alt: wp.Alt}
			if wp.Speed != nil {
				state.targetSpeed = *wp.Speed
			} else {
				state.targetSpeed = cfg.DefaultSpeed
			}
		}
		activeWps := make([]LatLonAlt, 0, len(v.Waypoints))
		for _, wp := range v.Waypoints {
			activeWps = append(activeWps, LatLonAlt{Lat: wp.Lat, Lon: wp.Lon, Alt: wp.Alt})
		}
		state.Active = Active{
			Kind:      "trajectory",
			CommandID: v.CommandID,
			Waypoints: activeWps,
			Cursor:    0,
			LoopsLeft: v.Loop,
		}
	case Hold:
		state.gotoTarget = nil
		state.trajPoints = nil
		state.trajCursor = 0
		state.trajLoops = 0
		state.targetSpeed = 0
		state.Speed = 0
		state.VNorth = 0
		state.VEast = 0
		state.VUp = 0
		state.Active = Active{
			Kind:      "hold",
			CommandID: v.CommandID,
		}
	case Stop:
		state.trajPoints = nil
		state.trajCursor = 0
		state.trajLoops = 0
		spawn := state.Spawn
		state.gotoTarget = &LatLonAlt{Lat: spawn.Lat, Lon: spawn.Lon, Alt: spawn.Alt}
		state.targetSpeed = cfg.DefaultSpeed
		state.Active = Active{
			Kind:      "stop",
			CommandID: v.CommandID,
			Target:    &LatLonAlt{Lat: spawn.Lat, Lon: spawn.Lon, Alt: spawn.Alt},
		}
	}
}
