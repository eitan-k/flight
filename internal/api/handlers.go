package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"flightsim/internal/sim"
)

type Handlers struct {
	StartedAt time.Time
	TickHz    int
	EnvNames  []string

	CommandCh chan<- sim.Command
	Snapshot  *atomic.Pointer[sim.Snapshot]
}

type gotoRequest struct {
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Alt   float64  `json:"alt"`
	Speed *float64 `json:"speed,omitempty"`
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

	var superseded any
	if cur := h.Snapshot.Load(); cur != nil && cur.Active.CommandID != "" {
		superseded = map[string]string{"command_id": cur.Active.CommandID}
	}

	cmd := sim.Goto{
		CommandID: commandID,
		Lat:       req.Lat,
		Lon:       req.Lon,
		Alt:       req.Alt,
		Speed:     req.Speed,
	}

	sendCtx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
	defer cancel()
	select {
	case <-r.Context().Done():
		return
	case <-sendCtx.Done():
		writeError(w, http.StatusServiceUnavailable, "BACKPRESSURE", "command queue timeout", "")
		return
	case h.CommandCh <- cmd:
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
