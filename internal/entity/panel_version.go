package entity

import (
	"errors"
	"fmt"
)

var (
	ErrUnsupportedPanelVersion = errors.New("unsupported 3x-ui panel version")
	ErrPanelVersionCheck       = errors.New("could not check panel version")
)

// PanelVersionError reports the release observed and the required minimum.
type PanelVersionError struct {
	Reported string
	Minimum  string
}

func (e *PanelVersionError) Error() string {
	return fmt.Sprintf("%v: %q (minimum %s)", ErrUnsupportedPanelVersion, e.Reported, e.Minimum)
}
func (e *PanelVersionError) Unwrap() error { return ErrUnsupportedPanelVersion }
