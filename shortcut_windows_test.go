package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Go moves a stack when it has to grow. A shortcut is made here at 600 depths of
// a fresh stack, so at some of them that happens while Windows is being called.
func TestAShortcutIsMadeWhileTheStackGrows(t *testing.T) {
	dir := t.TempDir()
	for depth := range 600 {
		done := make(chan error)
		p := filepath.Join(dir, fmt.Sprint(depth)+".lnk")
		go func() { done <- deep(depth, p) }()
		if err := <-done; err != nil {
			t.Fatalf("at depth %d: %v", depth, err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("at depth %d: %v", depth, err)
		}
	}
}

//go:noinline
func deep(n int, p string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("it crashed: %v", r)
		}
	}()
	return down(n, p)
}

//go:noinline
func down(n int, p string) error {
	if n == 0 {
		return makeLink(p, Link{target: `C:\Windows\notepad.exe`, about: "a test"})
	}
	return down(n-1, p)
}
