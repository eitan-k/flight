package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/eitan-k/flight/internal/env"
	"github.com/eitan-k/flight/internal/pubsub"
	"github.com/eitan-k/flight/internal/sim"
)

type Handlers struct {
	StartedAt time.Time
	TickHz    int
	EnvNames  []string

	CommandCh chan<- sim.Command
	Snapshot  *atomic.Pointer[sim.Snapshot]
	States    *pubsub.Broadcaster[sim.Snapshot]
	Warnings  *pubsub.Broadcaster[sim.Warning]
	Env       env.Environment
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
	if err := decodeJSONBody(r, &req); err != nil {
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
	warnings := h.preScanWarnings(env.Command{
		Kind:  "goto",
		Start: h.currentPoint(),
		Target: &env.Point{
			Lat: req.Lat,
			Lon: req.Lon,
			Alt: req.Alt,
		},
	})

	if !h.enqueue(r.Context(), w, cmd) {
		return
	}

	slog.Info("command.received", "command_id", commandID, "kind", "goto")
	resp := map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	}
	if len(warnings) > 0 {
		resp["warnings"] = warnings
	}
	writeJSON(w, http.StatusAccepted, resp)
}

func (h Handlers) NotImplementedCommand(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not implemented yet", "")
}

func (h Handlers) Trajectory(w http.ResponseWriter, r *http.Request) {
	var req trajectoryRequest
	if err := decodeJSONBody(r, &req); err != nil {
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
	points := make([]env.Point, 0, len(req.Waypoints))
	for _, wp := range req.Waypoints {
		points = append(points, env.Point{
			Lat: wp.Lat,
			Lon: wp.Lon,
			Alt: wp.Alt,
		})
	}
	warnings := h.preScanWarnings(env.Command{
		Kind:      "trajectory",
		Start:     h.currentPoint(),
		Waypoints: points,
	})
	if !h.enqueue(r.Context(), w, cmd) {
		return
	}
	resp := map[string]any{
		"command_id": commandID,
		"accepted":   true,
		"superseded": superseded,
	}
	if len(warnings) > 0 {
		resp["warnings"] = warnings
	}
	writeJSON(w, http.StatusAccepted, resp)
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

func (h Handlers) currentPoint() *env.Point {
	cur := h.Snapshot.Load()
	if cur == nil {
		return nil
	}
	return &env.Point{
		Lat: cur.Lat,
		Lon: cur.Lon,
		Alt: cur.Alt,
	}
}

func (h Handlers) preScanWarnings(cmd env.Command) []string {
	if h.Env == nil {
		return nil
	}
	warnings := h.Env.PreScan(cmd)
	if h.Warnings != nil {
		for _, msg := range warnings {
			h.Warnings.Publish(sim.Warning{
				Code:    "PRESCAN_WARNING",
				Message: msg,
				Context: map[string]any{"kind": strings.ToLower(cmd.Kind)},
			})
		}
	}
	return warnings
}

func decodeJSONBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return io.ErrUnexpectedEOF
	}
	return nil
}
