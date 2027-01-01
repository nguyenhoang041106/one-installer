//go:build !windows

package main

import (
	"errors"
	"os"
	"testing"
)

// lock makes a file as unusable as an open one on Windows, where the real
// thing is tested.
func lock(t *testing.T, p string) func() {
	old := touch
	touch = func(what, path string) error {
		if path == p {
			return errors.New("the file is in use")
		}
		return old(what, path)
	}
	return func() { touch = old }
}

func link(t *testing.T, to, at string) {
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}
