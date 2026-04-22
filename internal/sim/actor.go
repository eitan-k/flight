package sim

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"flightsim/internal/env"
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
		switch v := cmd.(type) {
		case Goto:
			state.gotoTarget = &LatLonAlt{Lat: v.Lat, Lon: v.Lon, Alt: v.Alt}
			if v.Speed != nil {
				state.targetSpeed = *v.Speed
			} else {
				state.targetSpeed = c.DefaultSpeed
			}
			state.Active = Active{
				Kind:      "goto",
				CommandID: v.CommandID,
				Target:    state.gotoTarget,
			}
		}
		slog.Info("command.received", "command_id", cmd.ID(), "kind", cmd.Kind(), "superseded", prevID)
	}

	for {
		select {
		case <-ctx.Done():
			deadline := time.NewTimer(c.DrainDeadline)
			defer deadline.Stop()
			for {
				select {
				case cmd := <-in:
					if cmd != nil {
						handleCommand(cmd)
					}
				case <-deadline.C:
					return
				default:
					return
				}
			}
		case cmd := <-in:
			if cmd != nil {
				handleCommand(cmd)
			}
		case <-ticker.C:
			StepOnce(&state, c.Tick, c, environment)
			out := SnapshotFromState(state, c.Now())
			snap.Store(&out)
			select {
			case signal <- struct{}{}:
			default:
			}
		}
	}
}
