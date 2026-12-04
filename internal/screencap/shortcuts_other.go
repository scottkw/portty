//go:build !darwin

package screencap

// shortcuts_other.go: off macOS there are no symbolic hot keys, so the read
// fails and the shortcuts field is left out of the hello.

import "errors"

func readSymbolicHotKeys() ([]byte, error) {
	return nil, errors.New("screencap: the symbolic hot keys are macOS only")
}
