//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func space(folder string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(folder, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

// full says whether an error means that a drive is full.
func full(err error) bool { return errors.Is(err, syscall.ENOSPC) }

func obsidianOpen() bool { return false }

func showFolder(p string) error { return exec.Command("xdg-open", p).Start() }

func showWindow(address string) error { return exec.Command("xdg-open", address).Start() }

func findPlaces() (Places, error) {
	home, err := os.UserHomeDir()
	return Places{home, filepath.Join(home, "Documents"), filepath.Join(home, "Desktop")}, err
}

func findPython() Python { return Python{} }

func alone() bool { return true }

func message(text string) {}

func hide(*exec.Cmd) {}
