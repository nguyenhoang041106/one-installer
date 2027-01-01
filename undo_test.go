package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func undo(t *testing.T, a *App, restore bool) *Undone {
	t.Helper()
	l, err := a.LookAtUndo(context.Background(), "", quiet)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.Undo(context.Background(), restore, l.Backup, l.Code, quiet)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// left is every file below the home folder that is not in the vault, a backup
// or the folder of the installer itself.
func left(t *testing.T, a *App, vault string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(a.places.Home, func(p string, d fs.DirEntry, err error) error {
		if d.IsDir() && (p == vault || p == a.backups || p == filepath.Join(a.tools, "Installer")) {
			return fs.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(a.places.Home, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

func TestUndoTakesEverythingAway(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	install(t, a, vault, everything()...)
	undo(t, a, false)
	same(t, "the vault", before, picture(t, vault))
	if got := left(t, a, vault); len(got) != 0 {
		t.Errorf("left behind: %q", got)
	}
	if there(a.places.Documents, "Claude desk") || there(a.tools, "Programs") {
		t.Error("empty folders are left")
	}
	install(t, a, vault, "lab")
	if !there(a.tools, "Programs/Vault test lab/vault_test_lab.py") {
		t.Error("it cannot be installed again after an undo")
	}
}

func TestUndoKeepsWhatHeMade(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, everything()...)
	mine := map[string]string{
		filepath.Join(a.tools, "Programs", "Book of your year", "My books", "2026.json"):   "my book",
		filepath.Join(a.tools, "Programs", "Money cockpit", "data.json"):                   "my numbers",
		filepath.Join(a.tools, "Programs", "Command centre", "settings.txt"):               "my settings",
		filepath.Join(a.tools, "Programs", "Fact freshness", "settings.json"):              "my rules",
		filepath.Join(a.places.Documents, "Claude desk", "Files", "001 essay", "essay.md"): "my essay",
	}
	for p, text := range mine {
		put(t, filepath.Dir(p), filepath.Base(p), text)
	}
	for _, made := range []string{"Fact freshness/results/freshness.json", "Command centre/output/Command centre.html", "Parts brain/parts/__pycache__/a.cpython-310.pyc"} {
		put(t, a.tools, "Programs/"+made, "made by the program")
	}
	put(t, a.tools, "Programs/Safe-edit guard/settings.json", `{"vault": "x"}`) // the program writes this again each time
	l, err := a.LookAtUndo(context.Background(), "", quiet)
	if err != nil {
		t.Fatal(err)
	}
	r := undo(t, a, false)
	for p, text := range mine {
		if b, err := os.ReadFile(p); err != nil || string(b) != text {
			t.Errorf("%s: %q, %v", p, b, err)
		}
		if !slices.ContainsFunc(r.Kept, func(k string) bool { return strings.HasPrefix(p, k) }) || !slices.ContainsFunc(l.Kept, func(k string) bool { return strings.HasPrefix(p, k) }) {
			t.Errorf("%s is not named: before %q, after %q", p, l.Kept, r.Kept)
		}
	}
	if !there(a.places.Documents, "Claude desk/Desk.md") {
		t.Error("the desk holds work, so it has to stay whole")
	}
	for _, p := range left(t, a, vault) {
		full := filepath.Join(a.places.Home, filepath.FromSlash(p))
		if _, ok := mine[full]; !ok && !strings.HasPrefix(p, "Documents/Claude desk/") {
			t.Errorf("left behind: %s", p)
		}
	}
}

// used changes a vault the way some weeks of work do.
func used(t *testing.T, vault string) {
	put(t, vault, "index.md", "# Index\n\nnew line\n")
	put(t, vault, "wiki/new note.md", "written after the install")
	put(t, vault, "wiki/new folder/Ghi chú mới.md", "also")
	put(t, vault, ".obsidian/workspace.json", `{"a":2}`)
	put(t, vault, ".git/HEAD", "ref: refs/heads/other\n")
	put(t, vault, ".git/objects/cc/new", "a later save point")
	if err := os.Remove(filepath.Join(vault, "Due.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(vault, "inbox")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(vault, "empty.md"), filepath.Join(vault, "EMPTY.md")); err != nil {
		t.Fatal(err)
	}
}

func withoutGit(m map[string]string) map[string]string {
	out := maps.Clone(m)
	for k := range out {
		if strings.HasPrefix(k, ".git/") {
			delete(out, k)
		}
	}
	return out
}

func TestUndoSaysFirstWhatChangedInTheVault(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "lab")
	used(t, vault)
	l, err := a.LookAtUndo(context.Background(), "", quiet)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(l.Changed, []string{"index.md"}) || !slices.Equal(l.New, []string{"EMPTY.md", "wiki/new folder/Ghi chú mới.md", "wiki/new note.md"}) ||
		!slices.Equal(l.Gone, []string{"Due.md", "empty.md"}) || l.AppFiles != 1 {
		t.Errorf("changed %q, new %q, gone %q, app files %d", l.Changed, l.New, l.Gone, l.AppFiles)
	}
	now := picture(t, vault)
	undo(t, a, false)
	same(t, "the vault after taking only the tools away", now, picture(t, vault))
}

func TestUndoPutsTheVaultBackAndLosesNothing(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	install(t, a, vault, everything()...)
	used(t, vault)
	now := picture(t, vault)
	r := undo(t, a, true)
	after := picture(t, vault)
	same(t, "the vault", withoutGit(before), withoutGit(after))
	if read(t, vault, ".git/objects/cc/new") != "a later save point" {
		t.Error("the save points of git were touched")
	}
	m, err := readManifest(r.Before)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range now {
		if strings.HasSuffix(name, "/") {
			continue
		}
		_, text, _ = strings.Cut(text, " ")
		b, err := fromBackup(r.Before, name)
		if err != nil || string(b) != text || m.Files[name].Sum != sumOf([]byte(text)) {
			t.Errorf("%q is not in the copy from before the undo: %v", name, err)
		}
	}
}

func TestUndoStopsWhenTheVaultChangedSinceTheList(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "lab")
	l, err := a.LookAtUndo(context.Background(), "", quiet)
	if err != nil {
		t.Fatal(err)
	}
	put(t, vault, "wiki/just now.md", "new")
	if _, err := a.Undo(context.Background(), true, l.Backup, l.Code, quiet); !errors.Is(err, errOldList) {
		t.Errorf("error: %v", err)
	}
	if !there(vault, "wiki/just now.md") || !there(a.tools, "Programs") {
		t.Error("something was undone all the same")
	}
}

func TestANoteSavedDuringTheUndoIsKeptAside(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	install(t, a, vault, "lab")
	used(t, vault)
	l, _ := a.LookAtUndo(context.Background(), "", quiet)
	once := false
	r, err := a.Undo(context.Background(), true, l.Backup, l.Code, func(p Progress) {
		if p.Text == "Putting the vault back" && !once {
			once = true
			put(t, vault, "index.md", "saved at the last moment")
			put(t, vault, "wiki/new note.md", "this too")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the vault", withoutGit(before), withoutGit(picture(t, vault)))
	if r.Late == "" || read(t, r.Late, "index.md") != "saved at the last moment" || read(t, r.Late, "wiki/new note.md") != "this too" {
		t.Errorf("the late notes are not in %q", r.Late)
	}
}

func TestUndoWithAFileInUseCanGoOnLater(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	install(t, a, vault, "lab")
	used(t, vault)
	l, _ := a.LookAtUndo(context.Background(), "", quiet)
	var free func()
	_, err := a.Undo(context.Background(), true, l.Backup, l.Code, func(p Progress) {
		if p.Text == "Putting the vault back" && free == nil {
			free = lock(t, filepath.Join(vault, "index.md"))
		}
	})
	var busy *Busy
	if !errors.As(err, &busy) || !strings.Contains(err.Error(), "index.md") {
		t.Fatalf("error: %v", err)
	}
	if read(t, vault, "Due.md") != "- 2026-02-03: essay\r\n" {
		t.Error("the other files were not put back")
	}
	free()
	a = program(t, a.places.Home)
	if a.state.Phase != "undoing" {
		t.Errorf("phase %q", a.state.Phase)
	}
	if _, err := a.GoOn(context.Background(), quiet); err != nil {
		t.Fatal(err)
	}
	same(t, "the vault", withoutGit(before), withoutGit(picture(t, vault)))
}

func TestUndoRefusesADamagedBackup(t *testing.T) {
	a, vault := ready(t)
	r := install(t, a, vault, "lab")
	used(t, vault)
	l, _ := a.LookAtUndo(context.Background(), "", quiet)
	b, _ := os.ReadFile(r.Backup)
	b[strings.Index(string(b), "ref: refs/heads")] ^= 1
	os.WriteFile(r.Backup, b, 0o644)
	now := picture(t, vault)
	if _, err := a.Undo(context.Background(), true, l.Backup, l.Code, quiet); err == nil {
		t.Error("it used a damaged backup")
	}
	same(t, "the vault", now, picture(t, vault))
	// Without the vault the undo still works.
	a = program(t, a.places.Home)
	undo(t, a, false)
}

func TestUndoDoesNotWriteThroughLinks(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "lab")
	outside := t.TempDir()
	put(t, outside, "Goals 100% & more #1.md", "belongs to someone else")
	if err := os.RemoveAll(filepath.Join(vault, "wiki", "me")); err != nil {
		t.Fatal(err)
	}
	link(t, outside, filepath.Join(vault, "wiki", "me"))
	l, _ := a.LookAtUndo(context.Background(), "", quiet)
	_, err := a.Undo(context.Background(), true, l.Backup, l.Code, quiet)
	if err == nil || !strings.Contains(err.Error(), "wiki/me") {
		t.Errorf("error: %v", err)
	}
	if read(t, outside, "Goals 100% & more #1.md") != "belongs to someone else" {
		t.Error("it wrote through the link")
	}
}
