//go:build !darwin

package main

import (
	"errors"
	"time"
)

func measure(string, time.Duration, time.Time) (figures, error) {
	return figures{}, errors.New("measures macOS only")
}
