package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eitan-k/flight/internal/env"
	"github.com/eitan-k/flight/internal/sim"
)

func newTestHandlers() Handlers {
	var snap atomic.Pointer[sim.Snapshot]
	initial := sim.Snapshot{
		Lat:    32.0853,
		Lon:    34.7818,
		Alt:    1000,
		Active: sim.Active{Kind: "idle"},
	}
	snap.Store(&initial)
	return Handlers{
		CommandCh: make(chan sim.Command, 1),
		Snapshot:  &snap,
		Env:       env.NoEnv{},
	}
}

func TestGotoRejectsTrailingJSONTokens(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest(http.MethodPost, "/command/goto", strings.NewReader(`{"lat":32.1,"lon":34.8,"alt":1200}{"extra":1}`))
	rec := httptest.NewRecorder()

	h.Goto(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "INVALID_JSON") {
		t.Fatalf("expected INVALID_JSON, got body=%s", rec.Body.String())
	}
}

func TestTrajectoryRejectsTrailingJSONTokens(t *testing.T) {
	h := newTestHandlers()
	body := `{"waypoints":[{"lat":32.1,"lon":34.8,"alt":1200}],"loop":0}{"extra":1}`
	req := httptest.NewRequest(http.MethodPost, "/command/trajectory", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Trajectory(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "INVALID_JSON") {
		t.Fatalf("expected INVALID_JSON, got body=%s", rec.Body.String())
	}
}
