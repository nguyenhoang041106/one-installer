package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// touch is called before every step on the disk. The tests use it to stop the
// program there, or to make a file unusable.
var touch = func(what, path string) error { return nil }

// patience is how long a file that another program holds open is tried again.
var patience = 3 * time.Second

// Entry is what is known about one file.
type Entry struct {
	Size int64
	Time int64 // of the last change, in nanoseconds
	Sum  string
}

// Tree is what lies in a folder. Names are written with "/".
type Tree struct {
	Files map[string]Entry
	Dirs  []string
	Links []string // never followed
}

// Busy names files that could not be used, mostly because a program has them open.
type Busy struct {
	What  string // what could not be done with them
	Files []string
	Why   error
}

func (b *Busy) Error() string {
	list := b.Files
	more := ""
	if len(list) > 5 {
		list, more = list[:5], fmt.Sprintf(" and %d more", len(b.Files)-5)
	}
	return fmt.Sprintf("%s: %s%s", b.What, strings.Join(list, ", "), more)
}

func (b *Busy) Unwrap() error { return b.Why }

// look lists a folder without reading the files. Sums are empty.
func look(root string) (Tree, error) {
	t := Tree{Files: map[string]Entry{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p != root {
			return nil // it was there a moment ago
		}
		if err != nil {
			return err
		}
		if p == root {
			if !d.IsDir() {
				return fmt.Errorf("%s is not a folder", root)
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		switch {
		case isLink(p, info):
			t.Links = append(t.Links, rel)
			if d.IsDir() {
				return fs.SkipDir
			}
		case info.IsDir():
			t.Dirs = append(t.Dirs, rel)
		case info.Mode().IsRegular() || info.Mode()&fs.ModeIrregular != 0: // irregular: kept in the cloud
			t.Files[rel] = Entry{Size: info.Size(), Time: info.ModTime().UnixNano()}
		}
		return nil
	})
	return t, err
}

// isLink says whether this is a link or, on Windows, a junction.
func isLink(p string, info fs.FileInfo) bool {
	if info.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	if info.Mode()&fs.ModeIrregular != 0 && !info.IsDir() {
		at, err := os.Stat(p)
		return err == nil && at.IsDir()
	}
	return false
}

// linked names the first part of a path below root that is a link, or nothing.
func linked(root, rel string) string {
	at := root
	for _, part := range strings.Split(rel, "/") {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if err != nil {
			return ""
		}
		if isLink(at, info) {
			return at
		}
	}
	return ""
}

// again tries something for a while, because a virus scanner or a sync program
// often holds a file for a moment.
func again(do func() error) error {
	var err error
	for end := time.Now().Add(patience); ; time.Sleep(100 * time.Millisecond) {
		if err = do(); err == nil || errors.Is(err, fs.ErrNotExist) || time.Now().After(end) {
			return err
		}
	}
}

func open(p string) (f *os.File, err error) {
	err = again(func() error {
		if err := touch("open", p); err != nil {
			return err
		}
		f, err = os.Open(p)
		return err
	})
	return f, err
}

// sum reads a file. The time and size are the ones it had before reading.
func sum(p string) (Entry, error) {
	f, err := open(p)
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Entry{}, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return Entry{}, err
	}
	return Entry{info.Size(), info.ModTime().UnixNano(), hex.EncodeToString(h.Sum(nil))}, nil
}

func sumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

const unfinished = ".sb-part" // the ending of a file that is still being written

// write puts a whole file in place or none of it.
func write(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return again(func() error {
		if err := touch("write", p); err != nil {
			return err
		}
		f, err := os.Create(p + unfinished)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		err = errors.Join(err, f.Sync(), f.Close())
		if err == nil {
			err = touch("rename", p)
		}
		if err == nil {
			err = os.Rename(p+unfinished, p)
		}
		if err != nil {
			os.Remove(p + unfinished)
		}
		return err
	})
}

func remove(p string) error {
	err := again(func() error {
		if err := touch("remove", p); err != nil {
			return err
		}
		return os.Remove(p)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func move(from, to string) error {
	return again(func() error {
		if err := touch("move", from); err != nil {
			return err
		}
		return os.Rename(from, to)
	})
}

// inside says whether a place is a folder or lies in it. Windows does not tell
// capitals from small letters.
func inside(p, folder string) bool {
	rel, err := filepath.Rel(strings.ToLower(real(folder)), strings.ToLower(real(p)))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// real follows links in the part of a path that exists.
func real(p string) string {
	p = filepath.Clean(p)
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	up := filepath.Dir(p)
	if up == p {
		return p
	}
	return filepath.Join(real(up), filepath.Base(p))
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
