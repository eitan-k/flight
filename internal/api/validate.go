package api

import (
	"errors"
	"fmt"
)

func validateLatLonAlt(lat, lon, alt float64) error {
	if lat < -90 || lat > 90 {
		return fieldErr("INVALID_LATITUDE", "lat must be in [-90,90]", "lat")
	}
	if lon < -180 || lon > 180 {
		return fieldErr("INVALID_LONGITUDE", "lon must be in [-180,180]", "lon")
	}
	if alt < -500 || alt > 20000 {
		return fieldErr("INVALID_ALTITUDE", "alt must be in [-500,20000]", "alt")
	}
	return nil
}

func validateSpeed(speed *float64) error {
	if speed == nil {
		return nil
	}
	if *speed <= 0 || *speed > 350 {
		return fieldErr("INVALID_SPEED", "speed must be in (0,350]", "speed")
	}
	return nil
}

type fieldValidationError struct {
	code    string
	message string
	field   string
}

func (e fieldValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.code, e.message)
}

func fieldErr(code, message, field string) error {
	return fieldValidationError{code: code, message: message, field: field}
}

func asFieldValidation(err error) (fieldValidationError, bool) {
	var out fieldValidationError
	ok := errors.As(err, &out)
	return out, ok
}
