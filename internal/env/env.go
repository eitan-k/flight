package env

import "time"

type Snapshot struct {
	Lat         float64
	Lon         float64
	Alt         float64
	VNorth      float64
	VEast       float64
	VUp         float64
	GroundSpeed float64
	HeadingDeg  float64
	CourseDeg   float64
}

type Point struct {
	Lat float64
	Lon float64
	Alt float64
}

type Command struct {
	Kind      string
	Start     *Point
	Target    *Point
	Waypoints []Point
}

type Environment interface {
	Apply(s Snapshot, dt time.Duration) (adjusted Snapshot, warnings []string)
	MinAltitude(lat, lon float64) float64
	PreScan(cmd Command) []string
}

type NoEnv struct{}

func (NoEnv) Apply(s Snapshot, _ time.Duration) (Snapshot, []string) {
	return s, nil
}

func (NoEnv) MinAltitude(_, _ float64) float64 {
	return -1e9
}

func (NoEnv) PreScan(_ Command) []string {
	return nil
}
