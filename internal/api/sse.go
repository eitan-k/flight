package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/eitan-k/flight/internal/sim"
)

type sseActiveCommand struct {
	Kind      string         `json:"kind"`
	CommandID string         `json:"command_id,omitempty"`
	Target    *sim.LatLonAlt `json:"target,omitempty"`
	Cursor    int            `json:"cursor,omitempty"`
	LoopsLeft int            `json:"loops_left,omitempty"`
}

type sseState struct {
	Lat         float64          `json:"lat"`
	Lon         float64          `json:"lon"`
	Alt         float64          `json:"alt"`
	VNorth      float64          `json:"v_north"`
	VEast       float64          `json:"v_east"`
	VUp         float64          `json:"v_up"`
	GroundSpeed float64          `json:"ground_speed"`
	HeadingDeg  float64          `json:"heading_deg"`
	CourseDeg   float64          `json:"course_deg"`
	TimestampMs int64            `json:"timestamp_unix_ms"`
	Active      sseActiveCommand `json:"active_command"`
	Warnings    []string         `json:"warnings,omitempty"`
}

func toSSEState(s sim.Snapshot) sseState {
	return sseState{
		Lat:         s.Lat,
		Lon:         s.Lon,
		Alt:         s.Alt,
		VNorth:      s.VNorth,
		VEast:       s.VEast,
		VUp:         s.VUp,
		GroundSpeed: s.GroundSpeed,
		HeadingDeg:  s.HeadingDeg,
		CourseDeg:   s.CourseDeg,
		TimestampMs: s.TimestampMs,
		Active: sseActiveCommand{
			Kind:      s.Active.Kind,
			CommandID: s.Active.CommandID,
			Target:    s.Active.Target,
			Cursor:    s.Active.Cursor,
			LoopsLeft: s.Active.LoopsLeft,
		},
		Warnings: s.Warnings,
	}
}

func (h Handlers) Stream(w http.ResponseWriter, r *http.Request) {
	if h.States == nil || h.Warnings == nil {
		writeError(w, http.StatusServiceUnavailable, "NOT_READY", "stream not configured", "")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "streaming unsupported", "")
		return
	}
	flusher.Flush()

	stateCh := h.States.Subscribe(r.Context())
	warningCh := h.Warnings.Subscribe(r.Context())

	if cur := h.Snapshot.Load(); cur != nil {
		if !writeSSEEvent(w, "state", toSSEState(*cur)) {
			return
		}
		flusher.Flush()
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case state, ok := <-stateCh:
			if !ok {
				return
			}
			if !writeSSEEvent(w, "state", toSSEState(state)) {
				return
			}
			flusher.Flush()
		case warning, ok := <-warningCh:
			if !ok {
				return
			}
			if !writeSSEEvent(w, "warning", warning) {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, name string, payload any) bool {
	data, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if _, err := w.Write([]byte("event: " + name + "\n")); err != nil {
		return false
	}
	if _, err := w.Write([]byte("data: " + string(data) + "\n\n")); err != nil {
		return false
	}
	return true
}
