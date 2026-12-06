package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed web/index.html
var dashboardHTML string

// dashState is the payload of /api/state and of each /api/stream message.
type dashState struct {
	Project     string    `json:"project"`
	Version     string    `json:"version"`
	GeneratedAt time.Time `json:"generated_at"`
	ReadOnly    bool      `json:"read_only"`
	Stats       Stats     `json:"stats"`
	Tasks       []Task    `json:"tasks"`
	Events      []Event   `json:"events"`
}

func buildState(readOnly bool) (dashState, error) {
	d, err := loadDashData(300)
	if err != nil {
		return dashState{}, err
	}
	if d.Tasks == nil {
		d.Tasks = []Task{}
	}
	return dashState{
		Project:     d.Project,
		Version:     version,
		GeneratedAt: d.Now,
		ReadOnly:    readOnly,
		Stats:       computeStats(d.Tasks, d.Now),
		Tasks:       d.Tasks,
		Events:      d.Events,
	}, nil
}

// serverConfig controls what the dashboard server allows.
type serverConfig struct {
	LoopbackOnly bool   // reject requests whose Host is not a loopback name
	ReadOnly     bool   // disable the write API
	Token        string // required in X-Scope-Token on every write
}

func handleServe(args []string) {
	portStr, args := extractFlag(args, "--port")
	host, args := extractFlag(args, "--host")
	readOnly, _ := extractBoolFlag(args, "--read-only")
	requireInit(false)
	if host == "" {
		host = "127.0.0.1"
	}
	port := 7420
	if portStr != "" {
		n, err := strconv.Atoi(portStr)
		if err != nil || n < 0 || n > 65535 {
			die(false, fmt.Sprintf("invalid --port '%s'", portStr))
		}
		port = n
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		die(false, err.Error())
	}
	addr := ln.Addr().(*net.TCPAddr)
	url := fmt.Sprintf("http://%s", net.JoinHostPort(host, strconv.Itoa(addr.Port)))
	if !isLoopback(host) {
		url = fmt.Sprintf("http://localhost:%d (listening on %s)", addr.Port, host)
		if !readOnly {
			readOnly = true
			fmt.Fprintln(os.Stderr, "Note: editing is disabled when listening beyond localhost; the board is read-only.")
		}
		fmt.Fprintln(os.Stderr, "Warning: the board has no authentication; anyone who can reach this port can read your tasks.")
	}
	mode := "editable"
	if readOnly {
		mode = "read-only"
	}
	fmt.Printf("scope board for %s (%s): %s\nCtrl+C to stop.\n", projectName(), mode, url)

	forceHumanActor() // changes made on the board are the human's
	cfg := serverConfig{LoopbackOnly: isLoopback(host), ReadOnly: readOnly, Token: newToken()}
	srv := &http.Server{Handler: dashboardMux(cfg), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		die(false, err.Error())
	}
}

func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		die(false, "generating token: "+err.Error())
	}
	return hex.EncodeToString(b)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// dashboardMux serves the board and its API.
//
// Security model: the server listens on loopback by default. Reads and writes
// only answer loopback Host headers (blocks DNS rebinding). Writes also need
// the per-process random token embedded in the page, sent as X-Scope-Token,
// plus a JSON content type and a same-origin Origin header when present.
// Other sites cannot read the page to learn the token, and custom headers
// force a CORS preflight that this server never approves, so cross-site
// requests (CSRF) cannot modify tasks.
func dashboardMux(cfg serverConfig) http.Handler {
	page := strings.Replace(dashboardHTML, "__SCOPE_TOKEN__", cfg.Token, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = io.WriteString(w, page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := buildState(cfg.ReadOnly)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) { serveStream(w, r, cfg.ReadOnly) })

	write := func(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if cfg.ReadOnly {
				writeErr(w, http.StatusForbidden, "this board is read-only")
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Scope-Token")), []byte(cfg.Token)) != 1 {
				writeErr(w, http.StatusForbidden, "missing or invalid token; reload the page")
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				writeErr(w, http.StatusForbidden, "cross-origin request refused")
				return
			}
			if r.Method != http.MethodDelete && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				writeErr(w, http.StatusUnsupportedMediaType, "send application/json")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			h(w, r)
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v interface{}) bool {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return false
		}
		return true
	}
	opError := func(w http.ResponseWriter, err error) {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
	}

	mux.HandleFunc("POST /api/tasks", write(func(w http.ResponseWriter, r *http.Request) {
		var spec AddSpec
		if !decode(w, r, &spec) {
			return
		}
		t, err := opAdd(spec)
		if err != nil {
			opError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, t)
	}))
	mux.HandleFunc("PATCH /api/tasks/{id}", write(func(w http.ResponseWriter, r *http.Request) {
		var patch TaskPatch
		if !decode(w, r, &patch) {
			return
		}
		patch.Reopen = true // dragging a done card to "In progress" reopens it
		t, err := opPatch(r.PathValue("id"), patch)
		if err != nil {
			opError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
	}))
	mux.HandleFunc("DELETE /api/tasks/{id}", write(func(w http.ResponseWriter, r *http.Request) {
		t, err := opRemove(r.PathValue("id"))
		if err != nil {
			opError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
	}))

	if !cfg.LoopbackOnly {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if hh, _, err := net.SplitHostPort(r.Host); err == nil {
			h = hh
		}
		h = strings.Trim(h, "[]")
		if !isLoopback(h) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serveStream pushes the full state as a Server-Sent Event whenever the task
// file or activity log changes, plus a heartbeat comment every 15s.
func serveStream(w http.ResponseWriter, r *http.Request, readOnly bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		st, err := buildState(readOnly)
		if err != nil {
			_, err = fmt.Fprintf(w, "event: problem\ndata: %q\n\n", err.Error())
		} else {
			data, _ := json.Marshal(st)
			_, err = fmt.Fprintf(w, "event: state\ndata: %s\n\n", data)
		}
		flusher.Flush()
		return err == nil
	}

	last := fileStamp()
	if !send() {
		return
	}
	poll := time.NewTicker(400 * time.Millisecond)
	heartbeat := time.NewTicker(15 * time.Second)
	defer poll.Stop()
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
			if s := fileStamp(); s != last {
				last = s
				if !send() {
					return
				}
			}
		}
	}
}
