// Second Brain installer backs up an Obsidian vault, puts finished tools beside
// it and takes all of it back again. It works offline.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "1.0.0"

func main() {
	home := flag.String("home", "", "another user folder, for tests")
	python := flag.String("python", "", "another folder with Python, for tests")
	port := flag.Int("port", 0, "port to use on this computer (0 picks a free one)")
	quiet := flag.Bool("no-window", false, "do not open a window")
	vault := flag.String("vault", "", "with -install: the vault")
	want := flag.String("install", "", "install without a page: all, or names such as centre,money")
	undo := flag.String("undo", "", "undo without a page: tools, or vault")
	goOn := flag.Bool("go-on", false, "finish without a page what was stopped")
	flag.Parse()

	p, err := findPlaces()
	if *home != "" {
		p, err = Places{*home, filepath.Join(*home, "Documents"), filepath.Join(*home, "Desktop")}, nil
	}
	if err != nil {
		fail(err)
	}
	a, err := NewApp(p)
	if err != nil {
		fail(err)
	}
	a.self, _ = os.Executable()
	if *python != "" {
		a.python = choosePython([]string{*python}, askPython)
	} else {
		a.python = findPython()
	}
	if *want != "" || *undo != "" || *goOn {
		if err := direct(a, *vault, *want, *undo, *goOn); err != nil {
			fmt.Println(sentence(err))
			os.Exit(1)
		}
		return
	}
	if *home == "" && !alone() {
		message("The installer is already open. Look for its window in the taskbar.")
		return
	}

	// 127.0.0.1 can only be reached from this computer.
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fail(err)
	}
	address := "http://" + l.Addr().String() + "/"
	s := NewServer(l.Addr().String(), a)
	fmt.Println("Open this address in your browser: " + address)
	if !*quiet {
		s.StopWhenUnused(5*time.Minute, 15*time.Second, func() {
			s.Wait() // what is running gets to its end
			os.Exit(0)
		})
		if err := showWindow(address); err != nil {
			message("No window could be opened. Open this address in your browser: " + address)
		}
	}
	fail(http.Serve(l, s))
}

func fail(err error) {
	fmt.Println(sentence(err))
	message("The installer could not start. " + sentence(err))
	os.Exit(1)
}

// direct does one thing without a page and prints the result as data.
func direct(a *App, vault, want, undo string, goOn bool) error {
	ctx, tell := context.Background(), func(Progress) {}
	var r any
	var err error
	switch {
	case goOn:
		r, err = a.GoOn(ctx, tell)
	case want != "":
		ids := strings.Split(want, ",")
		if want == "all" {
			ids = nil
			for _, u := range catalog {
				ids = append(ids, u.ID)
			}
		}
		r, err = a.Install(ctx, vault, ids, tell)
	case undo == "tools":
		r, err = a.Undo(ctx, false, "", "", tell)
	case undo == "vault":
		var l *UndoLook
		if l, err = a.LookAtUndo(ctx, "", tell); err == nil {
			r, err = a.Undo(ctx, true, l.Backup, l.Code, tell)
		}
	default:
		err = errors.New("the undo is either tools or vault")
	}
	if err == errNothing {
		fmt.Println(sentence(err))
		return nil
	} else if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r, "", " ")
	fmt.Println(string(b))
	return nil
}
