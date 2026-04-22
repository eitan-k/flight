package geo

import (
	"math"
	"testing"
)

func TestDistanceBearingKnownPairs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		lat1, lon1   float64
		lat2, lon2   float64
		wantDistM    float64
		wantBearingD float64
	}{
		{"tel_aviv_to_jerusalem", 32.0853, 34.7818, 31.7683, 35.2137, 53_980, 130.8},
		{"new_york_to_boston", 40.7128, -74.0060, 42.3601, -71.0589, 306_100, 53.0},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dist, bearing := DistanceBearing(tc.lat1, tc.lon1, tc.lat2, tc.lon2)
			if math.Abs(dist-tc.wantDistM) > tc.wantDistM*0.005 {
				t.Fatalf("distance got=%.1f want=%.1f", dist, tc.wantDistM)
			}
			if math.Abs(bearing-tc.wantBearingD) > 2.0 {
				t.Fatalf("bearing got=%.2f want~%.2f", bearing, tc.wantBearingD)
			}
		})
	}
}

func TestDestinationRoundTrip(t *testing.T) {
	t.Parallel()
	lat1, lon1 := 32.0853, 34.7818
	lat2, lon2 := 32.1, 34.8
	dist, bearing := DistanceBearing(lat1, lon1, lat2, lon2)
	gotLat, gotLon := Destination(lat1, lon1, bearing, dist)
	if math.Abs(gotLat-lat2) > 0.0005 {
		t.Fatalf("lat mismatch got=%.6f want=%.6f", gotLat, lat2)
	}
	if math.Abs(gotLon-lon2) > 0.0005 {
		t.Fatalf("lon mismatch got=%.6f want=%.6f", gotLon, lon2)
	}
}

func TestZeroDistance(t *testing.T) {
	t.Parallel()
	dist, bearing := DistanceBearing(10, 20, 10, 20)
	if dist != 0 || bearing != 0 {
		t.Fatalf("got dist=%.2f bearing=%.2f", dist, bearing)
	}
	lat, lon := Destination(10, 20, 270, 0)
	if lat != 10 || lon != 20 {
		t.Fatalf("got lat=%.2f lon=%.2f", lat, lon)
	}
}
