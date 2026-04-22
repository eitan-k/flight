package geo

import "math"

const earthRadiusM = 6_371_000.0

func NormalizeHeadingDeg(v float64) float64 {
	out := math.Mod(v, 360.0)
	if out < 0 {
		out += 360.0
	}
	return out
}

func DistanceBearing(lat1, lon1, lat2, lon2 float64) (distanceM, bearingDeg float64) {
	latMidRad := ((lat1 + lat2) / 2.0) * math.Pi / 180.0
	dx := (lon2 - lon1) * math.Pi / 180.0 * math.Cos(latMidRad) * earthRadiusM
	dy := (lat2 - lat1) * math.Pi / 180.0 * earthRadiusM
	distanceM = math.Hypot(dx, dy)
	if distanceM == 0 {
		return 0, 0
	}
	return distanceM, NormalizeHeadingDeg(math.Atan2(dx, dy)*180.0/math.Pi)
}

func Destination(lat, lon, bearingDeg, distanceM float64) (outLat, outLon float64) {
	if distanceM == 0 {
		return lat, lon
	}
	br := NormalizeHeadingDeg(bearingDeg) * math.Pi / 180.0
	dNorth := math.Cos(br) * distanceM
	dEast := math.Sin(br) * distanceM
	outLat = lat + (dNorth/earthRadiusM)*180.0/math.Pi
	c := math.Cos(outLat * math.Pi / 180.0)
	if math.Abs(c) < 1e-9 {
		return outLat, lon
	}
	outLon = lon + (dEast/(earthRadiusM*c))*180.0/math.Pi
	return outLat, outLon
}
