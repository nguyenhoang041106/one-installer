package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ready is a vault with a made-up home folder around it, and the program.
func ready(t *testing.T) (*App, string) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "Nguyễn Hoàng")
	vault := filepath.Join(home, "Documents", "Second Brain")
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(vault, os.DirFS(madeUp(t))); err != nil {
		t.Fatal(err)
	}
	return program(t, home), vault
}

func program(t *testing.T, home string) *App {
	t.Helper()
	a, err := NewApp(Places{Home: home, Documents: filepath.Join(home, "Documents"), Desktop: filepath.Join(home, "Desktop")})
	if err != nil {
		t.Fatal(err)
	}
	a.python = Python{Window: filepath.Join(home, "Thonny", "pythonw.exe"), Version: "3.10"}
	return a
}

func install(t *testing.T, a *App, vault string, want ...string) *Result {
	t.Helper()
	r, err := a.Install(context.Background(), vault, want, quiet)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func everything() []string {
	var out []string
	for _, u := range catalog {
		out = append(out, u.ID)
	}
	return out
}

func TestInstallLeavesTheVaultAsItWas(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	r := install(t, a, vault, everything()...)
	same(t, "the vault after installing everything", before, picture(t, vault))
	if len(r.VaultChanges) != 0 {
		t.Errorf("it says that the vault changed: %q", r.VaultChanges)
	}
	m, err := readManifest(r.Backup)
	if err != nil || len(m.Files) == 0 {
		t.Errorf("no good backup at %q: %v", r.Backup, err)
	}
	for _, name := range []string{
		"Programs/Command centre/command_centre.py", "Programs/Fact freshness/fact_freshness.py", "Programs/Safe-edit guard/safe_edit_guard.py",
		"Programs/Parts brain/parts_brain.py", "Programs/Vault test lab/vault_test_lab.py", "Programs/Book of your year/book_of_your_year.py",
		"Programs/Money cockpit/Money cockpit.html", "Programs/Digital understudy/Digital Understudy.html", "Programs/Future simulator/Future Simulator.html",
		"Programs/Life archive importer/LifeArchiveImporter.exe", "Programs/start.pyw", "Skills to upload/advisor-panel.zip", "Skills to upload/shared-desk-skill.zip",
		"START HERE.html", "Note for Claude.md", "Command centre.lnk", "Money cockpit.lnk",
	} {
		if !there(a.tools, name) {
			t.Errorf("%q is missing", name)
		}
	}
	if !there(a.places.Documents, "Claude desk/Desk.md") || !there(a.places.Desktop, "Second Brain tools.lnk") {
		t.Error("the desk or the shortcut on the desktop is missing")
	}
	if there(a.tools, "Programs/Digital understudy/digital-understudy-skill.zip") == false || there(a.tools, "Skills to upload/digital-understudy-skill.zip") {
		t.Error("the skill of the understudy is only for later, so it stays with its program")
	}
}

func TestSettingsPointToTheVaultAndToEachOther(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "centre")
	p := "Programs/Command centre/settings.txt"
	if s := read(t, a.tools, p); !strings.Contains(s, "\nvault = "+vault+"\n") || !strings.Contains(s, "\nfreshness =\n") || !strings.Contains(s, "\nmoney =\n") {
		t.Errorf("settings of the command centre: %s", s)
	}
	install(t, a, vault, "freshness", "money", "guard", "parts", "book")
	s := read(t, a.tools, p)
	for _, line := range []string{"vault = " + vault, "freshness = " + filepath.Join(a.tools, "Programs", "Fact freshness", "results"), "money = " + filepath.Join(a.places.Home, "Downloads")} {
		if !strings.Contains(s, "\n"+line+"\n") {
			t.Errorf("%q is not in the settings: %s", line, s)
		}
	}
	for _, name := range []string{"Safe-edit guard", "Parts brain", "Book of your year"} {
		var v struct{ Vault string }
		if err := json.Unmarshal([]byte(read(t, a.tools, "Programs/"+name+"/settings.json")), &v); err != nil || v.Vault != vault {
			t.Errorf("%s: vault %q, %v", name, v.Vault, err)
		}
	}
	if s := read(t, a.tools, "Programs/Fact freshness/last-vault.txt"); s != vault {
		t.Errorf("fact freshness has the vault %q", s)
	}
}

func TestInstallBringsWhatAnUpgradeNeeds(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "book")
	if _, ok := a.state.Installed["importer"]; !ok {
		t.Error("the book came without the importer")
	}
	if len(a.state.Installed) != 2 {
		t.Errorf("installed: %v", a.state.Installed)
	}
}

func TestInstallTwiceChangesNothing(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, everything()...)
	before := picture(t, a.places.Home)
	r := install(t, program(t, a.places.Home), vault, everything()...)
	if !r.Already {
		t.Error("it does not say that everything was there")
	}
	same(t, "the home folder after the second time", before, picture(t, a.places.Home))
}

func TestInstallAgainBringsBackWhatIsMissing(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "centre")
	os.Remove(filepath.Join(a.tools, "Programs", "Command centre", "command_centre.py"))
	r := install(t, a, vault, "centre")
	if r.Already || !there(a.tools, "Programs/Command centre/command_centre.py") {
		t.Error("the missing file did not come back")
	}
}

func TestWhatHeChangedStays(t *testing.T) {
	a, vault := ready(t)
	install(t, a, vault, "centre", "desk", "parts")
	put(t, a.tools, "Programs/Command centre/settings.txt", "vault = D:/other\nfreshness =\nopen_page = no\n")
	put(t, a.places.Documents, "Claude desk/Desk.md", "my tasks\n")
	os.Remove(filepath.Join(a.tools, "Programs", "Parts brain", "parts_brain.py"))
	install(t, a, vault, "centre", "desk", "parts", "freshness")
	s := read(t, a.tools, "Programs/Command centre/settings.txt")
	if !strings.Contains(s, "vault = D:/other\n") || !strings.Contains(s, "open_page = no") || !strings.Contains(s, "freshness = "+a.tools) {
		t.Errorf("settings: %s", s)
	}
	if read(t, a.places.Documents, "Claude desk/Desk.md") != "my tasks\n" {
		t.Error("the desk was written over")
	}
}

func TestADeskThatIsAlreadyThereIsLeftAlone(t *testing.T) {
	a, vault := ready(t)
	put(t, a.places.Documents, "Claude desk/Desk.md", "my tasks\n")
	r := install(t, a, vault, "desk")
	if got := picture(t, filepath.Join(a.places.Documents, "Claude desk")); len(got) != 2 {
		t.Errorf("the desk now holds %v", sorted(got))
	}
	if !slices.ContainsFunc(r.Notes, func(s string) bool { return strings.Contains(s, "Claude desk") }) {
		t.Errorf("it does not say so: %q", r.Notes)
	}
	undo(t, a, false)
	if read(t, a.places.Documents, "Claude desk/Desk.md") != "my tasks\n" {
		t.Error("the undo took a desk that was there before")
	}
}

func TestAFolderOfTheSameNameIsNotUsed(t *testing.T) {
	a, _ := ready(t)
	put(t, a.places.Documents, "Second Brain tools/mine.txt", "mine")
	vault := filepath.Join(a.places.Documents, "Second Brain")
	b := program(t, a.places.Home)
	install(t, b, vault, "lab")
	if b.tools != filepath.Join(b.places.Documents, "Second Brain tools 2") || !there(b.tools, "Programs/Vault test lab/vault_test_lab.py") {
		t.Errorf("tools are in %s", b.tools)
	}
	if got := program(t, a.places.Home).tools; got != b.tools {
		t.Errorf("the next start looks in %s", got)
	}
}

func TestVaultsThatAreNone(t *testing.T) {
	a, vault := ready(t)
	for _, p := range []string{"", filepath.Join(vault, "wiki"), filepath.Join(vault, "index.md"), filepath.Join(vault, "nothing"), a.places.Documents} {
		if _, err := a.Install(context.Background(), p, []string{"lab"}, quiet); err == nil {
			t.Errorf("%q was taken for a vault", p)
		}
	}
	if there(a.places.Documents, "Second Brain tools") {
		t.Error("something was made all the same")
	}
	// A vault that is the whole Documents folder: nothing of the program may land in it.
	os.Mkdir(filepath.Join(a.places.Documents, ".obsidian"), 0o755)
	before := picture(t, a.places.Documents)
	install(t, a, a.places.Documents, "lab", "centre")
	same(t, "the vault", before, picture(t, a.places.Documents))
}

func TestPathsAsWindowsCopiesThem(t *testing.T) {
	a, vault := ready(t)
	install(t, a, `  "`+vault+string(filepath.Separator)+`" `, "lab")
	if a.state.Vault != vault {
		t.Errorf("vault %q", a.state.Vault)
	}
}

func TestWithoutPythonTheToolsComeButNoShortcuts(t *testing.T) {
	a, vault := ready(t)
	python := a.python
	a.python = Python{}
	r := install(t, a, vault, "centre", "money")
	if there(a.tools, "Command centre.lnk") || !there(a.tools, "Money cockpit.lnk") {
		t.Error("the shortcuts are wrong")
	}
	if !slices.ContainsFunc(r.Notes, func(s string) bool { return strings.Contains(s, "Thonny") }) {
		t.Errorf("it does not say what is missing: %q", r.Notes)
	}
	a.python = python
	if r := install(t, a, vault, "centre", "money"); r.Already || !there(a.tools, "Command centre.lnk") {
		t.Error("the shortcut did not come once Python was there")
	}
}

func TestAFileInUseStopsTheInstallWithItsName(t *testing.T) {
	a, vault := ready(t)
	before := picture(t, vault)
	free := lock(t, filepath.Join(vault, "index.md"))
	_, err := a.Install(context.Background(), vault, []string{"lab"}, quiet)
	var busy *Busy
	if !errors.As(err, &busy) || !strings.Contains(err.Error(), "index.md") {
		t.Errorf("error: %v", err)
	}
	if there(a.tools, "Programs") {
		t.Error("something was installed without a backup")
	}
	free()
	same(t, "the vault", before, picture(t, vault))
	if a = program(t, a.places.Home); a.state.Phase != "" {
		t.Errorf("phase %q", a.state.Phase)
	}
	install(t, a, vault, "lab")
	if a.state.Phase != "done" {
		t.Errorf("phase %q", a.state.Phase)
	}
}

func TestANoteWrittenDuringTheInstallIsReportedAndKept(t *testing.T) {
	a, vault := ready(t)
	written := false
	r, err := a.Install(context.Background(), vault, everything(), func(p Progress) {
		if p.Text == "Placing the tools" && !written {
			written = true
			put(t, vault, "wiki/new.md", "written meanwhile")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.VaultChanges, []string{"wiki/new.md"}) || read(t, vault, "wiki/new.md") != "written meanwhile" {
		t.Errorf("changes: %q", r.VaultChanges)
	}
}
