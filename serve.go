package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed web/index.html
var dashboardHTML []byte

// dashState is the payload of /api/state and of each /api/stream message.
type dashState struct {
	Project     string    `json:"project"`
	Version     string    `json:"version"`
	GeneratedAt time.Time `json:"generated_at"`
	Stats       Stats     `json:"stats"`
	Tasks       []Task    `json:"tasks"`
	Events      []Event   `json:"events"`
}

func buildState() (dashState, error) {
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
		Stats:       computeStats(d.Tasks, d.Now),
		Tasks:       d.Tasks,
		Events:      d.Events,
	}, nil
}

func handleServe(args []string) {
	portStr, args := extractFlag(args, "--port")
	host, _ := extractFlag(args, "--host")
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
	if host == "0.0.0.0" || host == "::" {
		url = fmt.Sprintf("http://localhost:%d (listening on all interfaces)", addr.Port)
		fmt.Fprintln(os.Stderr, "Warning: the dashboard has no authentication; anyone who can reach this port can read your tasks.")
	}
	fmt.Printf("scope dashboard for %s: %s\nCtrl+C to stop.\n", projectName(), url)

	srv := &http.Server{Handler: dashboardMux(isLoopback(host)), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		die(false, err.Error())
	}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// dashboardMux serves the read-only dashboard. When bound to loopback it only
// answers requests whose Host header is a loopback name, which blocks DNS
// rebinding attacks from web pages trying to read the task list.
func dashboardMux(loopbackOnly bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
		_, _ = w.Write(dashboardHTML)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := buildState()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(st)
	})
	mux.HandleFunc("GET /api/stream", serveStream)

	if !loopbackOnly {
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
func serveStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		st, err := buildState()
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
