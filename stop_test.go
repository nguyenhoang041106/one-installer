package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The program is stopped in a process of its own, without a chance to tidy up,
// as when the power goes.
func TestMain(m *testing.M) {
	if at, _ := strconv.Atoi(os.Getenv("SB_STOP_AT")); at > 0 {
		n := 0
		touch = func(what, p string) error {
			if n++; n == at {
				os.Exit(99)
			}
			return nil
		}
		if err := stopJob(os.Getenv("SB_HOME"), os.Getenv("SB_JOB")); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("steps", n)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

var stopTicks = []string{"centre", "freshness", "panel", "desk"}

func stopJob(home, job string) error {
	a, err := NewApp(Places{Home: home, Documents: filepath.Join(home, "Documents"), Desktop: filepath.Join(home, "Desktop")})
	if err != nil {
		return err
	}
	a.python = Python{Window: "pythonw.exe", Version: "3.10"}
	ctx := context.Background()
	switch job {
	case "install":
		_, err = a.Install(ctx, filepath.Join(home, "Documents", "Second Brain"), stopTicks, quiet)
	case "undo":
		var l *UndoLook
		if l, err = a.LookAtUndo(ctx, "", quiet); err == nil {
			_, err = a.Undo(ctx, true, l.Backup, l.Code, quiet)
		}
	case "go on":
		_, err = a.GoOn(ctx, quiet)
	}
	return err
}

// stopAt runs a job and stops it before a step. It says how many steps there
// were when the job came to its end first.
func stopAt(t *testing.T, home, job string, step int) (ended bool, steps int) {
	t.Helper()
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "SB_STOP_AT="+strconv.Itoa(step), "SB_HOME="+home, "SB_JOB="+job)
	out, err := c.CombinedOutput()
	if c.ProcessState.ExitCode() == 99 {
		return false, 0
	}
	if err != nil {
		t.Fatalf("%s: %v %s", job, err, out)
	}
	fmt.Sscanf(strings.TrimSpace(string(out)), "steps %d", &steps)
	return true, steps
}

// points are steps spread over a job: every one at the start and the end, and
// some between.
func points(all int) []int {
	var out []int
	for i := 1; i <= all; i++ {
		if i <= 4 || i > all-4 || i%(all/24+1) == 0 {
			out = append(out, i)
		}
	}
	return out
}

// notStopped: a file that a virus scanner held for a moment is opened twice,
// so the run that counted may have a few steps more than this one.
func notStopped(t *testing.T, n, steps int) {
	t.Helper()
	if n <= steps || n > steps+20 {
		t.Fatalf("it was not stopped at step %d of %d", n, steps)
	}
	t.Skipf("this run had only %d steps", steps)
}

func TestAnInstallStoppedAnywhereCanGoOnOrBeUndone(t *testing.T) {
	a, vault := ready(t)
	start := t.TempDir()
	if err := os.CopyFS(start, os.DirFS(a.places.Home)); err != nil {
		t.Fatal(err)
	}
	_, all := stopAt(t, a.places.Home, "install", 1<<30)
	want := finished(t, a.places.Home)
	t.Logf("%d steps", all)
	for _, n := range points(all) {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			home := filepath.Join(t.TempDir(), "home")
			if err := os.CopyFS(home, os.DirFS(start)); err != nil {
				t.Fatal(err)
			}
			v := filepath.Join(home, "Documents", "Second Brain")
			before := picture(t, v)
			if ended, steps := stopAt(t, home, "install", n); ended {
				notStopped(t, n, steps)
			}
			same(t, "the vault after the stop", before, picture(t, v))
			other := filepath.Join(t.TempDir(), "home")
			if err := os.CopyFS(other, os.DirFS(home)); err != nil {
				t.Fatal(err)
			}

			b := program(t, home)
			if b.state.Phase == "" { // stopped before the first record: it starts anew
				install(t, b, v, stopTicks...)
			} else if _, err := b.GoOn(context.Background(), quiet); err != nil {
				t.Fatal(err)
			}
			if got := finished(t, home); got != want {
				t.Errorf("going on did not bring the same:\n%s\nand it should be\n%s", got, want)
			}
			same(t, "the vault after going on", before, picture(t, v))
			undo(t, b, false)
			if got := left(t, b, v); len(got) != 0 {
				t.Errorf("left after going on and undoing: %q", got)
			}

			c := program(t, other)
			if c.state.Phase != "" {
				undo(t, c, false)
			}
			if got := left(t, c, filepath.Join(other, "Documents", "Second Brain")); len(got) != 0 && c.state.Phase != "" {
				t.Errorf("left after undoing at once: %q", got)
			}
		})
	}
	_ = vault
}

// finished is the list of files of an install, without backups.
func finished(t *testing.T, home string) string {
	a := program(t, home)
	if a.state.Phase != "done" {
		t.Errorf("phase %q", a.state.Phase)
	}
	return strings.Join(left(t, a, filepath.Join(home, "Documents", "Second Brain")), "\n")
}

func TestAnUndoStoppedAnywhereCanGoOn(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	stopAt(t, a.places.Home, "install", 1<<30)
	used(t, vault)
	weeks := picture(t, vault)
	start := t.TempDir()
	if err := os.CopyFS(start, os.DirFS(a.places.Home)); err != nil {
		t.Fatal(err)
	}
	// Counted on a copy, like the others: on Windows a copy loses the mark "read-only", so it takes fewer steps.
	whole := filepath.Join(t.TempDir(), "home")
	if err := os.CopyFS(whole, os.DirFS(start)); err != nil {
		t.Fatal(err)
	}
	moveRecord(t, whole, a.places.Home)
	_, all := stopAt(t, whole, "undo", 1<<30)
	same(t, "the vault after an undo", withoutTimes(withoutGit(before)), withoutTimes(withoutGit(picture(t, filepath.Join(whole, "Documents", "Second Brain")))))
	stopAt(t, a.places.Home, "undo", 1<<30)
	same(t, "the vault after an undo in place", withoutGit(before), withoutGit(picture(t, vault)))
	t.Logf("%d steps", all)
	for _, n := range points(all) {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			home := filepath.Join(t.TempDir(), "home")
			if err := os.CopyFS(home, os.DirFS(start)); err != nil {
				t.Fatal(err)
			}
			// The record names the vault and the backups by their whole path.
			moveRecord(t, home, a.places.Home)
			v := filepath.Join(home, "Documents", "Second Brain")
			if ended, steps := stopAt(t, home, "undo", n); ended {
				notStopped(t, n, steps)
			}
			b := program(t, home)
			if b.state.Phase != "undoing" {
				undo(t, b, true)
			} else {
				if b.state.Undo.Before != "" {
					put(t, v, "wiki/after the stop.md", "written between the stop and the rest")
				}
				r, err := b.GoOn(context.Background(), quiet)
				if err != nil {
					t.Fatal(err)
				}
				if late := r.(*Undone).Late; late != "" {
					if read(t, late, "wiki/after the stop.md") != "written between the stop and the rest" {
						t.Error("the late note is not kept")
					}
				}
			}
			after := withoutTimes(withoutGit(picture(t, v)))
			same(t, "the vault", withoutTimes(withoutGit(before)), after)
			if got := left(t, b, v); len(got) != 0 {
				t.Errorf("left behind: %q", got)
			}
			// Everything from the weeks between is still in some copy.
			for name, text := range withoutTimes(weeks) {
				if !strings.HasSuffix(name, "/") && !strings.HasPrefix(name, ".git/") && !somewhere(t, b.backups, name, text) {
					t.Errorf("%q is lost", name)
				}
			}
		})
	}
}

func somewhere(t *testing.T, backups, name, text string) bool {
	list, _ := filepath.Glob(filepath.Join(backups, "*.zip"))
	for _, p := range list {
		if b, err := fromBackup(p, name); err == nil && string(b) == text {
			return true
		}
	}
	return false
}

func withoutTimes(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		_, out[k], _ = strings.Cut(v, " ")
	}
	return out
}

func moveRecord(t *testing.T, home, was string) {
	p := filepath.Join(home, "Documents", "Second Brain tools", "Installer", "state.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	esc := func(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }
	if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(b), esc(was), esc(home))), 0o644); err != nil {
		t.Fatal(err)
	}
}
