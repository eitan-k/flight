package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"flightsim/internal/pubsub"
	"flightsim/internal/sim"
)

type Handlers struct {
	StartedAt time.Time
	TickHz    int
	EnvNames  []string

	CommandCh chan<- sim.Command
	Snapshot  *atomic.Pointer[sim.Snapshot]
	States    *pubsub.Broadcaster[sim.Snapshot]
	Warnings  *pubsub.Broadcaster[sim.Warning]
}

type gotoRequest struct {
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Alt   float64  `json:"alt"`
	Speed *float64 `json:"speed,omitempty"`
}

type trajectoryRequest struct {
	Waypoints []sim.Waypoint `json:"waypoints"`
	Loop      int            `json:"loop"`
}

func (h Handlers) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"uptime_s": int64(time.Since(h.StartedAt).Seconds()),
		"tick_hz":  h.TickHz,
		"env":      h.EnvNames,
	})
}

func (h Handlers) State(w http.ResponseWriter, _ *http.Request) {
	cur := h.Snapshot.Load()
	if cur == nil {
		writeError(w, http.StatusServiceUnavailable, "NOT_READY", "", "")
		return
	}
	writeJSON(w, http.StatusOK, cur)
}

func (h Handlers) Goto(w http.ResponseWriter, r *http.Request) {
	var req gotoRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid JSON body", "")
		return
	}
	if err := validateLatLonAlt(req.Lat, req.Lon, req.Alt); err != nil {
		if fv, ok := asFieldValidation(err); ok {
			writeError(w, http.StatusBadRequest, fv.code, fv.message, fv.field)
			return
		}
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), "")
		return
	}
	if err := validateSpeed(req.Speed); err != nil {
		if fv, ok := asFieldValidation(err); ok {
			writeError(w, http.StatusBadRequest, fv.code, fv.message, fv.field)
			return
		}
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), "")
		return
	}
	commandID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "failed generating command id", "")
		return
	}

	superseded := h.superseded()

	cmd := sim.Goto{
		CommandID: commandID,
		Lat:       req.Lat,
		Lon:       req.Lon,
		Alt:       req.Alt,
		Speed:     req.Speed,
	}

	if !h.enqueue(r.Context(), w, cmd) {
		return
	}

	slog.Info("command.received", "command_id", commandID, "kind", "goto")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	})
}

func (h Handlers) NotImplementedCommand(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not implemented yet", "")
}

func (h Handlers) Trajectory(w http.ResponseWriter, r *http.Request) {
	var req trajectoryRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid JSON body", "")
		return
	}
	if len(req.Waypoints) < 1 || len(req.Waypoints) > 1024 {
		writeError(w, http.StatusBadRequest, "INVALID_WAYPOINTS", "waypoints must have 1..1024 entries", "waypoints")
		return
	}
	if req.Loop < -1 || req.Loop > 10000 {
		writeError(w, http.StatusBadRequest, "INVALID_LOOP", "loop must be in [-1,10000]", "loop")
		return
	}
	for _, wp := range req.Waypoints {
		if err := validateLatLonAlt(wp.Lat, wp.Lon, wp.Alt); err != nil {
			if fv, ok := asFieldValidation(err); ok {
				writeError(w, http.StatusBadRequest, fv.code, fv.message, "waypoints")
				return
			}
			writeError(w, http.StatusBadRequest, "INVALID_WAYPOINT", "invalid waypoint", "waypoints")
			return
		}
		if err := validateSpeed(wp.Speed); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_SPEED", "invalid waypoint speed", "waypoints")
			return
		}
	}

	commandID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "failed generating command id", "")
		return
	}
	superseded := h.superseded()
	cmd := sim.Trajectory{
		CommandID: commandID,
		Waypoints: req.Waypoints,
		Loop:      req.Loop,
	}
	if !h.enqueue(r.Context(), w, cmd) {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	})
}

func (h Handlers) Hold(w http.ResponseWriter, r *http.Request) {
	commandID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "failed generating command id", "")
		return
	}
	superseded := h.superseded()
	cmd := sim.Hold{CommandID: commandID}
	if !h.enqueue(r.Context(), w, cmd) {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	})
}

func (h Handlers) Stop(w http.ResponseWriter, r *http.Request) {
	commandID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "failed generating command id", "")
		return
	}
	superseded := h.superseded()
	cmd := sim.Stop{CommandID: commandID}
	if !h.enqueue(r.Context(), w, cmd) {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	})
}

func (h Handlers) enqueue(ctx context.Context, w http.ResponseWriter, cmd sim.Command) bool {
	sendCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	select {
	case <-ctx.Done():
		return false
	case <-sendCtx.Done():
		writeError(w, http.StatusServiceUnavailable, "BACKPRESSURE", "command queue timeout", "")
		return false
	case h.CommandCh <- cmd:
		return true
	}
}

func (h Handlers) superseded() any {
	if cur := h.Snapshot.Load(); cur != nil && cur.Active.CommandID != "" {
		return map[string]string{"command_id": cur.Active.CommandID}
	}
	return nil
}
