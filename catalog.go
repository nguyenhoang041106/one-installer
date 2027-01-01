package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

//go:embed payload/*.zip
var payload embed.FS

//go:embed assets/start.pyw
var starter []byte

// Upgrade is one line of the tick list.
type Upgrade struct {
	ID, Name, Version string
	Does              string // one plain line
	Needs             string // one plain line
	Waits             bool   // waits for something from him, so it is not ticked at first
	zip, top          string // the ZIP it comes in, and the folder in there
	open              string // what its shortcut opens; "" for none
	python            bool   // the shortcut needs Python
	skill             string // a skill that he uploads in the Claude app
	with              []string
	step              string // what only he can do after the install; "" for nothing
	guide             string // its guide
	first             string // how to begin with it
}

func (u *Upgrade) folder() string { return "Programs/" + u.Name }

// catalog is in the order of the tick list: what helps every day comes first.
var catalog = []*Upgrade{
	{ID: "centre", guide: "README.md", first: "Open it whenever you want a fresh page. It reads the vault and never writes into it.",
		Name: "Command centre", Version: "1.0.2", zip: "command-centre-1.0.2.zip", top: "command-centre-1.0.2",
		Does:  "One page each day: deadlines, lessons, projects, goals and links from your vault.",
		Needs: "Python from Thonny. Also shows money and outdated facts if you tick those two.",
		open:  "command_centre.py", python: true},
	{ID: "freshness", guide: "README.md", first: "Open it and the report comes up in your browser. Run it before the command centre if you want the newest facts there.",
		Name: "Fact freshness", Version: "1.0.2", zip: "fact-freshness-1.0.2.zip", top: "fact-freshness",
		Does:  "A report of facts in your notes that are old, have no date or contradict each other.",
		Needs: "Python from Thonny.",
		open:  "fact_freshness.py", python: true},
	{ID: "money", guide: "README.md", first: "Type an amount and press Enter. Press Save and keep the file outside the vault.",
		Name: "Money cockpit", Version: "1.0.1", zip: "money-cockpit-1.0.1.zip", top: "money-cockpit-1.0.1",
		Does:  "Income, spending and savings goals on one page that stays on your laptop.",
		Needs: "Edge or Chrome, and your own numbers.",
		open:  "Money cockpit.html",
		step:  "Money cockpit: type in your numbers. When you export the summary, leave it in Downloads. The command centre finds it there."},
	{ID: "guard", guide: "docs/GUIDE.md", first: "Try it once with its folder examples. For your own notes, press Plan and choose the plan that Claude wrote.",
		Name: "Safe-edit guard", Version: "1.0.1", zip: "safe-edit-guard-1.0.1.zip", top: "safe-edit-guard",
		Does:  "Shows every change that Claude plans for your notes before it happens, and takes it back in one step.",
		Needs: "Python from Thonny.",
		open:  "safe_edit_guard.py", python: true},
	{ID: "panel", guide: "README.md", first: "In a new Claude chat, write: Advisor panel: should I ... ? Attach your goals and decisions, or connect the vault folder.",
		Name: "Advisor panel", Version: "1.0.0", zip: "advisor-panel-1.0.0.zip", top: "advisor-panel-1.0.0",
		Does:  "Six critics argue about one big decision, using your own goals and past decisions.",
		Needs: "One upload in the Claude app.",
		skill: "advisor-panel.zip"},
	{ID: "desk", guide: "GUIDE.md", first: "In any new Claude chat say: Put this on the desk, and then what you want. Later, in another chat, say: Next task.",
		Name: "Shared desk", Version: "1.0.0", zip: "shared-desk-1.0.0.zip", top: "shared-desk-1.0.0",
		Does:  "A small task board for your Claude chats. A new chat carries on where the last one stopped.",
		Needs: "One upload in the Claude app. Its folder goes into Documents, beside the vault.",
		skill: "shared-desk-skill.zip",
		step:  "Shared desk: open a new Claude chat and say \"Put this on the desk: write a five-line poem about rain.\" Allow the folder when Claude asks. Then say \"Next task\" in a second new chat."},
	{ID: "parts", guide: "docs/GUIDE.md", first: "Write one part on a line, such as: 25 10k resistor @Box 1. Nothing is written before you press Save.",
		Name: "Parts brain", Version: "1.0.1", zip: "parts-brain-1.0.1.zip", top: "parts-brain",
		Does:  "Knows which electronic parts you have, where they are and what a project still needs.",
		Needs: "Python from Thonny, and the names of your storage places.",
		open:  "parts_brain.py", python: true,
		step: "Parts brain: type in the names of your storage places when you first use it. It makes notes in wiki/parts only when you press Save."},
	{ID: "understudy", guide: "Guide.html", first: "Press See the example to look around. About ten answers are enough to begin.",
		Name: "Digital understudy", Version: "1.0.0", zip: "digital-understudy-1.0.0.zip", top: "Digital Understudy 1.0.0",
		Does:  "Interviews you about how you decide, then tests whether it can predict your choices.",
		Needs: "Edge or Chrome, and about an hour for the interview when you feel like it.",
		open:  "Digital Understudy.html",
		step:  "Digital understudy: do the interview when you have a free hour. Its skill comes only after a good blind test, as its guide says."},
	{ID: "lab", guide: "README.md", first: "Press Make it in a new folder for a made-up vault to try things on.",
		Name: "Vault test lab", Version: "1.0.1", zip: "vault-test-lab-1.0.1.zip", top: "vault-test-lab",
		Does:  "Made-up vaults to try new things on, and a checker that shows what a program changed.",
		Needs: "Python from Thonny.",
		open:  "vault_test_lab.py", python: true},
	{ID: "simulator", guide: "Guide.html", first: "Fill in the ten numbers at the top. Until then it shows a made-up student.",
		Name: "Future simulator", Version: "1.0.1", Waits: true, zip: "Future Simulator 1.0.1.zip", top: "Future Simulator 1.0.1",
		Does:  "Plays your plans forward and shows how likely each goal is.",
		Needs: "Edge or Chrome. Waits for ten numbers about your time and money.",
		open:  "Future Simulator.html",
		step:  "Future simulator: fill in your ten numbers on its first page."},
	{ID: "importer", guide: "Guide.html", first: "Put an export into its folder Put exports here. Look through the preview before you import.",
		Name: "Life archive importer", Version: "1.0.0", Waits: true, zip: "Life Archive Importer 1.0.0.zip", top: "Life Archive Importer",
		Does:  "Turns exports from Claude, ChatGPT and Facebook into dated, linked notes.",
		Needs: "Waits for a real export file from one of them.",
		open:  "LifeArchiveImporter.exe",
		step:  "Life archive importer: ask Claude, ChatGPT or Facebook for your export and put the file in its folder \"Put exports here\"."},
	{ID: "book", guide: "docs/GUIDE.md", first: "Press Open the example first. It makes a book of a made-up year.",
		Name: "Book of your year", Version: "1.0.0", Waits: true, zip: "book-of-your-year-1.0.0.zip", top: "book-of-your-year",
		Does:  "Makes a printable book of one year from your imported chats, photos and projects.",
		Needs: "Python from Thonny, Edge or Chrome, and an import first. Brings the importer with it.",
		open:  "book_of_your_year.py", python: true, with: []string{"importer"},
		step: "Book of your year: use it after your first import into the vault."},
}

// inOrder is the order of the install: what others read comes before them, and
// the test lab before everything.
func inOrder() []*Upgrade {
	var out []*Upgrade
	for _, id := range []string{"lab", "desk", "panel", "guard", "parts", "freshness", "money", "centre", "understudy", "simulator", "importer", "book"} {
		out = append(out, find(id))
	}
	return out
}

func find(id string) *Upgrade {
	for _, u := range catalog {
		if u.ID == id {
			return u
		}
	}
	return nil
}

// Kinds of files that the installer places.
const (
	kindCopy     = ""         // comes from a ZIP
	kindSettings = "settings" // he may change it; then it is his
	kindMemory   = "memory"   // the program writes it again by itself
	kindMade     = "made"     // the installer writes it new each time
	kindLink     = "link"     // a shortcut
)

// item is one file that belongs to an upgrade.
type item struct {
	key, kind string
	read      func() ([]byte, error)
	merge     func(now []byte) []byte // changes only what is still empty in a file that is his
}

func fixed(b []byte) func() ([]byte, error) { return func() ([]byte, error) { return b, nil } }

// files lists what the ticked upgrades put on the disk.
func (a *App) files(vault string, on map[string]bool) ([]item, error) {
	out := []item{{key: "tools/Programs/start.pyw", read: fixed(starter)}}
	for _, u := range inOrder() {
		if !on[u.ID] {
			continue
		}
		b, err := payload.ReadFile("payload/" + u.zip)
		if err != nil {
			return nil, err
		}
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, err
		}
		for _, f := range z.File {
			name, ok := strings.CutPrefix(f.Name, u.top+"/")
			if !ok || name == "" || strings.HasSuffix(name, "/") {
				continue
			}
			if !filepath.IsLocal(filepath.FromSlash(name)) {
				return nil, fmt.Errorf("%s holds a strange name: %s", u.zip, f.Name)
			}
			it := item{key: "tools/" + u.folder() + "/" + name, read: func() ([]byte, error) { return readFile(f) }}
			if u.ID == "desk" {
				if rest, ok := strings.CutPrefix(name, "Claude desk/"); ok {
					it.key, it.kind = "desk/"+rest, kindSettings
				}
			}
			if u.ID == "freshness" && name == "settings.json" {
				it.kind = kindSettings
			}
			if u.ID == "centre" && name == "settings.txt" {
				old := it.read
				it.kind = kindSettings
				it.merge = func(now []byte) []byte { return a.centreSettings(now, vault, on) }
				it.read = func() ([]byte, error) {
					b, err := old()
					return a.centreSettings(b, vault, on), err
				}
			}
			out = append(out, it)
			if name == u.skill {
				out = append(out, item{key: "tools/Skills to upload/" + name, read: it.read})
			}
		}
		remember, _ := json.Marshal(map[string]string{"vault": vault})
		switch u.ID {
		case "guard", "parts", "book":
			out = append(out, item{key: "tools/" + u.folder() + "/settings.json", kind: kindMemory, read: fixed(remember)})
		case "freshness":
			out = append(out, item{key: "tools/" + u.folder() + "/last-vault.txt", kind: kindMemory, read: fixed([]byte(vault))})
		}
	}
	return out, nil
}

func readFile(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var b bytes.Buffer
	_, err = b.ReadFrom(r)
	return b.Bytes(), err
}

// centreSettings fills the lines that are still empty.
func (a *App) centreSettings(now []byte, vault string, on map[string]bool) []byte {
	set := map[string]string{"vault": vault}
	if on["freshness"] {
		set["freshness"] = filepath.Join(a.tools, "Programs", "Fact freshness", "results")
	}
	if on["money"] {
		set["money"] = filepath.Join(a.places.Home, "Downloads")
	}
	lines := strings.Split(string(now), "\n")
	for i, line := range lines {
		key, value, ok := strings.Cut(line, "=")
		if want := set[strings.ToLower(strings.TrimSpace(key))]; ok && want != "" && strings.TrimSpace(value) == "" && !strings.HasPrefix(strings.TrimSpace(key), "#") {
			end := ""
			if strings.HasSuffix(line, "\r") {
				end = "\r"
			}
			lines[i] = strings.TrimSpace(key) + " = " + want + end
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// madeAgain says whether a file below Programs is one that a tool makes again
// whenever it runs, so that the undo may take it away.
func madeAgain(rel string) bool {
	if strings.Contains(rel, "/__pycache__/") && strings.HasSuffix(rel, ".pyc") || strings.HasSuffix(rel, unfinished) {
		return true
	}
	switch rel {
	case "Programs/Fact freshness/results/Freshness report.html", "Programs/Fact freshness/results/Freshness report.md",
		"Programs/Fact freshness/results/freshness.json", "Programs/Command centre/output/Command centre.html", "Programs/Parts brain/labels.html":
		return true
	}
	return false
}
