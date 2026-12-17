package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

type job struct {
	ID         string   `json:"id"`
	Repo       string   `json:"repo"`
	Revision   string   `json:"revision"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Size       int64    `json:"size"`
	Done       int64    `json:"done"`
	Expected   string   `json:"expected,omitempty"`
	Digest     string   `json:"digest,omitempty"`
	Status     string   `json:"status"`
	Error      string   `json:"error,omitempty"`
	Model      string   `json:"model,omitempty"`
	BlobID     string   `json:"blobId,omitempty"`
	AutoUpdate bool     `json:"autoUpdate"`
	Next       *release `json:"next,omitempty"`
	CheckedAt  int64    `json:"checkedAt,omitempty"`
	VerifiedAt int64    `json:"verifiedAt,omitempty"`
	Blocked    string   `json:"blocked,omitempty"`
	CheckError string   `json:"checkError,omitempty"`
	UpdateDone int64    `json:"updateDone,omitempty"`
	cancel     context.CancelFunc
}

func (s *server) load() error {
	s.wake = make(chan struct{}, 1)
	s.checkWake = make(chan struct{}, 1)
	if err := s.root.MkdirAll(".partial", 0700); err != nil {
		return err
	}
	data, err := s.root.ReadFile(".modeldock.json")
	if errors.Is(err, os.ErrNotExist) {
		s.jobs = []*job{}
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &s.jobs); err != nil {
		return err
	}
	for _, j := range s.jobs {
		if j.Status == "downloading" {
			j.Status = "queued"
		}
		if j.Status == "importing" || j.Status == "import-queued" {
			j.Status = "ready"
			j.Error = "Import interrupted. Start the import again."
		}
		if j.Status == "updating" {
			j.Status = "update-queued"
		}
	}
	return nil
}

// verify inspects local files in the background so startup does not wait for
// large libraries. Results are written back as each file completes.
func (s *server) verify(ctx context.Context) {
	s.mu.Lock()
	jobs := make([]job, 0, len(s.jobs))
	for _, j := range s.jobs {
		if j.Digest != "" {
			jobs = append(jobs, *j)
		}
	}
	s.mu.Unlock()
	dirty := false
	lastSave := time.Now()
	for i, before := range jobs {
		if ctx.Err() != nil {
			break
		}
		blocked := s.inspect(&before)
		s.mu.Lock()
		for _, j := range s.jobs {
			if j.ID == before.ID && j.Revision == before.Revision && j.Path == before.Path && j.Digest == before.Digest {
				j.Blocked = blocked
				j.VerifiedAt = time.Now().Unix()
				if blocked != "" && j.Status == "update-queued" {
					j.Status = "ready"
				}
				dirty = true
				break
			}
		}
		if dirty && (i%100 == 99 || time.Since(lastSave) >= 5*time.Second) {
			if err := s.save(); err != nil {
				log.Printf("Could not save the catalog (%v)", err)
			} else {
				dirty = false
			}
			lastSave = time.Now()
		}
		s.mu.Unlock()
	}
	if dirty {
		s.mu.Lock()
		if err := s.save(); err != nil {
			log.Printf("Could not save the catalog (%v)", err)
		}
		s.mu.Unlock()
	}
}

// All changes to the catalog are serialized by mu.
func (s *server) save() error {
	data, err := json.MarshalIndent(s.jobs, "", "  ")
	if err != nil {
		return err
	}
	if err = s.root.WriteFile(".modeldock.tmp", data, 0600); err != nil {
		return err
	}
	return s.root.Rename(".modeldock.tmp", ".modeldock.json")
}
func (s *server) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *server) progress(j *job, n int64) {
	s.mu.Lock()
	if j.Status == "updating" {
		j.UpdateDone = n
	} else {
		j.Done = n
	}
	s.mu.Unlock()
}
func (s *server) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	jobs := make([]job, 0, len(s.jobs))
	for _, j := range s.jobs {
		jobs = append(jobs, *j)
	}
	checking := s.checking
	s.mu.Unlock()
	output(w, map[string]any{"checking": checking, "intervalSeconds": s.interval.Seconds(), "jobs": jobs, "root": s.root.Name(), "ollama": s.ollama != "", "strata": s.strata != "", "protected": !s.public && s.key != ""})
}
func (s *server) enqueue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Repo, Revision, Folder string
		Files                  []string
		AutoUpdate             bool
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Folder == "" {
		in.Folder = "library"
	}
	if !safePath(in.Folder) || len(in.Files) == 0 || len(in.Files) > 500 || !revisionPattern.MatchString(in.Revision) {
		fail(w, 400, "Invalid destination folder, revision or selection. Select 1–500 files.")
		return
	}
	m, err := s.list(r.Context(), in.Repo, in.Revision)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	available := map[string]modelFile{}
	for _, f := range m.Files {
		available[f.Name] = f
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, j := range s.jobs {
		seen[strings.ToLower(j.Repo+"/"+j.Revision+"/"+j.Name)] = true
		if j.Next != nil {
			seen[strings.ToLower(j.Repo+"/"+j.Next.Revision+"/"+j.Name)] = true
		}
	}
	var added []*job
	for _, name := range in.Files {
		f, ok := available[name]
		if !ok {
			fail(w, 400, "File not found in the repository")
			return
		}
		file := path.Join(in.Repo, m.SHA, name)
		id := strings.ToLower(file)
		if seen[id] {
			continue
		}
		seen[id] = true
		j := &job{ID: rand.Text(), Repo: in.Repo, Revision: m.SHA, Name: name, AutoUpdate: in.AutoUpdate, BlobID: f.BlobID, Size: f.Size, Path: path.Join(in.Folder, file), Status: "queued"}
		if f.LFS != nil {
			j.Expected = f.LFS.SHA
		}
		added = append(added, j)
	}
	if len(added) == 0 {
		fail(w, 409, "Selected files are already in the library or queue")
		return
	}
	old := s.jobs
	s.jobs = append(s.jobs, added...)
	if err = s.save(); err != nil {
		s.jobs = old
		fail(w, 500, err.Error())
		return
	}
	s.notify()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(202)
	output(w, added)
}

var modelPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,90}$")
var splitPattern = regexp.MustCompile("(?i)-[0-9]{5}-of-[0-9]{5}\\.gguf$")

func (s *server) change(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model   string
		Enabled *bool
	}
	if !decode(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.ID != r.PathValue("id") {
			continue
		}
		old := *j
		switch r.PathValue("action") {
		case "auto":
			if in.Enabled == nil {
				fail(w, 400, "Missing enabled field")
				return
			}
			j.AutoUpdate = *in.Enabled
			if j.AutoUpdate && j.Next != nil && j.Status == "ready" && j.Blocked == "" && j.CheckError == "" {
				j.Status = "update-queued"
			}
			if !j.AutoUpdate && j.Status == "update-queued" {
				j.Status = "ready"
			}
		case "update":
			if j.Next == nil || j.Status != "ready" || j.CheckError != "" || j.Blocked != "" {
				fail(w, 409, "No update available. Check for updates first.")
				return
			}
			j.Status = "update-queued"
		case "pause":
			if j.Status == "downloading" {
				j.cancel()
				output(w, j)
				return
			}
			if j.Status != "queued" {
				fail(w, 409, "Download is not active")
				return
			}
			j.Status = "paused"
		case "retry":
			if j.Status != "failed" && j.Status != "paused" {
				fail(w, 409, "Only paused or failed downloads can be resumed")
				return
			}
			j.Status = "queued"
			j.Error = ""
		case "import":
			if j.Status != "ready" || j.Blocked != "" || s.ollama == "" || !strings.HasSuffix(strings.ToLower(j.Name), ".gguf") || splitPattern.MatchString(j.Name) || !modelPattern.MatchString(in.Model) {
				fail(w, 400, "Select one complete GGUF file and enter a valid Ollama model name")
				return
			}
			j.Status = "import-queued"
			j.Model = in.Model
			j.Error = ""
		default:
			fail(w, 404, "Unknown action")
			return
		}
		if err := s.save(); err != nil {
			*j = old
			fail(w, 500, err.Error())
			return
		}
		s.notify()
		output(w, j)
		return
	}
	fail(w, 404, "Job not found")
}
func (s *server) worker(ctx context.Context) {
	for ctx.Err() == nil {
		s.mu.Lock()
		var j *job
		for _, candidate := range s.jobs {
			if candidate.Status == "queued" || candidate.Status == "import-queued" || candidate.Status == "update-queued" {
				j = candidate
				break
			}
		}
		if j == nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		task, cancel := context.WithTimeout(ctx, 24*time.Hour)
		if j.Status == "update-queued" {
			j.Status = "updating"
			current := *j
			s.mu.Unlock()
			s.replace(task, j, current)
			cancel()
			continue
		}
		importing := j.Status == "import-queued"
		j.Status = "downloading"
		j.cancel = cancel
		if importing {
			j.Status = "importing"
		}
		s.mu.Unlock()
		var digest string
		var err error
		if importing {
			err = s.importFile(task, j)
		} else {
			digest, err = s.download(task, j, j)
		}
		s.mu.Lock()
		j.cancel = nil
		j.Status = "ready"
		if err != nil {
			j.Error = err.Error()
			if !importing {
				j.Status = "failed"
				if ctx.Err() != nil {
					j.Status = "queued"
					j.Error = ""
				} else if task.Err() == context.Canceled {
					j.Status = "paused"
					j.Error = ""
				}
			}
		} else if !importing {
			j.Digest = digest
			j.VerifiedAt = time.Now().Unix()
		}
		cancel()
		if err := s.save(); err != nil {
			log.Printf("Could not save the catalog (%v)", err)
		}
		s.mu.Unlock()
	}
}
