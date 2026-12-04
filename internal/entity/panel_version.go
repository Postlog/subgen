package entity

import (
	"errors"
	"fmt"
)

var (
	ErrUnsupportedPanelVersion = errors.New("unsupported 3x-ui panel version")
	ErrPanelVersionCheck       = errors.New("could not check panel version")
)

// PanelVersionError reports the release observed and the supported half-open range.
type PanelVersionError struct {
	Reported string
	Minimum  string
	Before   string
}

func (e *PanelVersionError) Error() string {
	return fmt.Sprintf("%v: %q (>= %s, < %s)", ErrUnsupportedPanelVersion, e.Reported, e.Minimum, e.Before)
}
func (e *PanelVersionError) Unwrap() error { return ErrUnsupportedPanelVersion }
