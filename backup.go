package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Manifest is the list of everything a backup holds. It lies in the ZIP too.
type Manifest struct {
	Program string
	Vault   string
	Made    string
	Tree
}

// Progress is what a long job tells the page.
type Progress struct {
	Text        string
	Done, Total int
}

const (
	manifestName = "backup.json"
	whole        = 32 << 20 // files up to this size are read at once
)

const backupText = `This is a full copy of a notes folder (an Obsidian vault), made by the Second Brain installer.

Folder:  %s
Made:    %s
Files:   %d

To get a note back by hand: open this ZIP and copy the note out of the folder "%s".
To get everything back: start the Second Brain installer and choose Undo. Or extract the folder from this ZIP and open it in Obsidian.
The file backup.json is the list that the installer uses to check the copy. Leave it in the ZIP.
`

var errChanged = errors.New("it was changed while it was read")

// backup copies a whole folder into one ZIP, reads the ZIP again and compares
// every file. The ZIP gets its name only when it is complete and right.
func backup(ctx context.Context, vault, to string, tell func(Progress)) (*Manifest, error) {
	t, err := look(vault)
	if err != nil {
		return nil, err
	}
	need := int64(0)
	for _, e := range t.Files {
		need += e.Size
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return nil, err
	}
	if free, err := space(filepath.Dir(to)); err == nil && free < need+need/50+(64<<20) {
		return nil, fmt.Errorf("there is not enough room for the backup: it may need %s, and %s are free on that drive", size(need+(64<<20)), size(free))
	}
	part := to + ".part"
	m, err := copyAll(ctx, vault, part, t, tell)
	if err == nil {
		err = verify(ctx, part, m, tell)
	}
	if err == nil {
		err = move(part, to)
	}
	if err != nil {
		os.Remove(part)
		return nil, err
	}
	return m, nil
}

func copyAll(ctx context.Context, vault, to string, t Tree, tell func(Progress)) (m *Manifest, err error) {
	if err := touch("write", to); err != nil {
		return nil, err
	}
	f, err := os.Create(to)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	z := zip.NewWriter(f)
	top := topName(vault)
	m = &Manifest{Program: "Second Brain installer " + version, Vault: vault, Made: time.Now().Format("2006-01-02 15:04:05"),
		Tree: Tree{Files: map[string]Entry{}, Dirs: t.Dirs, Links: t.Links}}
	for _, d := range t.Dirs {
		if _, err := z.Create(top + "/" + d + "/"); err != nil {
			return nil, err
		}
	}
	busy := &Busy{What: "These files could not be read"}
	for i, name := range sorted(t.Files) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tell(Progress{"Copying your vault", i, len(t.Files)})
		e, err := copyOne(z, filepath.Join(vault, filepath.FromSlash(name)), top+"/"+name)
		switch {
		case errors.Is(err, fs.ErrNotExist): // deleted a moment ago
		case err != nil && ctx.Err() == nil && !full(err):
			busy.Files, busy.Why = append(busy.Files, name), err
		case err != nil:
			return nil, err
		default:
			m.Files[name] = e
		}
	}
	if len(busy.Files) > 0 {
		return nil, busy
	}
	list, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return nil, err
	}
	for name, b := range map[string][]byte{manifestName: list,
		"READ ME.txt": []byte(strings.ReplaceAll(fmt.Sprintf(backupText, vault, m.Made, len(m.Files), top), "\n", "\r\n"))} {
		w, err := z.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(b); err != nil {
			return nil, err
		}
	}
	return m, errors.Join(z.Close(), f.Sync())
}

// topName is the folder inside the ZIP. It is never one of the two other names.
func topName(vault string) string {
	name := filepath.Base(vault)
	if name == manifestName || name == "READ ME.txt" || name == string(filepath.Separator) || name == "." || strings.HasSuffix(name, `\`) {
		return "Vault"
	}
	return name
}

func copyOne(z *zip.Writer, from, name string) (Entry, error) {
	e, b, err := steady(from)
	if err != nil {
		return e, err
	}
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Unix(0, e.Time)}
	switch ext := strings.ToLower(filepath.Ext(name)); {
	case ext == ".png", ext == ".jpg", ext == ".jpeg", ext == ".webp", ext == ".gif", ext == ".heic", ext == ".mp4", ext == ".mov", ext == ".mp3", ext == ".m4a", ext == ".zip", ext == ".pdf", ext == ".docx", ext == ".xlsx", ext == ".pptx", strings.Contains(name, "/.git/"):
		h.Method = zip.Store // it would hardly get smaller
	}
	if b != nil {
		w, err := z.CreateHeader(h)
		if err != nil {
			return e, err
		}
		_, err = w.Write(b)
		return e, err
	}
	// Too large to hold: it is copied while its sum is taken, and has to be the same before and after.
	f, err := open(from)
	if err != nil {
		return e, err
	}
	defer f.Close()
	w, err := z.CreateHeader(h)
	if err != nil {
		return e, err
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(w, sum), f); err != nil {
		return e, err
	}
	if hex.EncodeToString(sum.Sum(nil)) != e.Sum {
		return e, errChanged
	}
	return e, nil
}

// steady reads a file that nobody is writing to at this moment. A large file
// comes without its contents.
func steady(p string) (e Entry, b []byte, err error) {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		info, err := os.Stat(p)
		if err != nil {
			return e, nil, err
		}
		if info.Size() > whole {
			e, err = sum(p)
			b = nil
		} else {
			e, b, err = readAll(p)
		}
		if err != nil {
			return e, nil, err
		}
		after, err := os.Stat(p)
		if err != nil {
			return e, nil, err
		}
		// A file that was saved within the last moments may still be half written.
		young := time.Since(after.ModTime())
		if after.ModTime().UnixNano() == e.Time && after.Size() == e.Size && (young > 300*time.Millisecond || young < 0) {
			return e, b, nil
		}
		if after.ModTime().UnixNano() == e.Time && after.Size() == e.Size {
			if second, err := sum(p); err == nil && second == e && settled(p, e) {
				return e, b, nil
			}
		}
	}
	return e, nil, errChanged
}

// settled waits a moment and says whether the file is still the same.
func settled(p string, e Entry) bool {
	time.Sleep(15 * time.Millisecond)
	info, err := os.Stat(p)
	return err == nil && info.Size() == e.Size && info.ModTime().UnixNano() == e.Time
}

func readAll(p string) (Entry, []byte, error) {
	f, err := open(p)
	if err != nil {
		return Entry{}, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Entry{}, nil, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return Entry{}, nil, err
	}
	if b == nil {
		b = []byte{}
	}
	return Entry{int64(len(b)), info.ModTime().UnixNano(), sumOf(b)}, b, nil
}

// verify reads a backup from the disk and compares every file with the list.
func verify(ctx context.Context, p string, m *Manifest, tell func(Progress)) error {
	z, err := zip.OpenReader(p)
	if err != nil {
		return fmt.Errorf("the backup cannot be opened again: %w", err)
	}
	defer z.Close()
	top, found := topName(m.Vault)+"/", 0
	for i, f := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		tell(Progress{"Checking the backup", i, len(z.File)})
		name, ok := strings.CutPrefix(f.Name, top)
		if !ok || strings.HasSuffix(name, "/") {
			continue
		}
		b := sha256.New()
		r, err := f.Open()
		if err == nil {
			_, err = io.Copy(b, r)
			r.Close()
		}
		if err != nil || hex.EncodeToString(b.Sum(nil)) != m.Files[name].Sum {
			return fmt.Errorf("the backup of %s is not the same as the file (%v)", name, err)
		}
		found++
	}
	if found != len(m.Files) {
		return fmt.Errorf("the backup holds %d files instead of %d", found, len(m.Files))
	}
	return nil
}

func readManifest(p string) (*Manifest, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	b, err := readEntry(&z.Reader, manifestName)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.Files == nil {
		return nil, errors.New("the list in the backup is empty")
	}
	return &m, nil
}

func readEntry(z *zip.Reader, name string) ([]byte, error) {
	for _, f := range z.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			var b bytes.Buffer
			_, err = io.Copy(&b, r)
			return b.Bytes(), err
		}
	}
	return nil, fmt.Errorf("%s is not in the ZIP", name)
}

func fromBackup(p, name string) ([]byte, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, f := range z.File {
		if _, rest, ok := strings.Cut(f.Name, "/"); ok && rest == name {
			return readEntry(&z.Reader, f.Name)
		}
	}
	return nil, fmt.Errorf("%s is not in the backup", name)
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)/1024)
}
