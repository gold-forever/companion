//go:build !linux && !windows && !darwin

package instance

import "errors"

// isCompanion is false where no release runs; tests replace it.
var isCompanion = func(int) bool { return false }

func stop(int) error { return errors.New("closing another copy is not supported here") }
