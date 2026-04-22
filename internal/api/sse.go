package api

import (
	"encoding/json"
	"net/http"
	"time"
)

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
		if !writeSSEEvent(w, "state", cur) {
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
			if !writeSSEEvent(w, "state", state) {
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
