package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eitan-k/flight/internal/sim"
)

func TestToSSEStateOmitsWaypointList(t *testing.T) {
	in := sim.Snapshot{
		Lat: 32.1,
		Lon: 34.8,
		Active: sim.Active{
			Kind:      "trajectory",
			CommandID: "cmd-1",
			Waypoints: []sim.LatLonAlt{
				{Lat: 32.1, Lon: 34.8, Alt: 1000},
				{Lat: 32.2, Lon: 34.9, Alt: 1200},
			},
			Cursor:    1,
			LoopsLeft: 2,
		},
	}
	out := toSSEState(in)
	encoded, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	js := string(encoded)
	if strings.Contains(js, "\"waypoints\"") {
		t.Fatalf("expected SSE state to omit waypoints, got %s", js)
	}
	if !strings.Contains(js, "\"command_id\":\"cmd-1\"") {
		t.Fatalf("expected command id to be preserved, got %s", js)
	}
}
