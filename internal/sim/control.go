package sim

import (
	"math"
	"time"

	"github.com/eitan-k/flight/internal/env"
	"github.com/eitan-k/flight/internal/geo"
)

func StepOnce(st *AircraftState, dt time.Duration, cfg Config, environment env.Environment) []string {
	c := cfg.withDefaults()
	dtS := dt.Seconds()

	if st.Active.Kind == "hold" {
		st.Speed = 0
		st.VNorth = 0
		st.VEast = 0
		st.VUp = 0
		return nil
	}

	var target *LatLonAlt
	if st.gotoTarget != nil {
		target = st.gotoTarget
	}

	desiredHeading := st.HeadingDeg
	desiredSpeed := 0.0
	targetAlt := st.Alt
	if target != nil {
		_, desiredHeading = geo.DistanceBearing(st.Lat, st.Lon, target.Lat, target.Lon)
		targetAlt = target.Alt
		if st.targetSpeed > 0 {
			desiredSpeed = st.targetSpeed
		} else {
			desiredSpeed = c.DefaultSpeed
		}
	}

	st.HeadingDeg = rotateToward(st.HeadingDeg, desiredHeading, c.TurnRateDPS*dtS)
	st.Speed += clamp(desiredSpeed-st.Speed, -c.AccelMax*dtS, c.AccelMax*dtS)
	if st.Speed < 0 {
		st.Speed = 0
	}
	vz := clamp(c.VzPGain*(targetAlt-st.Alt), -c.VzMax, c.VzMax)
	hr := st.HeadingDeg * math.Pi / 180.0

	st.VNorth = st.Speed * math.Cos(hr)
	st.VEast = st.Speed * math.Sin(hr)
	st.VUp = vz

	adjusted, warnings := environment.Apply(env.Snapshot{
		Lat:         st.Lat,
		Lon:         st.Lon,
		Alt:         st.Alt,
		VNorth:      st.VNorth,
		VEast:       st.VEast,
		VUp:         st.VUp,
		GroundSpeed: math.Hypot(st.VNorth, st.VEast),
		HeadingDeg:  st.HeadingDeg,
		CourseDeg:   st.CourseDeg,
	}, dt)
	st.VNorth = adjusted.VNorth
	st.VEast = adjusted.VEast
	st.VUp = adjusted.VUp

	lat := st.Lat + (st.VNorth*dtS)/6_371_000.0*180.0/math.Pi
	cosLat := math.Cos(lat * math.Pi / 180.0)
	if math.Abs(cosLat) > 1e-9 {
		st.Lon += (st.VEast * dtS) / (6_371_000.0 * cosLat) * 180.0 / math.Pi
	}
	st.Lat = lat
	st.Alt += st.VUp * dtS

	gs := math.Hypot(st.VNorth, st.VEast)
	if gs >= 0.01 {
		st.CourseDeg = geo.NormalizeHeadingDeg(math.Atan2(st.VEast, st.VNorth) * 180.0 / math.Pi)
	}

	if target != nil && reached(*st, *target, c) {
		if st.Active.Kind == "trajectory" && len(st.trajPoints) > 0 {
			advanceTrajectory(st, c)
			return warnings
		}
		toIdle(st)
	}
	return warnings
}

func advanceTrajectory(st *AircraftState, cfg Config) {
	st.trajCursor++
	if st.trajCursor >= len(st.trajPoints) {
		if st.trajLoops != 0 {
			st.trajCursor = 0
			if st.trajLoops > 0 {
				st.trajLoops--
			}
		} else {
			st.trajPoints = nil
			st.trajCursor = 0
			st.trajLoops = 0
			st.gotoTarget = nil
			toIdle(st)
			return
		}
	}
	wp := st.trajPoints[st.trajCursor]
	st.gotoTarget = &LatLonAlt{Lat: wp.Lat, Lon: wp.Lon, Alt: wp.Alt}
	if wp.Speed != nil {
		st.targetSpeed = *wp.Speed
	} else {
		st.targetSpeed = cfg.DefaultSpeed
	}
	st.Active.Cursor = st.trajCursor
	st.Active.LoopsLeft = st.trajLoops
}

func toIdle(st *AircraftState) {
	st.Active = Active{Kind: "idle"}
	st.gotoTarget = nil
	st.targetSpeed = 0
	st.Speed = 0
	st.VNorth = 0
	st.VEast = 0
	st.VUp = 0
}

func reached(st AircraftState, target LatLonAlt, cfg Config) bool {
	h, _ := geo.DistanceBearing(st.Lat, st.Lon, target.Lat, target.Lon)
	return h <= cfg.TolHorizM && math.Abs(st.Alt-target.Alt) <= cfg.TolVertM
}

func rotateToward(cur, desired, maxStep float64) float64 {
	cur = geo.NormalizeHeadingDeg(cur)
	desired = geo.NormalizeHeadingDeg(desired)
	diff := desired - cur
	if diff > 180 {
		diff -= 360
	}
	if diff < -180 {
		diff += 360
	}
	step := clamp(diff, -maxStep, maxStep)
	return geo.NormalizeHeadingDeg(cur + step)
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
