package main

import (
	"runtime"
	"syscall"
	"testing"
)

// When Go cleans up its memory it may shrink a stack, and then everything on it
// moves. What Windows writes during a call has to arrive all the same.
func TestAShortcutIsMadeWhileTheStackMoves(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := coInitializeEx.Call(0, 2); int32(r) >= 0 {
		defer coUninitialize.Call()
	}
	link, err := newLink()
	if err != nil {
		t.Fatal(err)
	}
	defer link.call(2)
	stop, stopped := make(chan bool), make(chan bool)
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
			}
		}
	}()
	defer func() { close(stop); <-stopped }()
	lost, all := 0, 300000
	for i := range all {
		if i%20 == 0 {
			large(200)
		}
		file, err := link.as(&syscall.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}})
		if err != nil {
			t.Fatal(err)
		}
		if file == nil {
			lost++
			continue
		}
		file.call(2)
	}
	if lost > 0 {
		t.Errorf("%d of %d answers were lost", lost, all)
	}
}

// large makes the stack grow.
//
//go:noinline
func large(n int) byte {
	var b [512]byte
	b[n%len(b)] = byte(n)
	if n > 0 {
		b[0] += large(n - 1)
	}
	return b[0] + b[n%len(b)]
}
