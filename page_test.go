package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVaultsComeFromObsidian(t *testing.T) {
	a, vault := ready(t)
	data := t.TempDir()
	other := filepath.Join(t.TempDir(), "Ghi chú cũ")
	put(t, other, ".obsidian/app.json", "{}")
	list := map[string]any{"vaults": map[string]any{
		"1": map[string]any{"path": other, "ts": 200},
		"2": map[string]any{"path": vault, "ts": 100},
		"3": map[string]any{"path": filepath.Join(other, "gone"), "ts": 300},
	}}
	b, _ := json.Marshal(list)
	put(t, data, "obsidian/obsidian.json", string(b))
	if got := a.vaults(data); !slices.Equal(got, []string{vault, other}) {
		t.Errorf("vaults: %q", got)
	}
	if got := a.vaults(t.TempDir()); !slices.Equal(got, []string{vault}) {
		t.Errorf("without Obsidian's list: %q", got)
	}
}

func TestPythonIsTheFirstThatWorks(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"old", "broken", "good", "later"} {
		put(t, root, name+"/python.exe", "")
		put(t, root, name+"/pythonw.exe", "")
	}
	put(t, root, "half/python.exe", "")
	answers := map[string]string{"old": "3.8 yes", "good": "3.10 yes", "later": "3.13 yes", "half": "3.12 yes"}
	ask := func(p string) (string, error) {
		if s, ok := answers[filepath.Base(filepath.Dir(p))]; ok {
			return s + "\r\n", nil
		}
		return "", errors.New("does not start")
	}
	var folders []string
	for _, name := range []string{"missing", "half", "old", "broken", "good", "later"} {
		folders = append(folders, filepath.Join(root, name))
	}
	p := choosePython(folders, ask)
	if p.Version != "3.10" || p.Window != filepath.Join(root, "good", "pythonw.exe") {
		t.Errorf("python: %+v", p)
	}
	if p := choosePython(folders[:4], ask); p.Window != "" {
		t.Errorf("python: %+v", p)
	}
}

func TestStepsAreOnlyForWhatIsInstalled(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "centre")
	if s := a.steps(); len(s) != 0 {
		t.Errorf("the command centre needs nothing from him: %+v", s)
	}
	install(t, a, vault, "panel", "desk")
	s := a.steps()
	if len(s) != 2 || !strings.Contains(s[0].Text, "advisor-panel.zip") || !strings.Contains(s[0].Text, "shared-desk-skill.zip") {
		t.Errorf("steps: %+v", s)
	}
	html := read(t, a.tools, "START HERE.html")
	for _, part := range []string{"Command centre", "Advisor panel", "shared-desk-skill.zip", "Programs/Advisor%20panel/"} {
		if !strings.Contains(html, part) {
			t.Errorf("START HERE.html does not hold %q", part)
		}
	}
	if strings.Contains(html, "Parts brain") {
		t.Error("START HERE.html names a tool that is not installed")
	}
	note := read(t, a.tools, "Note for Claude.md")
	for _, part := range []string{vault, a.tools, a.desk(), "Command centre 1.0.2", a.state.Backups[0].File} {
		if !strings.Contains(note, part) {
			t.Errorf("the note does not hold %q", part)
		}
	}
}

// Every guide that START HERE.html links to has to be there.
func TestGuidesAreThere(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, everything()...)
	for _, u := range catalog {
		if !there(a.tools, u.folder()+"/"+u.guide) {
			t.Errorf("%s has no %s", u.Name, u.guide)
		}
		if u.open != "" && !there(a.tools, u.folder()+"/"+u.open) {
			t.Errorf("%s has no %s", u.Name, u.open)
		}
	}
}

func TestTheOrderPutsFirstWhatOthersRead(t *testing.T) {
	at := map[string]int{}
	for i, u := range inOrder() {
		at[u.ID] = i
	}
	if len(at) != len(catalog) {
		t.Fatalf("%d of %d have a place", len(at), len(catalog))
	}
	for _, pair := range [][2]string{{"freshness", "centre"}, {"money", "centre"}, {"importer", "book"}} {
		if at[pair[0]] > at[pair[1]] {
			t.Errorf("%s comes after %s", pair[0], pair[1])
		}
	}
}

type page struct {
	t *testing.T
	s *Server
}

func (p page) ask(method, path string, body any) (int, map[string]any) {
	p.t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Host = "127.0.0.1:5"
	r.Header.Set("X-Installer", "1")
	w := httptest.NewRecorder()
	p.s.ServeHTTP(w, r)
	var v map[string]any
	json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func (p page) wait() map[string]any {
	p.t.Helper()
	for range 600 {
		if _, v := p.ask("GET", "/api/state", nil); v["Running"] != true {
			return v
		}
		time.Sleep(20 * time.Millisecond)
	}
	p.t.Fatal("it does not come to an end")
	return nil
}

func TestThePageInstallsAndUndoes(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	p := page{t, NewServer("127.0.0.1:5", a)}
	v := p.wait()
	if v["Phase"] != "" || len(v["Upgrades"].([]any)) != len(catalog) {
		t.Fatalf("state: %v", v)
	}
	if code, _ := p.ask("POST", "/api/install", map[string]any{"Vault": vault, "Want": []string{"centre", "desk"}}); code != 200 {
		t.Fatal(code)
	}
	v = p.wait()
	if v["Phase"] != "done" || v["Error"] != nil || v["Done"] == nil || len(v["Steps"].([]any)) != 2 {
		t.Fatalf("after the install: %v", v)
	}
	put(t, vault, "wiki/new.md", "written later")
	p.ask("POST", "/api/look", map[string]any{})
	v = p.wait()
	look := v["Look"].(map[string]any)
	if got := look["New"].([]any); len(got) != 1 || got[0] != "wiki/new.md" {
		t.Fatalf("look: %v", look)
	}
	put(t, vault, "wiki/newer.md", "written after the list")
	p.ask("POST", "/api/undo", map[string]any{"Restore": true, "Backup": look["Backup"], "Code": look["Code"]})
	v = p.wait()
	if v["Phase"] != "done" || v["Error"] == nil || len(v["Look"].(map[string]any)["New"].([]any)) != 2 {
		t.Fatalf("an old list has to bring the new one: %v", v)
	}
	look = v["Look"].(map[string]any)
	p.ask("POST", "/api/undo", map[string]any{"Restore": true, "Backup": look["Backup"], "Code": look["Code"]})
	v = p.wait()
	if v["Phase"] != "undone" || v["Undone"] == nil {
		t.Fatalf("after the undo: %v", v)
	}
	same(t, "the vault", before, picture(t, vault))
}

func TestThePageStopsAndGoesOn(t *testing.T) {
	a, vault := ready(t)
	p := page{t, NewServer("127.0.0.1:5", a)}
	old := touch
	t.Cleanup(func() { touch = old })
	n := 0
	touch = func(what, name string) error {
		if strings.Contains(name, "Programs") {
			if n++; n == 20 {
				go p.ask("POST", "/api/stop", nil)
				time.Sleep(100 * time.Millisecond)
			}
		}
		return nil
	}
	p.ask("POST", "/api/install", map[string]any{"Vault": vault, "Want": []string{"centre"}})
	v := p.wait()
	if v["Phase"] != "placing" || v["Stopped"] != true {
		t.Fatalf("after the stop: %v %v", v["Phase"], v["Error"])
	}
	p.ask("POST", "/api/go-on", nil)
	if v = p.wait(); v["Phase"] != "done" {
		t.Fatalf("after going on: %v", v)
	}
}

// A problem before the first file is placed leaves everything as it was, so
// that the tick list comes again and not a half install.
func TestABackupThatFailsIsNoInstall(t *testing.T) {
	a, vault := ready(t)
	free := lock(t, filepath.Join(vault, "index.md"))
	p := page{t, NewServer("127.0.0.1:5", a)}
	p.ask("POST", "/api/install", map[string]any{"Vault": vault, "Want": []string{"centre"}})
	v := p.wait()
	if v["Phase"] != "" || !strings.Contains(v["Error"].(string), "index.md") {
		t.Fatalf("after the failed backup: %v %v", v["Phase"], v["Error"])
	}
	free()
	install(t, a, vault, "centre")
	free = lock(t, filepath.Join(vault, "index.md"))
	defer free()
	p.ask("POST", "/api/install", map[string]any{"Vault": vault, "Want": []string{"guard"}})
	if v = p.wait(); v["Phase"] != "done" || v["Error"] == nil {
		t.Fatalf("after the failed backup of a second install: %v %v", v["Phase"], v["Error"])
	}
	if len(program(t, a.places.Home).state.Installed) != 1 {
		t.Error("the record is wrong")
	}
}

func TestOnlyThePageIsAnswered(t *testing.T) {
	a, _ := ready(t)
	s := NewServer("127.0.0.1:5", a)
	for _, c := range []struct{ host, head, path string }{{"evil.example", "1", "/api/state"}, {"127.0.0.1:5", "", "/api/state"}, {"evil.example", "", "/"}} {
		r := httptest.NewRequest("GET", c.path, nil)
		r.Host = c.host
		r.Header.Set("X-Installer", c.head)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "127.0.0.1:5"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Second Brain") {
		t.Errorf("the page: %d", w.Code)
	}
}

// What a stop during the backup leaves in the folder of the backups goes with the next one.
func TestAHalfBackupIsClearedAway(t *testing.T) {
	a, vault := ready(t)
	put(t, a.backups, "Second Brain 2027-01-01 10.00.zip"+".part", "half")
	put(t, a.backups, "something else.zip.part", "not ours")
	install(t, a, vault, "centre")
	if there(a.backups, "Second Brain 2027-01-01 10.00.zip.part") || !there(a.backups, "something else.zip.part") {
		t.Error("the half backup is still there, or something else is gone")
	}
	if list, _ := os.ReadDir(a.backups); len(list) != 2 {
		t.Errorf("%d files", len(list))
	}
}

func TestUndoWithNothingInstalledIsNoFailure(t *testing.T) {
	a, vault := ready(t)
	if err := direct(a, vault, "", "tools", false); err != nil {
		t.Errorf("undo with nothing installed: %v", err)
	}
	if _, err := a.Undo(t.Context(), false, "", "", func(Progress) {}); err == nil {
		t.Error("the page should still hear that there is nothing to undo")
	}
}
