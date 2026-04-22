package env

import "time"

type Environment interface {
	Apply(s any, dt time.Duration) (adjusted any, warnings []string)
	MinAltitude(lat, lon float64) float64
	PreScan(cmd any) []string
}

type NoEnv struct{}

func (NoEnv) Apply(s any, _ time.Duration) (any, []string) {
	return s, nil
}

func (NoEnv) MinAltitude(_, _ float64) float64 {
	return -1e9
}

func (NoEnv) PreScan(_ any) []string {
	return nil
}
