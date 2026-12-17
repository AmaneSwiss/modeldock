package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const newRevision = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// Two F32 tensors separated by 28 bytes of alignment padding.
func fixture(value byte) string {
	var buf bytes.Buffer
	put := func(n any) {
		if err := binary.Write(&buf, binary.LittleEndian, n); err != nil {
			panic(err)
		}
	}
	buf.WriteString("GGUF")
	put(uint32(3))
	put(uint64(2))
	put(uint64(1))
	put(uint64(17))
	buf.WriteString("general.alignment")
	put(uint32(4))
	put(uint32(32))
	for i := range 2 {
		put(uint64(1))
		buf.WriteByte(byte('a' + i))
		put(uint32(1))
		put(uint64(1))
		put(uint32(0))
		put(uint64(i * 32))
	}
	for buf.Len()%32 != 0 {
		buf.WriteByte(0)
	}
	buf.WriteByte(value)
	buf.Write(make([]byte, 31))
	put(uint32(0))
	return buf.String()
}
func TestGGUF(t *testing.T) {
	s := testServer(t)
	bad := func(index int, v byte) string { b := []byte(payload); b[index] = v; return string(b) }
	pad := strings.Repeat("\x00", 28)
	for name, tc := range map[string]struct {
		data string
		good bool
	}{
		"unaligned end": {payload, true}, "full padding": {payload + pad, true}, "v2": {bad(4, 2), true},
		"header padding": {bad(126, 1), false}, "gap": {bad(140, 1), false},
		"overlap": {bad(115, 0), false}, "extra zeros": {payload + pad + "\x00", false},
		"nonzero padding": {payload + pad[1:] + "x", false}, "truncated": {payload[:len(payload)-2], false},
		"unknown type": {bad(78, 255), false}, "bad metadata": {bad(24, 250), false},
		"trailer": {payload + "extra", false}, "short": {payload[:10], false},
	} {
		t.Run(name, func(t *testing.T) {
			if e := s.root.WriteFile("sample.gguf", []byte(tc.data), 0600); e != nil {
				t.Fatal(e)
			}
			f, e := s.root.Open("sample.gguf")
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e = checkGGUF(f); (e == nil) != tc.good {
				t.Errorf("unexpected result %v", e)
			}
		})
	}
}
func digest(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }
func seed(t *testing.T, s *server) *job {
	t.Helper()
	j := &job{ID: "old", Name: "test.gguf", Repo: "org/demo", Revision: rev, Path: "library/org/demo/" + rev + "/test.gguf", Expected: digest(payload), Digest: digest(payload), Size: int64(len(payload)), Done: int64(len(payload)), Status: "ready"}
	if e := s.root.MkdirAll("library/org/demo/"+rev, 0700); e != nil {
		t.Fatal(e)
	}
	if e := s.root.WriteFile(j.Path, []byte(payload), 0600); e != nil {
		t.Fatal(e)
	}
	s.jobs = []*job{j}
	if e := s.save(); e != nil {
		t.Fatal(e)
	}
	return j
}
func TestUpdates(t *testing.T) {
	for _, tc := range []struct {
		name, body           string
		auto, bad, unchanged bool
	}{
		{"manual", fixture(2), false, false, false},
		{"automatic", fixture(3), true, false, false},
		{"trailing bytes", fixture(4) + "extra", true, true, false},
		{"readme only", payload, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			j := seed(t, s)
			oldPath := j.Path
			var queries, downloads atomic.Int32
			hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/models/org/demo":
					queries.Add(1)
					fmt.Fprintf(w, `{"sha":"%s","siblings":[{"rfilename":"test.gguf","size":%d,"lfs":{"sha256":"%s"}}]}`, newRevision, len(tc.body), digest(tc.body))
				case "/org/demo/resolve/" + newRevision + "/test.gguf":
					downloads.Add(1)
					if w := call(s, fileURL, "", "client"); w.Body.String() != payload {
						t.Error("previous version unavailable during download")
					}
					w.Write([]byte(tc.body))
				default:
					t.Errorf("unknown path %s", r.URL.Path)
				}
			}))
			defer hub.Close()
			s.hub = hub.URL
			if tc.auto {
				if w := call(s, "/manage/jobs/old/auto", `{"enabled":true}`, "admin"); w.Code != 200 {
					t.Fatal(w.Body)
				}
				if e := s.load(); e != nil {
					t.Fatal(e)
				}
				j = s.jobs[0]
				if !j.AutoUpdate {
					t.Fatal("preference not saved")
				}
			}
			if w := call(s, "/manage/check", "{}", "client"); w.Code != 401 {
				t.Fatal("permissions")
			}
			if w := call(s, "/manage/check", "{}", "admin"); w.Code != 202 {
				t.Fatal(w.Body)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { s.checkLoop(ctx); close(done) }()
			waitFor(t, s, func() bool { return !s.checking })
			cancel()
			<-done
			if queries.Load() != 1 || downloads.Load() != 0 {
				t.Fatal("unexpected requests")
			}
			if tc.unchanged {
				if j.Next != nil || j.Status != "ready" {
					t.Fatal("unchanged file queued")
				}
				return
			}
			if !tc.auto {
				if j.Next == nil || j.Status != "ready" {
					t.Fatal("incorrect manual update state")
				}
				if w := call(s, "/manage/jobs/old/update", "{}", "admin"); w.Code != 200 {
					t.Fatal(w.Body)
				}
			}
			if j.Status != "update-queued" {
				t.Fatal("missing update")
			}
			ctx, cancel = context.WithCancel(t.Context())
			done = make(chan struct{})
			go func() { s.worker(ctx); close(done) }()
			waitFor(t, s, func() bool { return j.Status == "ready" })
			cancel()
			<-done
			if e := s.load(); e != nil {
				t.Fatal(e)
			}
			j = s.jobs[0]
			w := call(s, fileURL, "", "client")
			if downloads.Load() != 1 {
				t.Fatal("download count")
			}
			if tc.bad {
				if j.Error == "" || j.Revision != rev || w.Body.String() != payload {
					t.Fatalf("failed update: %+v", j)
				}
			} else {
				if j.Revision != newRevision || j.Next != nil || w.Body.String() != tc.body {
					t.Fatalf("update: %+v", j)
				}
				if _, e := s.root.Stat(oldPath); !os.IsNotExist(e) {
					t.Error("old file retained")
				}
			}
		})
	}
}
func waitFor(t *testing.T, s *server, predicate func() bool) {
	t.Helper()
	for i := 0; i < 3000; i++ {
		s.mu.Lock()
		ok := predicate()
		s.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timeout")
}
func TestExistingGGUF(t *testing.T) {
	s := testServer(t)
	j := seed(t, s)
	if e := s.root.WriteFile(j.Path, []byte(payload+"x"), 0600); e != nil {
		t.Fatal(e)
	}
	if w := call(s, fileURL, "", "client"); w.Code != 409 {
		t.Fatal("unexpectedly served changed file")
	}
	if e := s.load(); e != nil {
		t.Fatal(e)
	}
	if s.jobs[0].Blocked != "" {
		t.Fatal("load inspected files synchronously")
	}
	s.verify(t.Context())
	if s.jobs[0].Blocked == "" || call(s, fileURL, "", "client").Code != 404 || strings.Contains(call(s, "/api/models", "", "client").Body.String(), "demo") {
		t.Fatal("invalid GGUF in library")
	}
}

func TestAutomaticScheduleAndMixedRevisions(t *testing.T) {
	s := testServer(t)
	first := seed(t, s)
	second := *first
	second.Name = "another.gguf"
	second.ID = "other"
	second.Path = strings.Replace(first.Path, "test.gguf", second.Name, 1)
	if err := s.root.WriteFile(second.Path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	s.jobs = append(s.jobs, &second)
	var calls atomic.Int32
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"sha":"%s","siblings":[{"rfilename":"test.gguf","size":%d,"lfs":{"sha256":"%s"}},{"rfilename":"another.gguf","size":%d,"lfs":{"sha256":"%s"}}]}`, newRevision, len(payload), digest(fixture(2)), len(payload), digest(payload))
	}))
	defer hub.Close()
	s.hub = hub.URL
	s.interval = 25 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { s.checkLoop(ctx); close(done) }()
	waitFor(t, s, func() bool { return first.Next != nil && !s.checking })
	cancel()
	<-done
	if calls.Load() < 2 || second.Next != nil || first.CheckError != "" || second.CheckError != "" {
		t.Fatal("schedule did not recover")
	}
	first.Revision = newRevision
	if w := call(s, "/api/models/org/demo", "", "client"); !strings.Contains(w.Body.String(), "test.gguf") || !strings.Contains(w.Body.String(), "another.gguf") {
		t.Fatal(w.Body)
	}
	if w := call(s, "/api/models/org/demo/revision/"+rev, "", "client"); strings.Contains(w.Body.String(), "test.gguf") {
		t.Fatal(w.Body)
	}
	if w := call(s, fileURL, "", "client"); w.Header().Get("X-Repo-Commit") != newRevision {
		t.Fatal(w.Body)
	}
}
func TestNonLFSAndMissingFiles(t *testing.T) {
	j := job{Revision: rev, BlobID: "original"}
	f := modelFile{Name: "config.json", BlobID: "original", Size: 12}
	if n, p := compare(j, newRevision, f, nil); n != nil || p != "" {
		t.Fatal("unchanged Git content")
	}
	f.BlobID = "changed"
	if n, p := compare(j, newRevision, f, nil); n == nil || p != "" {
		t.Fatal("Git change missed")
	}
	if n, p := compare(j, newRevision, modelFile{}, nil); n != nil || p == "" {
		t.Fatal("missing file")
	}
}
