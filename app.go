package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Places are the folders of the person who uses this computer.
type Places struct{ Home, Documents, Desktop string }

// Placed is one file that the installer put somewhere.
type Placed struct {
	Sum  string // "" when the file is his: it was there before, or he changed it
	Old  string `json:",omitempty"` // the sum it had before the stage that is running
	Kind string `json:",omitempty"`
	Up   string `json:",omitempty"`
}

// Backup is one full copy of the vault.
type Backup struct{ File, Made string }

// State is the record of the installer. It is written before each stage, so
// that a run that was stopped can go on or be undone.
type State struct {
	Version   string
	Phase     string // backup, placing, done, undoing, undone; "" before the first install
	Vault     string
	Want      []string          // the ticks of the run that is under way
	Installed map[string]string // upgrade and version
	Files     map[string]Placed
	Backups   []Backup // since the last undo, oldest first
	Run       *Backup  `json:",omitempty"` // the backup of the run that is under way
	Undo      *Undoing `json:",omitempty"`
}

// App is the whole program without its page.
type App struct {
	places         Places
	tools, backups string
	state          *State
	python         Python
	self           string // the program file, copied beside the tools; "" in tests
}

// Result is what an install did.
type Result struct {
	Already      bool // nothing was missing
	Backup       string
	Placed       []string // names of upgrades that are new
	VaultChanges []string // files of the vault that someone changed meanwhile
	Notes        []string
}

func NewApp(p Places) (*App, error) {
	a := &App{places: p, backups: filepath.Join(p.Documents, "Second Brain backups"), state: &State{}}
	if err := a.settle(""); err != nil {
		return nil, err
	}
	return a, nil
}

// settle finds the folder for the tools: the one of an earlier run, or a new one
// that is neither in the vault nor used for something else.
func (a *App) settle(vault string) error {
	a.tools = ""
	for _, base := range []string{a.places.Documents, a.places.Home} {
		for n := 1; n < 10; n++ {
			p := filepath.Join(base, "Second Brain tools")
			if n > 1 {
				p = fmt.Sprintf("%s %d", p, n)
			}
			b, err := os.ReadFile(filepath.Join(p, "Installer", "state.json"))
			if err == nil {
				var s State
				if err := json.Unmarshal(b, &s); err != nil {
					return fmt.Errorf("the record of the installer cannot be read (%s): %w", filepath.Join(p, "Installer", "state.json"), err)
				}
				a.tools, a.state = p, &s
				a.before()
				return nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			list, err := os.ReadDir(p)
			if a.tools == "" && (vault == "" || !inside(p, vault)) && (errors.Is(err, fs.ErrNotExist) || err == nil && (len(list) == 0 || onlyStarted(p, list))) {
				a.tools = p
			}
		}
	}
	if a.tools == "" {
		return errors.New("there is no good place for the tools: your vault is your whole user folder")
	}
	if vault != "" {
		a.backups = filepath.Join(a.places.Documents, "Second Brain backups")
		if inside(a.backups, vault) {
			a.backups = filepath.Join(a.places.Home, "Second Brain backups")
		}
	}
	return nil
}

// before takes the record back to where it was before a run that did not get
// past its backup, because nothing was placed yet.
func (a *App) before() {
	if a.state.Phase != "backup" {
		return
	}
	a.state.Phase = ""
	if len(a.state.Installed) > 0 {
		a.state.Phase = "done"
	}
}

// clear removes what a stop during a backup has left.
func (a *App) clear(vault string) {
	list, _ := os.ReadDir(a.backups)
	for _, f := range list {
		if strings.HasPrefix(f.Name(), filepath.Base(vault)+" 20") && strings.HasSuffix(f.Name(), ".zip.part") {
			os.Remove(filepath.Join(a.backups, f.Name()))
		}
	}
}

// onlyStarted says whether a folder holds nothing but the start of a record that
// was stopped in its very first moment.
func onlyStarted(p string, list []fs.DirEntry) bool {
	if len(list) != 1 || list[0].Name() != "Installer" {
		return false
	}
	in, err := os.ReadDir(filepath.Join(p, "Installer"))
	return err == nil && (len(in) == 0 || len(in) == 1 && in[0].Name() == "state.json"+unfinished)
}

func (a *App) save() error {
	a.state.Version = version
	b, err := json.MarshalIndent(a.state, "", " ")
	if err != nil {
		return err
	}
	return write(filepath.Join(a.tools, "Installer", "state.json"), b)
}

// path is where a file of the record lies.
func (a *App) path(key string) string {
	where, rel, _ := strings.Cut(key, "/")
	root := map[string]string{"tools": a.tools, "desk": a.desk(), "desktop": a.places.Desktop}[where]
	return filepath.Join(root, filepath.FromSlash(rel))
}

// desk is the folder that the skill of the shared desk looks for.
func (a *App) desk() string { return filepath.Join(a.places.Home, "Documents", "Claude desk") }

// typed reads a path as Windows copies it, with quotes around it.
func typed(p string) string {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

func checkVault(vault string) error {
	if vault == "" {
		return errors.New("choose your vault first. It is the folder that you open in Obsidian")
	}
	if !filepath.IsAbs(vault) {
		return fmt.Errorf("%q is not a whole path. Copy it from the address bar of the File Explorer", vault)
	}
	info, err := os.Stat(vault)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no folder %s", vault)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is a file, not a folder", vault)
	}
	if info, err := os.Stat(filepath.Join(vault, ".obsidian")); err != nil || !info.IsDir() {
		return fmt.Errorf("%s was never opened in Obsidian as a vault, because it has no folder .obsidian. Choose the top folder of your vault", vault)
	}
	return nil
}

// Install backs the vault up and places the ticked upgrades. Called again after
// a stop, it goes on where it was.
func (a *App) Install(ctx context.Context, vault string, want []string, tell func(Progress)) (*Result, error) {
	vault = typed(vault)
	if err := checkVault(vault); err != nil {
		return nil, err
	}
	if a.state.Phase == "undoing" {
		return nil, errors.New("an undo is not finished yet. Finish it first")
	}
	if a.state.Phase == "" || a.state.Phase == "undone" {
		if err := a.settle(vault); err != nil {
			return nil, err
		}
		if inside(a.tools, vault) {
			return nil, fmt.Errorf("the tools are in %s, which is in this vault. Move that folder out of the vault first", a.tools)
		}
		a.state = &State{}
	}
	if len(a.state.Installed) > 0 && !sameFolder(a.state.Vault, vault) {
		return nil, fmt.Errorf("your tools are set up for another vault, %s. Undo that first", a.state.Vault)
	}
	on := map[string]bool{}
	for id := range a.state.Installed {
		on[id] = true
	}
	for _, id := range want {
		u := find(id)
		if u == nil {
			return nil, fmt.Errorf("there is no upgrade %q", id)
		}
		on[id] = true
		for _, more := range u.with {
			on[more] = true
		}
	}
	if len(on) == 0 {
		return nil, errors.New("tick at least one thing first")
	}
	r := &Result{}
	items, err := a.files(vault, on)
	if err != nil {
		return nil, err
	}
	items, err = a.leaveDesk(items, r)
	if err != nil {
		return nil, err
	}
	links := a.links(on, r)
	tell(Progress{Text: "Looking at what is there"})
	todo, err := a.todo(items)
	if err != nil {
		return nil, err
	}
	for id := range on {
		if a.state.Installed[id] != find(id).Version {
			r.Placed = append(r.Placed, find(id).Name)
		}
	}
	slices.Sort(r.Placed)
	if len(todo) == 0 && len(r.Placed) == 0 && a.state.Phase == "done" && a.linked(links) {
		r.Already = true
		return r, nil
	}

	// The backup. One that this same run has already made is used again.
	m := (*Manifest)(nil)
	if a.state.Phase == "placing" && a.state.Run != nil {
		m, _ = readManifest(a.state.Run.File)
	}
	if m == nil {
		a.state.Phase, a.state.Vault, a.state.Want, a.state.Run = "backup", vault, sorted(on), nil
		if err := a.save(); err != nil {
			return nil, err
		}
		file := free(filepath.Join(a.backups, filepath.Base(vault)+" "+time.Now().Format("2006-01-02 15.04")), ".zip")
		a.clear(vault)
		if m, err = backup(ctx, vault, file, tell); err != nil {
			a.before()
			return nil, errors.Join(err, a.save())
		}
		a.state.Run = &Backup{file, m.Made}
		a.state.Backups = append(a.state.Backups, *a.state.Run)
	}
	r.Backup = a.state.Run.File

	// What will be placed is written down before the first file.
	if a.state.Files == nil {
		a.state.Files = map[string]Placed{}
	}
	if a.state.Installed == nil {
		a.state.Installed = map[string]string{}
	}
	for _, t := range todo {
		old := a.state.Files[t.key]
		if old.Sum == "" {
			old.Sum = old.Old
		}
		a.state.Files[t.key] = Placed{Sum: sumOf(t.data), Old: old.Sum, Kind: t.kind}
	}
	for _, l := range links {
		a.state.Files[l.key] = Placed{Kind: kindLink}
	}
	for key := range a.texts() {
		a.state.Files[key] = Placed{Kind: kindMade}
	}
	a.state.Phase, a.state.Want = "placing", sorted(on)
	if err := a.save(); err != nil {
		return nil, err
	}
	for i, t := range todo {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tell(Progress{"Placing the tools", i, len(todo)})
		if err := write(a.path(t.key), t.data); err != nil {
			return nil, &Busy{"This file could not be placed", []string{a.path(t.key)}, err}
		}
	}
	for _, t := range todo {
		if e, err := sum(a.path(t.key)); err != nil || e.Sum != sumOf(t.data) {
			return nil, &Busy{"This file is not as it was placed", []string{a.path(t.key)}, err}
		}
	}
	for _, l := range links {
		if err := makeLink(a.path(l.key), l); err != nil {
			return nil, &Busy{"This shortcut could not be made", []string{a.path(l.key)}, err}
		}
	}
	if a.self != "" && !sameFolder(a.self, a.own()) {
		b, err := os.ReadFile(a.self)
		if err == nil {
			err = write(a.own(), b)
		}
		if err != nil {
			return nil, &Busy{"The installer could not be copied beside the tools", []string{a.own()}, err}
		}
	}

	tell(Progress{Text: "Checking that your vault is unchanged"})
	d, err := compare(ctx, vault, m, tell, "Checking that your vault is unchanged")
	if err != nil {
		return nil, err
	}
	r.VaultChanges = d.all()
	for id := range on {
		a.state.Installed[id] = find(id).Version
	}
	for key, text := range a.texts() {
		p := Placed{Sum: sumOf([]byte(text)), Kind: kindMade}
		a.state.Files[key] = p
		if err := write(a.path(key), []byte(text)); err != nil {
			return nil, err
		}
	}
	for key, f := range a.state.Files {
		f.Old = ""
		a.state.Files[key] = f
	}
	a.state.Phase, a.state.Want, a.state.Run = "done", nil, nil
	return r, a.save()
}

// own is the copy of this program beside the tools.
func (a *App) own() string {
	return filepath.Join(a.tools, "Installer", "Second Brain installer.exe")
}

type work struct {
	item
	data []byte
}

// todo finds what is not there yet. What he changed is left out, except for
// settings with empty lines.
func (a *App) todo(items []item) ([]work, error) {
	var out []work
	for _, it := range items {
		data, err := it.read()
		if err != nil {
			return nil, err
		}
		known, ours := a.state.Files[it.key]
		now, err := os.ReadFile(a.path(it.key))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, work{it, data})
		case err != nil:
			return nil, &Busy{"This file could not be read", []string{a.path(it.key)}, err}
		case sumOf(now) == sumOf(data):
			if !ours { // it was there before, just the same
				out = append(out, work{it, data})
			}
		case ours && known.Sum != "" && (sumOf(now) == known.Sum || sumOf(now) == known.Old) || it.kind == kindCopy && ours:
			out = append(out, work{it, data})
		case it.merge != nil:
			if b := it.merge(now); string(b) != string(now) {
				it.kind = "his"
				out = append(out, work{it, b})
			}
		}
	}
	return out, nil
}

// leaveDesk takes the desk folder out of the list when there is one already
// that the installer did not make.
func (a *App) leaveDesk(items []item, r *Result) ([]item, error) {
	if !slices.ContainsFunc(items, func(it item) bool { return strings.HasPrefix(it.key, "desk/") }) {
		return items, nil
	}
	for key := range a.state.Files {
		if strings.HasPrefix(key, "desk/") {
			return slices.DeleteFunc(items, func(it item) bool {
				// Of a desk that is in use, only what was never placed is still to come.
				return strings.HasPrefix(it.key, "desk/") && a.state.Phase == "done"
			}), nil
		}
	}
	list, err := os.ReadDir(a.desk())
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(list) == 0 {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	r.Notes = append(r.Notes, "There was already a folder \"Claude desk\" in Documents, so it was left exactly as it is.")
	return slices.DeleteFunc(items, func(it item) bool { return strings.HasPrefix(it.key, "desk/") }), nil
}

// Link is a shortcut of Windows.
type Link struct {
	key, target, arguments, folder, about string
}

func (a *App) links(on map[string]bool, r *Result) []Link {
	var out []Link
	var without []string
	for _, u := range inOrder() {
		if !on[u.ID] || u.open == "" {
			continue
		}
		folder := filepath.Join(a.tools, "Programs", u.Name)
		l := Link{key: "tools/" + u.Name + ".lnk", target: filepath.Join(folder, u.open), folder: folder, about: u.Does}
		if u.python {
			if a.python.Window == "" {
				without = append(without, u.Name)
				continue
			}
			l.arguments = fmt.Sprintf(`-B "%s" "%s"`, filepath.Join(a.tools, "Programs", "start.pyw"), l.target)
			l.target = a.python.Window
		}
		out = append(out, l)
	}
	if len(without) > 0 {
		r.Notes = append(r.Notes, "Thonny was not found on this computer, so these have no shortcut yet: "+strings.Join(without, ", ")+
			". Install Thonny, start this installer again and press the button once more. Nothing else has to be repeated.")
	}
	out = append(out, Link{key: "tools/Add tools or undo.lnk", target: a.own(), folder: filepath.Dir(a.own()), about: "Opens the installer again"})
	if a.places.Desktop != "" {
		key := "desktop/Second Brain tools.lnk"
		for n := 2; n < 10 && a.state.Files[key].Kind != kindLink && exists(a.path(key)); n++ {
			key = fmt.Sprintf("desktop/Second Brain tools %d.lnk", n)
		}
		out = append(out, Link{key: key, target: a.tools, about: "Your Second Brain tools"})
	}
	return out
}

func (a *App) linked(links []Link) bool {
	for _, l := range links {
		if !exists(a.path(l.key)) {
			return false
		}
	}
	return true
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func sameFolder(a, b string) bool { return inside(a, b) && inside(b, a) }

// free gives a name that no file has yet.
func free(p, ext string) string {
	q := p + ext
	for n := 2; exists(q); n++ {
		q = fmt.Sprintf("%s (%d)%s", p, n, ext)
	}
	return q
}

// GoOn finishes what was stopped.
func (a *App) GoOn(ctx context.Context, tell func(Progress)) (any, error) {
	switch a.state.Phase {
	case "placing":
		return a.Install(ctx, a.state.Vault, a.state.Want, tell)
	case "undoing":
		return a.undo(ctx, tell)
	}
	return nil, errors.New("there is nothing to finish")
}
