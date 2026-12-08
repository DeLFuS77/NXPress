//go:build android || nxweb

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "embed"
)

// The page of NXPress, served from this program to the WebView of Android (or a browser): the
// calls it made to Wails go to /__nx/rpc, the events of Go come to it on /__nx/events, and the
// pickers of files are the ones of the system, asked through the page (/__nx/dialog). Only who
// has the token this program was started with is answered: other programs of the phone can reach
// the port too.

//go:embed webshim/shim.js
var shimScript []byte

//go:embed webshim/mobile.css
var mobileStyle []byte

type webServer struct {
	app   *App
	token string
	mutex sync.Mutex
	// the pages listening to the events
	clients map[chan []byte]struct{}
	// the pickers asked of the system, waiting for the paths
	dialogs map[string]chan []string
}

// web is the server of this program, set once it runs.
var web = &webServer{clients: map[chan []byte]struct{}{}, dialogs: map[string]chan []string{}}

// webEntry runs the server when started with --android-server PORT TOKEN.
func webEntry(args []string) (int, bool) {
	if len(args) != 3 || args[0] != "--android-server" {
		return 0, false
	}
	return runWebServer(args[1], args[2]), true
}

func runWebServer(port string, token string) int {
	useDNSOfPhone()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	app := &App{}
	web.app = app
	web.token = token
	app.startup(ctx)
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "nxpress:", err)
		return 1
	}
	fmt.Println("LISTEN", listener.Addr().String())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-signals
		// the work at hand is stopped and its half written files removed
		app.closed(ctx)
		os.Exit(0)
	}()
	server := &http.Server{Handler: web.handler()}
	if err := server.Serve(listener); err != nil {
		fmt.Fprintln(os.Stderr, "nxpress:", err)
		return 1
	}
	return 0
}

// useDNSOfPhone makes Go ask the servers of the phone (NX_DNS, from the Android app), as it
// cannot read them from a file here, or else the public ones.
func useDNSOfPhone() {
	servers := []string{}
	for _, server := range strings.Split(os.Getenv("NX_DNS"), ",") {
		if server = strings.TrimSpace(server); server != "" {
			servers = append(servers, server)
		}
	}
	if len(servers) == 0 {
		servers = []string{"1.1.1.1", "8.8.8.8"}
	}
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network string, _ string) (net.Conn, error) {
		dialer := net.Dialer{Timeout: 5 * time.Second}
		var last error
		for _, server := range servers {
			connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(server, "53"))
			if err == nil {
				return connection, nil
			}
			last = err
		}
		return nil, last
	}}
}

func (s *webServer) handler() http.Handler {
	pages, _ := fs.Sub(frontend, "frontend")
	files := http.FileServer(http.FS(pages))
	head := regexp.MustCompile(`(?i)<head[^>]*>`)
	mux := http.NewServeMux()
	mux.HandleFunc("/__nx/ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("/__nx/shim.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(shimScript)
	})
	mux.HandleFunc("/__nx/mobile.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(mobileStyle)
	})
	mux.HandleFunc("/__nx/rpc/", s.rpc)
	mux.HandleFunc("/__nx/events", s.events)
	mux.HandleFunc("/__nx/dialog", s.dialogResult)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			files.ServeHTTP(w, r)
			return
		}
		page, err := fs.ReadFile(pages, "index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// the shim is there before the script of the page asks for window.go
		page = head.ReplaceAll(page, []byte(`$0<script src="/__nx/shim.js"></script>`))
		// the styles for a phone come after the ones of the page, to win where they meet
		page = bytes.Replace(page, []byte("</head>"), []byte(`<link rel="stylesheet" href="/__nx/mobile.css"></head>`), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// the first visit brings the token; it becomes a cookie the page's calls carry
		if given := r.URL.Query().Get("t"); given != "" && s.same(given) {
			http.SetCookie(w, &http.Cookie{Name: "nx", Value: given, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if !s.allowed(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *webServer) same(given string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(s.token)) == 1
}

func (s *webServer) allowed(r *http.Request) bool {
	if cookie, err := r.Cookie("nx"); err == nil && s.same(cookie.Value) {
		return true
	}
	return s.same(r.Header.Get("X-NX-Token"))
}

var errorType = reflect.TypeOf((*error)(nil)).Elem()

// rpc calls the method of App the page asked for, as Wails does: the arguments come as a JSON
// list, the answer is the value, and an error of Go is what the call fails with.
func (s *webServer) rpc(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/__nx/rpc/")
	method := reflect.ValueOf(s.app).MethodByName(name)
	if r.Method != http.MethodPost || name == "" || !method.IsValid() {
		http.Error(w, "no such call: "+name, http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var given []json.RawMessage
	if len(body) > 0 {
		if err := json.Unmarshal(body, &given); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	kind := method.Type()
	if len(given) > kind.NumIn() {
		http.Error(w, fmt.Sprintf("%s takes %d arguments, not %d", name, kind.NumIn(), len(given)), http.StatusBadRequest)
		return
	}
	arguments := make([]reflect.Value, kind.NumIn())
	for i := range arguments {
		value := reflect.New(kind.In(i))
		if i < len(given) {
			if err := json.Unmarshal(given[i], value.Interface()); err != nil {
				http.Error(w, fmt.Sprintf("%s, argument %d: %v", name, i+1, err), http.StatusBadRequest)
				return
			}
		}
		arguments[i] = value.Elem()
	}
	var result any
	var failure error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				failure = fmt.Errorf("%v", recovered)
			}
		}()
		for _, out := range method.Call(arguments) {
			switch {
			case out.Type() == errorType:
				if !out.IsNil() {
					failure = out.Interface().(error)
				}
			case result == nil:
				result = out.Interface()
			}
		}
	}()
	if failure != nil {
		http.Error(w, failure.Error(), http.StatusInternalServerError)
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// events keeps the connection open and tells the page the events of Go, as they come.
func (s *webServer) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	queue := make(chan []byte, 1024)
	s.mutex.Lock()
	s.clients[queue] = struct{}{}
	s.mutex.Unlock()
	defer func() {
		s.mutex.Lock()
		delete(s.clients, queue)
		s.mutex.Unlock()
	}()
	io.WriteString(w, ": ready\n\n")
	flusher.Flush()
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data := <-queue:
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-beat.C:
			io.WriteString(w, ": beat\n\n")
			flusher.Flush()
		}
	}
}

// broadcast sends an event to the pages open; one that does not keep up misses it.
func (s *webServer) broadcast(name string, data []any) {
	if data == nil {
		data = []any{}
	}
	event, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for queue := range s.clients {
		select {
		case queue <- event:
		default:
		}
	}
}

// dialog asks the system for files, through the page, and waits for the paths: none when the
// user gave up.
func (s *webServer) dialog(kind string, options map[string]any) []string {
	identifier := make([]byte, 8)
	rand.Read(identifier)
	id := hex.EncodeToString(identifier)
	answer := make(chan []string, 1)
	s.mutex.Lock()
	s.dialogs[id] = answer
	s.mutex.Unlock()
	defer func() {
		s.mutex.Lock()
		delete(s.dialogs, id)
		s.mutex.Unlock()
	}()
	options["id"], options["kind"] = id, kind
	s.broadcast("__dialog", []any{options})
	select {
	case paths := <-answer:
		return paths
	case <-time.After(30 * time.Minute):
		return nil
	}
}

func (s *webServer) dialogResult(w http.ResponseWriter, r *http.Request) {
	var result struct {
		ID    string   `json:"id"`
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&result); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	answer, ok := s.dialogs[result.ID]
	s.mutex.Unlock()
	if !ok {
		http.Error(w, errors.New("no such dialog").Error(), http.StatusNotFound)
		return
	}
	select {
	case answer <- result.Paths:
	default:
	}
	w.WriteHeader(http.StatusNoContent)
}
