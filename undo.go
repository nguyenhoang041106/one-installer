package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Undoing is the part of the record for an undo that is under way.
type Undoing struct {
	Restore bool   // the vault goes back too
	Backup  string // to this copy
	Before  string // the copy of the vault from just before the undo
	Late    string // the folder for what was saved during the undo
	Kept    []string
}

// UndoLook is what an undo would do.
type UndoLook struct {
	Backup, Made       string
	Backups            []Backup
	Kept               []string // his own files and folders among the tools
	Changed, New, Gone []string // in the vault, since the backup
	AppFiles           int      // the same in the folders of Obsidian and its plugins
	Code               string   // stands for this state of the vault
}

// Undone is what an undo did.
type Undone struct {
	Restored     bool
	Before, Late string
	Kept         []string
}

var errOldList = errors.New("your vault changed since this list was made. Here is the new one")

// Diff is how a folder differs from a backup.
type Diff struct {
	Changed, New, Gone []string
	Links              []string
	now                Tree
}

func (d *Diff) all() []string {
	out := slices.Concat(d.Changed, d.New, d.Gone)
	sort.Strings(out)
	return out
}

// compare reads every file of the vault and compares it with the list of a backup.
func compare(ctx context.Context, vault string, m *Manifest, tell func(Progress), text string) (*Diff, error) {
	t, err := look(vault)
	if err != nil {
		return nil, err
	}
	d := &Diff{now: t}
	busy := &Busy{What: "These files could not be read"}
	for i, name := range sorted(t.Files) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tell(Progress{text, i, len(t.Files)})
		e, err := sum(filepath.Join(vault, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			delete(t.Files, name)
			continue
		}
		if err != nil {
			busy.Files, busy.Why = append(busy.Files, name), err
			continue
		}
		t.Files[name] = e
		if old, ok := m.Files[name]; !ok {
			d.New = append(d.New, name)
		} else if old.Sum != e.Sum {
			d.Changed = append(d.Changed, name)
		}
	}
	if len(busy.Files) > 0 {
		return nil, busy
	}
	for _, name := range sorted(m.Files) {
		if _, ok := t.Files[name]; !ok {
			d.Gone = append(d.Gone, name)
		}
	}
	return d, nil
}

// withoutGit leaves out the save points of git, which only ever grow. They are
// put back only when the whole folder is gone.
func (d *Diff) withoutGit(vault string) {
	if !exists(filepath.Join(vault, ".git")) {
		return
	}
	git := func(name string) bool { return name == ".git" || strings.HasPrefix(name, ".git/") }
	d.Changed = slices.DeleteFunc(d.Changed, git)
	d.New = slices.DeleteFunc(d.New, git)
	d.Gone = slices.DeleteFunc(d.Gone, git)
}

var errNothing = errors.New("nothing is installed, so there is nothing to undo")

// LookAtUndo says what an undo would do, and changes nothing. Without a backup
// named, it takes the one from before the first install.
func (a *App) LookAtUndo(ctx context.Context, file string, tell func(Progress)) (*UndoLook, error) {
	if a.state.Phase == "" || a.state.Phase == "undone" {
		return nil, errNothing
	}
	l := &UndoLook{Backups: a.state.Backups}
	_, kept, err := a.ours()
	if err != nil {
		return nil, err
	}
	l.Kept = kept
	if len(a.state.Backups) == 0 { // stopped before the backup was complete
		return l, nil
	}
	b := a.state.Backups[0]
	for _, x := range a.state.Backups {
		if x.File == file {
			b = x
		}
	}
	l.Backup, l.Made = b.File, b.Made
	m, err := readManifest(b.File)
	if err != nil {
		l.Backup = "" // the tools can still be taken away
		return l, nil
	}
	d, err := compare(ctx, a.state.Vault, m, tell, "Comparing your vault with the backup")
	if err != nil {
		return nil, err
	}
	d.withoutGit(a.state.Vault)
	l.Code = d.code(b.File)
	split := func(names []string) (out []string) {
		for _, n := range names {
			if strings.HasPrefix(n, ".") {
				l.AppFiles++
			} else {
				out = append(out, n)
			}
		}
		return out
	}
	l.Changed, l.New, l.Gone = split(d.Changed), split(d.New), split(d.Gone)
	return l, nil
}

// code stands for everything that an undo would change. The files of Obsidian
// change all the time, so they are left out.
func (d *Diff) code(file string) string {
	var b bytes.Buffer
	fmt.Fprintln(&b, file)
	for _, names := range [][]string{d.Changed, d.New, d.Gone} {
		for _, n := range names {
			if !strings.HasPrefix(n, ".") {
				fmt.Fprintln(&b, n, d.now.Files[n].Sum)
			}
		}
		fmt.Fprintln(&b)
	}
	return sumOf(b.Bytes())
}

// Undo takes the tools away. With restore it also puts the vault back as it is
// in the backup, after a second copy of the vault as it is now.
func (a *App) Undo(ctx context.Context, restore bool, file, code string, tell func(Progress)) (*Undone, error) {
	if a.state.Phase == "" || a.state.Phase == "undone" {
		return nil, errNothing
	}
	u := &Undoing{Restore: restore, Backup: file}
	if restore {
		if err := checkVault(a.state.Vault); err != nil {
			return nil, err
		}
		m, err := readManifest(file)
		if err == nil {
			err = verify(ctx, file, m, tell)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, fmt.Errorf("the backup is damaged, so your vault was not touched. You can still take only the tools away. (%w)", err)
		}
		d, err := compare(ctx, a.state.Vault, m, tell, "Comparing your vault with the backup")
		if err != nil {
			return nil, err
		}
		d.withoutGit(a.state.Vault)
		if d.code(file) != code {
			return nil, errOldList
		}
	}
	a.state.Phase, a.state.Undo = "undoing", u
	if err := a.save(); err != nil {
		return nil, err
	}
	return a.undo(ctx, tell)
}

func (a *App) undo(ctx context.Context, tell func(Progress)) (*Undone, error) {
	u := a.state.Undo
	if u.Restore {
		if u.Before == "" {
			file := free(filepath.Join(a.backups, filepath.Base(a.state.Vault)+" "+time.Now().Format("2006-01-02 15.04")+" before undo"), ".zip")
			a.clear(a.state.Vault)
			if _, err := backup(ctx, a.state.Vault, file, tell); err != nil {
				return nil, err
			}
			u.Before = file
			u.Late = free(filepath.Join(a.backups, "Saved during the undo "+time.Now().Format("2006-01-02 15.04")), "")
			if err := a.save(); err != nil {
				return nil, err
			}
		}
		if err := a.putBack(ctx, tell); err != nil {
			return nil, err
		}
	}
	tell(Progress{Text: "Taking the tools away"})
	files, kept, err := a.ours()
	if err != nil {
		return nil, err
	}
	busy := &Busy{What: "These files are in use. Close the tool that uses them"}
	folders := map[string]bool{}
	for i, p := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tell(Progress{"Taking the tools away", i, len(files)})
		if err := remove(p); err != nil {
			busy.Files, busy.Why = append(busy.Files, p), err
			continue
		}
		folders[filepath.Dir(p)] = true
	}
	if len(busy.Files) > 0 {
		return nil, busy
	}
	for _, root := range []string{filepath.Join(a.tools, "Programs"), filepath.Join(a.tools, "Skills to upload"), a.desk()} {
		for _, f := range sorted(folders) {
			if inside(f, root) {
				prune(root)
				break
			}
		}
	}
	done := &Undone{Restored: u.Restore, Before: u.Before, Kept: kept}
	if exists(u.Late) {
		done.Late = u.Late
	}
	a.state.Phase, a.state.Undo = "undone", nil
	a.state.Files, a.state.Installed, a.state.Want, a.state.Run = nil, nil, nil, nil
	a.state.Backups = nil
	return done, a.save()
}

// prune removes folders that are empty, from the inside out.
func prune(folder string) {
	list, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, d := range list {
		if d.IsDir() {
			prune(filepath.Join(folder, d.Name()))
		}
	}
	os.Remove(folder) // fails when something is in it
}

// ours splits what lies among the tools into files that the undo takes away and
// things that are his.
func (a *App) ours() (files, kept []string, err error) {
	desk := true // the desk goes as a whole or not at all
	t, err := look(a.desk())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	for name := range t.Files {
		f, ok := a.state.Files["desk/"+name]
		e, err := sum(filepath.Join(a.desk(), filepath.FromSlash(name)))
		if err != nil {
			return nil, nil, err
		}
		desk = desk && ok && (e.Sum == f.Sum || f.Old != "" && e.Sum == f.Old)
	}
	touched := false
	for key := range a.state.Files {
		touched = touched || strings.HasPrefix(key, "desk/")
	}
	if touched && !desk {
		kept = append(kept, a.desk())
	}
	seen := map[string]bool{}
	take := func(p string) {
		if !seen[p] && exists(p) {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, key := range sorted(a.state.Files) {
		f, p := a.state.Files[key], a.path(key)
		if strings.HasPrefix(key, "desk/") {
			if desk {
				take(p)
			}
			continue
		}
		if f.Kind == kindLink || f.Kind == kindMemory || f.Kind == kindMade && f.Sum == "" {
			take(p)
			take(p + unfinished)
			continue
		}
		e, err := sum(p)
		if errors.Is(err, fs.ErrNotExist) {
			take(p + unfinished)
			continue
		}
		if err != nil {
			return nil, nil, &Busy{"This file could not be read", []string{p}, err}
		}
		if f.Kind != "his" && (e.Sum == f.Sum || f.Old != "" && e.Sum == f.Old) {
			take(p)
		}
	}
	// What the tools have made since.
	t, err = look(a.tools)
	if err != nil {
		return nil, nil, err
	}
	places := map[string]bool{}
	for name := range t.Files {
		p := filepath.Join(a.tools, filepath.FromSlash(name))
		if strings.HasPrefix(name, "Installer/") || seen[p] {
			continue
		}
		if madeAgain(name) {
			take(p)
			continue
		}
		parts := strings.Split(name, "/")
		if len(parts) > 3 { // a folder in a program: Programs/Book of your year/My books
			p = filepath.Join(a.tools, parts[0], parts[1], parts[2])
		}
		places[p] = true
	}
	kept = append(kept, sorted(places)...)
	// Two tools keep what their own undo needs beside the vault.
	for _, end := range []string{" - safe edits", " - parts undo"} {
		if a.state.Vault != "" && exists(a.state.Vault+end) {
			kept = append(kept, a.state.Vault+end)
		}
	}
	return files, kept, nil
}

const aside = ".sb-old" // the ending of a file that is about to be replaced

// putBack makes the vault what it was in the backup. It can be stopped at any
// point and called again.
func (a *App) putBack(ctx context.Context, tell func(Progress)) error {
	u, vault := a.state.Undo, a.state.Vault
	target, err := readManifest(u.Backup)
	if err != nil {
		return err
	}
	before, err := readManifest(u.Before)
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(u.Backup)
	if err != nil {
		return err
	}
	defer z.Close()
	inZip := map[string]*zip.File{}
	top := topName(target.Vault) + "/"
	for _, f := range z.File {
		if name, ok := strings.CutPrefix(f.Name, top); ok {
			inZip[name] = f
		}
	}
	at := func(name string) string { return filepath.Join(vault, filepath.FromSlash(name)) }

	// What a stop has left.
	t, err := look(vault)
	if err != nil {
		return err
	}
	for name := range t.Files {
		if strings.HasSuffix(name, unfinished) {
			if _, ok := target.Files[strings.TrimSuffix(name, unfinished)]; ok {
				if err := remove(at(name)); err != nil {
					return err
				}
			}
		}
		if old, ok := strings.CutSuffix(name, aside); ok {
			if err := u.letGo(at(name), old, before); err != nil {
				return err
			}
		}
	}

	d, err := compare(ctx, vault, target, tell, "Comparing your vault with the backup")
	if err != nil {
		return err
	}
	d.withoutGit(vault)
	busy := &Busy{What: "These files are in use. Close Obsidian and every program that has them open"}
	n, all := 0, len(d.New)+len(d.Gone)+len(d.Changed)
	step := func() error {
		tell(Progress{"Putting the vault back", n, all})
		n++
		return ctx.Err()
	}
	fail := func(name string, err error) { busy.Files, busy.Why = append(busy.Files, name), err }
	for _, name := range d.New {
		if err := step(); err != nil {
			return err
		}
		if err := u.takeOut(at(name), name, before); err != nil {
			fail(name, err)
		}
	}
	// Folders that were made since, from the inside out.
	dirs := slices.Clone(d.now.Dirs)
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	same := map[string]bool{}
	for _, dir := range target.Dirs {
		same[dir] = true
	}
	for _, dir := range dirs {
		if !same[dir] && !strings.HasPrefix(dir, ".git/") {
			os.Remove(at(dir)) // only an empty one goes
		}
	}
	for _, name := range slices.Concat(d.Gone, d.Changed) {
		if err := step(); err != nil {
			return err
		}
		if l := linked(vault, name); l != "" {
			rel, _ := filepath.Rel(vault, l)
			fail(filepath.ToSlash(rel)+" (a link to another place)", nil)
			continue
		}
		f := inZip[name]
		if f == nil {
			return fmt.Errorf("%s is not in the backup", name)
		}
		if err := u.place(at(name), name, f, target.Files[name], before); err != nil {
			fail(name, err)
		}
	}
	for _, dir := range target.Dirs {
		if linked(vault, dir) == "" {
			os.MkdirAll(at(dir), 0o755)
		}
	}
	if len(busy.Files) > 0 {
		return busy
	}
	return nil
}

// takeOut removes a file from the vault. If it is not the file that the copy
// from before the undo holds, it is kept aside.
func (u *Undoing) takeOut(p, name string, before *Manifest) error {
	err := move(p, p+aside)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return u.letGo(p+aside, name, before)
}

// letGo deletes a file that was put aside, once its contents are safe.
func (u *Undoing) letGo(p, name string, before *Manifest) error {
	e, err := sum(p)
	if err != nil {
		return err
	}
	if old, ok := before.Files[name]; !ok || old.Sum != e.Sum {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(u.Late, filepath.FromSlash(name))
		if now, err := os.ReadFile(to); err != nil || sumOf(now) != sumOf(b) {
			ext := filepath.Ext(to)
			if err := write(free(strings.TrimSuffix(to, ext), ext), b); err != nil {
				return err
			}
		}
	}
	return remove(p)
}

// place writes a file from the backup beside the one that is there, and then
// changes the two.
func (u *Undoing) place(p, name string, f *zip.File, e Entry, before *Manifest) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := touch("write", p); err != nil {
		return err
	}
	part := p + unfinished
	if err := unpack(f, part, e); err != nil {
		os.Remove(part)
		return err
	}
	err := move(p, p+aside)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		os.Remove(part)
		return err
	}
	if err := move(part, p); err != nil {
		if exists(p + aside) {
			os.Rename(p+aside, p)
		}
		os.Remove(part)
		return err
	}
	if exists(p + aside) {
		return u.letGo(p+aside, name, before)
	}
	return nil
}

func unpack(f *zip.File, to string, e Entry) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	if got, err := sum(to); err != nil || got.Sum != e.Sum {
		return fmt.Errorf("the copy from the backup is not right (%v)", err)
	}
	when := time.Unix(0, e.Time)
	return os.Chtimes(to, when, when)
}
