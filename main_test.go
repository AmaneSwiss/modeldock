package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const rev = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

var payload = fixture(1)

const fileURL = "/org/demo/resolve/main/test.gguf"

func testServer(t *testing.T) *server {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	s := &server{root: root, admin: "admin", key: "client"}
	if err = s.load(); err != nil {
		t.Fatal(err)
	}
	return s
}
func call(s *server, route, body, key string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, route, strings.NewReader(body))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}
func TestPermissions(t *testing.T) {
	s := testServer(t)
	for _, c := range []struct {
		route, body, key string
		status           int
	}{
		{"/manage/state", "", "client", 401}, {"/manage/state", "", "admin", 200}, {"/v1/models", "", "", 401}, {"/v1/models", "", "client", 200}, {fileURL, "", "", 401}, {"/api/create", "{}", "client", 404}, {"/manage/downloads", `{"folder":"../outside","files":["test.gguf"],"revision":"` + rev + `"}`, "admin", 400},
	} {
		if got := call(s, c.route, c.body, c.key).Code; got != c.status {
			t.Errorf("%s got %d want %d", c.route, got, c.status)
		}
	}
}
func TestDownload(t *testing.T) {
	for _, bad := range []bool{false, true} {
		t.Run(fmt.Sprint(bad), func(t *testing.T) {
			s := testServer(t)
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
			if bad {
				hash = strings.Repeat("0", 64)
			}
			hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/models/org/demo/revision/"+rev {
					fmt.Fprintf(w, `{"sha":"%s","siblings":[{"rfilename":"test.gguf","size":%d,"lfs":{"sha256":"%s"}}]}`, rev, len(payload), hash)
					return
				}
				if r.URL.Path != "/org/demo/resolve/"+rev+"/test.gguf" || r.Header.Get("Range") != "bytes=4-" {
					t.Error("expected revision and Range")
				}
				http.ServeContent(w, r, "test.gguf", time.Time{}, strings.NewReader(payload))
			}))
			defer hub.Close()
			s.hub = hub.URL
			body := `{"repo":"org/demo","revision":"` + rev + `","files":["test.gguf","test.gguf"]}`
			if w := call(s, "/manage/downloads", body, "admin"); w.Code != 202 || len(s.jobs) != 1 {
				t.Fatal(w.Body.String())
			}
			if w := call(s, "/manage/downloads", body, "admin"); w.Code != 409 {
				t.Fatal(w.Code)
			}
			j := s.jobs[0]
			if err := s.root.WriteFile(".partial/"+j.ID, []byte(payload[:4]), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { s.worker(ctx); close(done) }()
			limit := time.Now().Add(3 * time.Second)
			for time.Now().Before(limit) {
				s.mu.Lock()
				finished := j.Status == "ready" || j.Status == "failed"
				s.mu.Unlock()
				if finished {
					break
				}
				time.Sleep(time.Millisecond)
			}
			cancel()
			<-done
			if err := s.load(); err != nil {
				t.Fatal(err)
			}
			w := call(s, fileURL, "", "client")
			if !bad {
				for _, route := range []string{"/api/models", "/api/models/org/demo", "/api/models/org/demo/revision/" + rev} {
					if res := call(s, route, "", "client"); res.Code != 200 || !strings.Contains(res.Body.String(), "test.gguf") {
						t.Error(route, res.Body.String())
					}
				}
			}
			if bad {
				if j.Status != "failed" || w.Code != 404 {
					t.Fatal("unverified file was published")
				}
			} else if j.Digest != hash || w.Body.String() != payload || w.Header().Get("X-Repo-Commit") != rev {
				t.Fatalf("%+v %s", j, w.Body.String())
			}
		})
	}
}
func TestBackends(t *testing.T) {
	s := testServer(t)
	s.strataToken = "upstream"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "" && auth != "Bearer upstream" {
			t.Error("client token was forwarded")
		}
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"demo"}]}`)
		case "/v1/chat/completions":
			if auth != "Bearer upstream" {
				t.Error("wrong backend")
			}
			data, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(data), `"model":"demo"`) || !strings.Contains(string(data), `"tools":[]`) {
				t.Error(string(data))
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: [DONE]\n\n")
		case "/api/chat":
			io.WriteString(w, "{}\n")
		case "/api/create":
			var in struct {
				Model string
				Files map[string]string
			}
			json.NewDecoder(r.Body).Decode(&in)
			if in.Model != "new" || in.Files["model.gguf"] != "sha256:abc" {
				t.Error(in)
			}
			io.WriteString(w, `{"status":"success"}`)
		case "/api/blobs/sha256:abc":
			if r.Method == "HEAD" {
				w.WriteHeader(404)
				return
			}
			data, _ := io.ReadAll(r.Body)
			if string(data) != payload {
				t.Error("incorrect blob")
			}
			w.WriteHeader(201)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer backend.Close()
	s.ollama = backend.URL
	s.strata = backend.URL
	if w := call(s, "/v1/models", "", "client"); !strings.Contains(w.Body.String(), "strata/demo") || !strings.Contains(w.Body.String(), `"id":"demo"`) {
		t.Error(w.Body.String())
	}
	if w := call(s, "/v1/chat/completions", `{"model":"strata/demo","tools":[],"stream":true}`, "client"); !w.Flushed || w.Body.String() != "data: [DONE]\n\n" {
		t.Error(w.Body.String())
	}
	if w := call(s, "/api/chat", "{}", "client"); !w.Flushed || w.Body.String() != "{}\n" {
		t.Error(w.Body.String())
	}
	if err := s.root.WriteFile("model.gguf", []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	j := &job{Name: "model.gguf", Path: "model.gguf", Model: "new", Digest: "abc", Size: int64(len(payload))}
	if err := s.importFile(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	j.Model = "demo"
	if err := s.importFile(t.Context(), j); err == nil {
		t.Error("accepted duplicate model name")
	}
}
