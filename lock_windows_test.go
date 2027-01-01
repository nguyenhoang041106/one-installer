package main

import (
	"os/exec"
	"syscall"
	"testing"
)

// lock holds a file open so that no other program can read, rename or delete it.
func lock(t *testing.T, p string) func() {
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { syscall.CloseHandle(h) }
}

// link makes a junction, which needs no special rights.
func link(t *testing.T, to, at string) {
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, to).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
