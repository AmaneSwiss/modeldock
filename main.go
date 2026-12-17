package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var assets embed.FS

type server struct {
	root                             *os.Root
	hub, ollama, strata              string
	hfToken, strataToken, admin, key string
	public                           bool
	mu                               sync.Mutex
	jobs                             []*job
	wake                             chan struct{}
	checkWake                        chan struct{}
	checking                         bool
	interval                         time.Duration
}

func (s *server) configure(fs *flag.FlagSet, args []string, lookup func(string) (string, bool)) (string, string, error) {
	host := fs.String("listen", "127.0.0.1", "Listen IP address or hostname (MODELDOCK_LISTEN)")
	port := fs.String("port", "8787", "TCP port (MODELDOCK_PORT)")
	dir := fs.String("data", "models", "Storage directory (MODELDOCK_DATA)")
	fs.StringVar(&s.ollama, "ollama", "http://127.0.0.1:11434", "Ollama URL, empty to disable (OLLAMA_URL)")
	fs.StringVar(&s.strata, "strata", "", "Strata URL without /v1 (STRATA_URL)")
	fs.BoolVar(&s.public, "public-api", false, "Allow file access and inference without an API key (MODELDOCK_PUBLIC_API)")
	fs.DurationVar(&s.interval, "check-interval", 24*time.Hour, "Time between update checks, 0 to disable (MODELDOCK_CHECK_INTERVAL)")
	if err := fs.Parse(args); err != nil {
		return "", "", err
	}

	// Reuse the flag parsers for environment values. Explicit flags take priority.
	bindings := map[string]string{
		"listen": "MODELDOCK_LISTEN", "port": "MODELDOCK_PORT", "data": "MODELDOCK_DATA",
		"ollama": "OLLAMA_URL", "strata": "STRATA_URL",
		"public-api": "MODELDOCK_PUBLIC_API", "check-interval": "MODELDOCK_CHECK_INTERVAL",
	}
	fs.Visit(func(f *flag.Flag) { delete(bindings, f.Name) })
	for name, key := range bindings {
		value, ok := lookup(key)
		if !ok || (value == "" && name != "ollama") {
			continue
		}
		if err := fs.Set(name, value); err != nil {
			return "", "", fmt.Errorf("invalid %s: %w", key, err)
		}
	}
	if s.interval < 0 {
		return "", "", errors.New("MODELDOCK_CHECK_INTERVAL (-check-interval) cannot be negative")
	}
	for _, endpoint := range []*string{&s.ollama, &s.strata} {
		*endpoint = strings.TrimRight(*endpoint, "/")
		if *endpoint == "" {
			continue
		}
		u, e := url.Parse(*endpoint)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", "", errors.New("Invalid backend URL (OLLAMA_URL or STRATA_URL)")
		}
	}
	// A legacy host:port setting includes its own port unless -port overrides it.
	if h, p, err := net.SplitHostPort(*host); err == nil {
		*host = h
		if _, useDefaultOrEnv := bindings["port"]; useDefaultOrEnv {
			*port = p
		}
	} else if strings.ContainsAny(*host, "[]:") {
		if strings.HasPrefix(*host, "[") && strings.HasSuffix(*host, "]") {
			*host = (*host)[1 : len(*host)-1]
		}
		ip, err := netip.ParseAddr(*host)
		if err != nil || !ip.Is6() {
			return "", "", errors.New("invalid MODELDOCK_LISTEN (-listen) address")
		}
		*host = ip.String()
	}
	if n, err := strconv.ParseUint(*port, 10, 16); err != nil || n == 0 {
		return "", "", errors.New("MODELDOCK_PORT (-port) must be between 1 and 65535")
	}
	return net.JoinHostPort(*host, *port), *dir, nil
}

func main() {
	s := &server{hub: "https://huggingface.co", hfToken: os.Getenv("HF_ACCESS_TOKEN"), strataToken: os.Getenv("STRATA_API_KEY"), admin: os.Getenv("MODELDOCK_ADMIN_KEY"), key: os.Getenv("MODELDOCK_API_KEY")}
	addr, dir, err := s.configure(flag.CommandLine, os.Args[1:], os.LookupEnv)
	must(err)
	location, err := filepath.Abs(dir)
	must(err)
	must(os.MkdirAll(location, 0700))
	s.root, err = os.OpenRoot(location)
	must(err)
	defer s.root.Close()
	must(s.load())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: addr, Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	listener, err := net.Listen("tcp", addr)
	must(err)
	must(s.initKeys(log.Default()))
	var tasks sync.WaitGroup
	tasks.Go(func() { s.worker(ctx) })
	tasks.Go(func() {
		s.verify(ctx)
		s.checkLoop(ctx)
	})
	go func() { <-ctx.Done(); srv.Close() }()
	log.Printf("ModelDock · http://%s · %s", listener.Addr(), location)
	if err = srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	tasks.Wait()
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func output(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	output(w, map[string]any{"error": map[string]string{"message": msg}})
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "Invalid JSON request")
		return false
	}
	return true
}

// Only keys created for this process may appear in the startup log.
func (s *server) initKeys(logger *log.Logger) error {
	s.admin = strings.TrimSpace(s.admin)
	s.key = strings.TrimSpace(s.key)
	if s.admin != "" && s.admin == s.key {
		return errors.New("Use different keys for the API and admin access")
	}
	generate := func(name string) string {
		var buf [32]byte
		rand.Read(buf[:])
		value := hex.EncodeToString(buf[:])
		logger.Printf("Generated for this session · %s=%s", name, value)
		return value
	}
	if s.admin == "" {
		s.admin = generate("MODELDOCK_ADMIN_KEY")
	}
	if s.key == "" {
		s.key = generate("MODELDOCK_API_KEY")
	}
	return nil
}

func matches(r *http.Request, key string) bool {
	return key != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(assets, "web")
	static := http.FileServerFS(web)
	mux.Handle("GET /{$}", static)
	mux.Handle("GET /app.js", static)
	mux.Handle("GET /theme.js", static)
	mux.Handle("GET /i18n.js", static)
	mux.Handle("GET /translations.js", static)
	mux.Handle("GET /style.css", static)
	mux.HandleFunc("GET /manage/search", s.search)
	mux.HandleFunc("GET /manage/files", s.files)
	mux.HandleFunc("GET /manage/state", s.state)
	mux.HandleFunc("POST /manage/downloads", s.enqueue)
	mux.HandleFunc("POST /manage/check", s.checkNow)
	mux.HandleFunc("POST /manage/jobs/{id}/{action}", s.change)
	mux.HandleFunc("GET /{owner}/{repo}/resolve/{revision}/{file...}", s.serveFile)
	hubMux := http.NewServeMux()
	hubMux.HandleFunc("GET /api/models", s.localModels)
	hubMux.HandleFunc("GET /api/models/{owner}/{repo}", s.localModels)
	hubMux.HandleFunc("GET /api/models/{owner}/{repo}/revision/{revision}", s.localModels)
	mux.HandleFunc("GET /v1/models", s.models)
	for _, p := range []string{"GET /api/version", "GET /api/tags", "GET /api/ps", "POST /api/chat", "POST /api/show", "POST /api/generate", "POST /api/embed", "POST /api/embeddings", "POST /v1/chat/completions", "POST /v1/completions", "POST /v1/embeddings", "POST /v1/responses"} {
		mux.HandleFunc(p, s.proxy)
	}
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		w.Header().Set("Cache-Control", "no-store")
		p := r.URL.Path
		if p != "/" && p != "/style.css" && p != "/app.js" && p != "/theme.js" && p != "/i18n.js" && p != "/translations.js" {
			admin := matches(r, s.admin)
			if !admin && (strings.HasPrefix(p, "/manage/") || !(matches(r, s.key) || s.public)) {
				fail(w, 401, "Access denied. Check your bearer token.")
				return
			}
			if r.URL.RawPath != "" && strings.Contains(strings.ToLower(r.URL.RawPath), "%2f") {
				fail(w, 400, "Invalid path")
				return
			}
		}
		if p == "/api/models" || strings.HasPrefix(p, "/api/models/") {
			hubMux.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}
