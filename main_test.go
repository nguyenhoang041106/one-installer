package main

import (
	"archive/zip"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// madeUp makes a small vault with the kinds of names and files a real one has.
func madeUp(t *testing.T) string {
	t.Helper()
	vault := filepath.Join(t.TempDir(), "Bộ não thứ hai", "Second Brain")
	for name, text := range map[string]string{
		"CLAUDE.md":                       "# Rules\n",
		"index.md":                        "# Index\n\n- [[Thiết bị điện]]\n",
		"Due.md":                          "- 2026-02-03: essay\r\n",
		"wiki/Thiết bị điện.md":           "Máy biến áp\n",
		"wiki/me/Goals 100% & more #1.md": "one\n",
		"wiki/de\u0302m.md":               "the accents of this name are stored on their own\n",
		"attachments/picture.png":         "\x89PNG\x00\x01\x02",
		"empty.md":                        "",
		".obsidian/app.json":              "{}",
		".obsidian/workspace.json":        `{"a":1}`,
		".smart-env/multi/index.ajson":    "x",
		".git/HEAD":                       "ref: refs/heads/main\n",
		".git/objects/aa/bbccdd":          "packed",
		"tools/" + strings.TrimSpace(strings.Repeat("long folder name ", 6)) + "/" + strings.TrimSpace(strings.Repeat("long file name ", 9)) + ".md": "far down\n",
	} {
		put(t, vault, name, text)
	}
	if err := os.MkdirAll(filepath.Join(vault, "inbox", "nothing here"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2025, 3, 4, 5, 6, 7, 123456700, time.UTC)
	if err := os.Chtimes(filepath.Join(vault, "wiki", "Thiết bị điện.md"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(vault, ".git", "objects", "aa", "bbccdd"), 0o444); err != nil {
		t.Fatal(err)
	}
	return vault
}

func put(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func there(root, name string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
	return err == nil
}

// picture is every file with its contents and time, and every folder.
func picture(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		out[rel] = i.ModTime().UTC().Format(time.RFC3339Nano) + " " + string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, what string, want, got map[string]string) {
	t.Helper()
	for k, v := range want {
		if g, ok := got[k]; !ok {
			t.Errorf("%s: %q is gone", what, k)
		} else if g != v {
			t.Errorf("%s: %q is different: %q, and it was %q", what, k, g, v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %q is new", what, k)
		}
	}
}

func quiet(Progress) {}

func TestBackupHoldsEveryFileAndCanBeReadBack(t *testing.T) {
	vault := madeUp(t)
	before := picture(t, vault)
	to := filepath.Join(t.TempDir(), "backup.zip")
	m, err := backup(context.Background(), vault, to, quiet)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the vault after a backup", before, picture(t, vault))
	files := 0
	for k := range before {
		if !strings.HasSuffix(k, "/") {
			files++
		}
	}
	if len(m.Files) != files {
		t.Errorf("%d files in the backup, %d in the vault", len(m.Files), files)
	}
	z, err := zip.OpenReader(to)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	seen := map[string]bool{}
	for _, f := range z.File {
		seen[f.Name] = true
		if f.NonUTF8 {
			t.Errorf("the name %q is not marked as Unicode", f.Name)
		}
	}
	for _, name := range []string{"Second Brain/wiki/Thiết bị điện.md", "Second Brain/wiki/de\u0302m.md", "Second Brain/inbox/nothing here/", "Second Brain/.git/HEAD", "READ ME.txt", "backup.json"} {
		if !seen[name] {
			t.Errorf("%q is not in the ZIP", name)
		}
	}
	again, err := readManifest(to)
	if err != nil {
		t.Fatal(err)
	}
	if again.Files["wiki/Thiết bị điện.md"] != m.Files["wiki/Thiết bị điện.md"] || len(again.Files) != files {
		t.Error("the list in the ZIP is not the list of the backup")
	}
	if there(filepath.Dir(to), "backup.zip.part") {
		t.Error("the unfinished file is still there")
	}
}

func TestBackupNoticesADamagedZip(t *testing.T) {
	vault := madeUp(t)
	to := filepath.Join(t.TempDir(), "backup.zip")
	m, err := backup(context.Background(), vault, to, quiet)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(to)
	at := strings.Index(string(b), "ref: refs/heads") // .git is stored as it is
	if at < 0 {
		at = strings.Index(string(b), "packed")
	}
	if at < 0 {
		t.Fatal("no stored file found to damage")
	}
	b[at] ^= 1
	os.WriteFile(to, b, 0o644)
	if err := verify(context.Background(), to, m, quiet); err == nil {
		t.Error("a damaged backup was taken for a good one")
	}
}

func TestBackupThatIsStoppedLeavesNothing(t *testing.T) {
	vault := madeUp(t)
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	_, err := backup(ctx, vault, filepath.Join(dir, "b.zip"), func(p Progress) {
		if p.Done > 20 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestBackupNamesFilesThatCannotBeRead(t *testing.T) {
	vault := madeUp(t)
	free := lock(t, filepath.Join(vault, "wiki", "Thiết bị điện.md"))
	dir := t.TempDir()
	_, err := backup(context.Background(), vault, filepath.Join(dir, "b.zip"), quiet)
	var busy *Busy
	if !errors.As(err, &busy) || len(busy.Files) != 1 || busy.Files[0] != "wiki/Thiết bị điện.md" {
		t.Fatalf("error: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	free()
	if _, err := backup(context.Background(), vault, filepath.Join(dir, "b.zip"), quiet); err != nil {
		t.Errorf("after the file was free again: %v", err)
	}
}

func TestBackupDoesNotFollowLinks(t *testing.T) {
	vault := madeUp(t)
	outside := t.TempDir()
	put(t, outside, "private.txt", "not part of the vault")
	link(t, outside, filepath.Join(vault, "linked"))
	m, err := backup(context.Background(), vault, filepath.Join(t.TempDir(), "b.zip"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Links) != 1 || m.Links[0] != "linked" {
		t.Errorf("links: %q", m.Links)
	}
	for k := range m.Files {
		if strings.HasPrefix(k, "linked") {
			t.Errorf("%q came through a link", k)
		}
	}
}

func TestBackupTakesANoteThatIsSavedMeanwhileWhole(t *testing.T) {
	vault := madeUp(t)
	a, b := strings.Repeat("a", 3<<20), strings.Repeat("b", 3<<20)
	p := filepath.Join(vault, "wiki", "busy.md")
	os.WriteFile(p, []byte(a), 0o644)
	stop, ended := make(chan bool), make(chan bool)
	go func() {
		defer close(ended)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			text := a
			if i%2 == 0 {
				text = b
			}
			os.WriteFile(p, []byte(text), 0o644)
			time.Sleep(time.Duration(20+i%7*10) * time.Millisecond)
		}
	}()
	for range 5 {
		to := filepath.Join(t.TempDir(), "b.zip")
		_, err := backup(context.Background(), vault, to, quiet)
		if err != nil {
			t.Error(err)
			break
		}
		text, err := fromBackup(to, "wiki/busy.md")
		if err != nil {
			t.Fatal(err)
		}
		if s := string(text); s != a && s != b {
			t.Errorf("the backup holds a note that was never like that: %d letters, %d of them a", len(s), strings.Count(s, "a"))
		}
	}
	close(stop)
	<-ended
}

func onWindows() bool { return runtime.GOOS == "windows" }
