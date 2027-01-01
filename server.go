package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed web
var web embed.FS

// Server is the page and the work that it starts. One thing runs at a time.
type Server struct {
	app     *App
	handler http.Handler
	stay    stay

	mu      sync.Mutex
	running bool
	job     string
	cancel  context.CancelFunc
	said    Progress
	err     error
	stopped bool
	done    *Result
	undone  *Undone
	look    *UndoLook
	state   map[string]any // the record as it was when the work began
	idle    *sync.Cond
}

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// NewServer serves the page and its data. host is the only address it answers
// to, so another website cannot reach it through the browser.
func NewServer(host string, a *App) *Server {
	s := &Server{app: a}
	s.idle = sync.NewCond(&s.mu)
	pages, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(pages))
	mux.HandleFunc("GET /api/stay", s.stay.serve)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) { send(w, s.now(), nil) })
	post := func(path string, do func(q Ask) error) {
		mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
			var q Ask
			if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(&q); err != nil {
				send(w, nil, errors.New("the page sent something that cannot be read"))
				return
			}
			send(w, true, do(q))
		})
	}
	post("install", func(q Ask) error {
		return s.start("install", func(ctx context.Context, tell func(Progress)) (err error) {
			s.done, err = a.Install(ctx, q.Vault, q.Want, tell)
			return err
		})
	})
	post("look", func(q Ask) error {
		return s.start("look", func(ctx context.Context, tell func(Progress)) (err error) {
			s.look, err = a.LookAtUndo(ctx, q.Backup, tell)
			return err
		})
	})
	post("undo", func(q Ask) error {
		return s.start("undo", func(ctx context.Context, tell func(Progress)) (err error) {
			s.undone, err = a.Undo(ctx, q.Restore, q.Backup, q.Code, tell)
			if errors.Is(err, errOldList) {
				look, e := a.LookAtUndo(ctx, q.Backup, tell)
				if e != nil {
					return e
				}
				s.look = look
			}
			return err
		})
	})
	post("go-on", func(Ask) error {
		job := "install"
		if s.now()["Phase"] == "undoing" {
			job = "undo"
		}
		return s.start(job, func(ctx context.Context, tell func(Progress)) error {
			r, err := a.GoOn(ctx, tell)
			switch r := r.(type) {
			case *Result:
				s.done = r
			case *Undone:
				s.undone = r
			}
			return err
		})
	})
	post("stop", func(Ask) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.running {
			s.cancel()
		}
		return nil
	})
	post("back", func(Ask) error { // from a result to the first screen
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.running {
			s.forget()
		}
		return nil
	})
	post("open", func(q Ask) error { return a.show(q.What) })
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != host || strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Installer") != "1" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// Ask is what the page sends.
type Ask struct {
	Vault, Backup, Code, What string
	Want                      []string
	Restore                   bool
}

func (s *Server) forget() {
	s.err, s.stopped, s.done, s.undone, s.look = nil, false, nil, nil, nil
}

func (s *Server) start(job string, do func(context.Context, func(Progress)) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return errors.New("something is still running")
	}
	s.forget()
	s.state = s.record()
	ctx, cancel := context.WithCancel(context.Background())
	s.running, s.job, s.cancel, s.said = true, job, cancel, Progress{}
	go func() {
		err := do(ctx, func(p Progress) {
			s.mu.Lock()
			s.said = p
			s.mu.Unlock()
		})
		s.mu.Lock()
		s.err, s.stopped = err, errors.Is(err, context.Canceled)
		s.running = false
		s.idle.Broadcast()
		s.mu.Unlock()
		cancel()
	}()
	return nil
}

// Wait returns when nothing is running.
func (s *Server) Wait() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.running {
		s.idle.Wait()
	}
}

// record is the part of the answer that comes from the record of the installer.
func (s *Server) record() map[string]any {
	a := s.app
	type upgrade struct {
		ID, Name, Version, Does, Needs string
		Waits, Installed, Brings       bool
		With                           []string
	}
	var ups []upgrade
	for _, u := range catalog {
		_, ok := a.state.Installed[u.ID]
		ups = append(ups, upgrade{ID: u.ID, Name: u.Name, Version: u.Version, Does: u.Does, Needs: u.Needs, Waits: u.Waits, Installed: ok, With: u.with})
	}
	return map[string]any{"Version": version, "Phase": a.state.Phase, "Vault": a.state.Vault, "Vaults": a.vaults(os.Getenv("APPDATA")), "Want": a.state.Want,
		"Upgrades": ups, "Python": a.python.Version, "Tools": a.tools, "Backups": a.backups, "Steps": a.steps(), "Desk": a.desk(),
		"Undoing": a.state.Undo != nil && a.state.Undo.Restore}
}

func (s *Server) now() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]any{}
	if !s.running {
		s.state = s.record()
	}
	for k, v := range s.state {
		out[k] = v
	}
	out["Obsidian"] = obsidianOpen()
	out["Running"], out["Job"], out["Progress"], out["Stopped"] = s.running, s.job, s.said, s.stopped
	if s.running {
		return out
	}
	if s.err != nil && !s.stopped {
		out["Error"] = sentence(s.err)
		var b *Busy
		if errors.As(s.err, &b) {
			out["Files"] = b.Files
		}
	}
	if s.done != nil && s.err == nil {
		out["Done"] = s.done
	}
	if s.undone != nil && s.err == nil {
		out["Undone"] = s.undone
	}
	if s.look != nil {
		out["Look"] = s.look
	}
	return out
}

// sentence makes a message of the program one that can stand alone.
func sentence(err error) string {
	t := strings.TrimRight(err.Error(), ". \n")
	for i, r := range t {
		if i == 0 {
			return strings.ToUpper(string(r)) + t[len(string(r)):] + "."
		}
	}
	return "Something went wrong."
}

// show opens one of the folders, and nothing else.
func (a *App) show(what string) error {
	p, ok := map[string]string{"tools": a.tools, "backups": a.backups, "skills": filepath.Join(a.tools, "Skills to upload"), "desk": a.desk(),
		"start": filepath.Join(a.tools, "START HERE.html"), "vault": a.state.Vault}[what]
	if !ok || p == "" {
		return errors.New("there is no such folder")
	}
	if !exists(p) {
		return fmt.Errorf("%s is not there any more", p)
	}
	return showFolder(p)
}

func send(w http.ResponseWriter, value any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		value = map[string]string{"Error": sentence(err)}
	}
	json.NewEncoder(w).Encode(value)
}
