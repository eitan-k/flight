package sim

import (
	"math"
	"time"
)

type LatLonAlt struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	Alt float64 `json:"alt"`
}

type Active struct {
	Kind      string      `json:"kind"`
	CommandID string      `json:"command_id,omitempty"`
	Target    *LatLonAlt  `json:"target,omitempty"`
	Waypoints []LatLonAlt `json:"waypoints,omitempty"`
	Cursor    int         `json:"cursor,omitempty"`
	LoopsLeft int         `json:"loops_left,omitempty"`
}

type Snapshot struct {
	Lat         float64  `json:"lat"`
	Lon         float64  `json:"lon"`
	Alt         float64  `json:"alt"`
	VNorth      float64  `json:"v_north"`
	VEast       float64  `json:"v_east"`
	VUp         float64  `json:"v_up"`
	GroundSpeed float64  `json:"ground_speed"`
	HeadingDeg  float64  `json:"heading_deg"`
	CourseDeg   float64  `json:"course_deg"`
	TimestampMs int64    `json:"timestamp_unix_ms"`
	Active      Active   `json:"active_command"`
	Warnings    []string `json:"warnings,omitempty"`
}

type Config struct {
	StartLat      float64
	StartLon      float64
	StartAlt      float64
	TurnRateDPS   float64
	VzMax         float64
	VzPGain       float64
	AccelMax      float64
	DefaultSpeed  float64
	TolHorizM     float64
	TolVertM      float64
	Now           func() time.Time
	Tick          time.Duration
	DrainDeadline time.Duration
}

func (c Config) withDefaults() Config {
	if c.TurnRateDPS == 0 {
		c.TurnRateDPS = 30
	}
	if c.VzMax == 0 {
		c.VzMax = 5
	}
	if c.VzPGain == 0 {
		c.VzPGain = 0.5
	}
	if c.AccelMax == 0 {
		c.AccelMax = 2
	}
	if c.DefaultSpeed == 0 {
		c.DefaultSpeed = 100
	}
	if c.TolHorizM == 0 {
		c.TolHorizM = 50
	}
	if c.TolVertM == 0 {
		c.TolVertM = 10
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Tick == 0 {
		c.Tick = 50 * time.Millisecond
	}
	if c.DrainDeadline == 0 {
		c.DrainDeadline = 100 * time.Millisecond
	}
	return c
}

type AircraftState struct {
	Lat        float64
	Lon        float64
	Alt        float64
	VNorth     float64
	VEast      float64
	VUp        float64
	Speed      float64
	HeadingDeg float64
	CourseDeg  float64

	Active      Active
	Spawn       LatLonAlt
	gotoTarget  *LatLonAlt
	trajPoints  []Waypoint
	trajCursor  int
	trajLoops   int
	targetSpeed float64
}

func NewInitialState(cfg Config) AircraftState {
	c := cfg.withDefaults()
	spawn := LatLonAlt{Lat: c.StartLat, Lon: c.StartLon, Alt: c.StartAlt}
	return AircraftState{
		Lat:    c.StartLat,
		Lon:    c.StartLon,
		Alt:    c.StartAlt,
		Spawn:  spawn,
		Active: Active{Kind: "idle"},
	}
}

func SnapshotFromState(st AircraftState, now time.Time) Snapshot {
	return Snapshot{
		Lat:         st.Lat,
		Lon:         st.Lon,
		Alt:         st.Alt,
		VNorth:      st.VNorth,
		VEast:       st.VEast,
		VUp:         st.VUp,
		GroundSpeed: hypot(st.VNorth, st.VEast),
		HeadingDeg:  st.HeadingDeg,
		CourseDeg:   st.CourseDeg,
		TimestampMs: now.UnixMilli(),
		Active:      st.Active,
	}
}

func hypot(a, b float64) float64 {
	return math.Hypot(a, b)
}
