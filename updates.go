package main

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// A release is immutable once it has been shown in the UI or queued.
type release struct {
	Revision string `json:"revision"`
	Size     int64  `json:"size"`
	Expected string `json:"expected,omitempty"`
	BlobID   string `json:"blobId,omitempty"`
}

func (s *server) inspect(j *job) string {
	f, e := s.root.Open(j.Path)
	if e != nil {
		return "Cannot read the local file"
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return "Expected a regular file"
	}
	if isGGUF(j.Name) {
		if e = checkGGUF(f); e != nil {
			return "GGUF validation failed: " + e.Error()
		}
	}
	if info.Size() != j.Size {
		return "Local file size does not match the catalog"
	}
	return ""
}

func (s *server) requestCheck() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.checking {
		s.checking = true
		s.checkWake <- struct{}{}
	}
}
func (s *server) checkNow(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	s.requestCheck()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	output(w, map[string]bool{"checking": true})
}
func (s *server) checkLoop(ctx context.Context) {
	var tick <-chan time.Time
	if s.interval > 0 {
		t := time.NewTicker(s.interval)
		defer t.Stop()
		tick = t.C
		s.requestCheck()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			s.requestCheck()
		case <-s.checkWake:
			s.scan(ctx)
			s.mu.Lock()
			s.checking = false
			s.mu.Unlock()
		}
	}
}

// One Hub query per repository. Never hold the catalog lock across network
// access or GGUF parsing. Discard results for files changed during the scan.
func (s *server) scan(ctx context.Context) {
	groups := map[string][]job{}
	s.mu.Lock()
	for _, j := range s.jobs {
		if j.Status == "ready" && j.Digest != "" {
			groups[j.Repo] = append(groups[j.Repo], *j)
		}
	}
	s.mu.Unlock()
	for repo, group := range groups {
		if ctx.Err() != nil {
			return
		}
		m, err := s.list(ctx, repo, "")
		if ctx.Err() != nil {
			return
		}
		files := map[string]modelFile{}
		for _, f := range m.Files {
			files[f.Name] = f
		}
		for _, before := range group {
			if ctx.Err() != nil {
				return
			}
			blocked := s.inspect(&before)
			// Older catalogs did not store Git blob IDs for small, non-LFS files.
			if blocked == "" && before.BlobID == "" && before.Expected == "" && files[before.Name].BlobID != "" {
				if before.Revision == m.SHA {
					before.BlobID = files[before.Name].BlobID
				} else if f, e := s.root.Open(before.Path); e == nil {
					h := sha1.New()
					fmt.Fprintf(h, "blob %d\x00", before.Size)
					if _, e = io.CopyN(h, f, before.Size); e == nil {
						before.BlobID = fmt.Sprintf("%x", h.Sum(nil))
					}
					f.Close()
				}
			}
			next, problem := compare(before, m.SHA, files[before.Name], err)
			s.recordCheck(before, blocked, next, problem)
		}
	}
}

func compare(j job, revision string, file modelFile, err error) (*release, string) {
	if err != nil {
		return nil, err.Error()
	}
	if file.Name == "" {
		return nil, "File is no longer available on Hugging Face"
	}
	if revision == j.Revision {
		return nil, ""
	}
	candidate := &release{Revision: revision, Size: file.Size, BlobID: file.BlobID}
	if file.LFS != nil && file.LFS.SHA != "" {
		candidate.Expected = file.LFS.SHA
		if candidate.Expected == j.Digest {
			return nil, ""
		}
	} else {
		if file.BlobID == "" {
			return nil, "Hugging Face did not provide a verifiable file ID"
		}
		if j.BlobID == file.BlobID {
			return nil, ""
		}
	}
	return candidate, ""
}

func (s *server) recordCheck(before job, blocked string, next *release, problem string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var j *job
	for _, other := range s.jobs {
		if other.ID == before.ID {
			j = other
			continue
		}
		if next != nil && strings.EqualFold(other.Repo, before.Repo) && strings.EqualFold(other.Name, before.Name) &&
			(other.Revision == next.Revision || other.Next != nil && other.Next.Revision == next.Revision) {
			problem = "This revision is already in the library or queue"
			next = nil
		}
	}
	if j == nil || j.Status != "ready" || j.Revision != before.Revision {
		return
	}
	j.BlobID = before.BlobID
	j.Blocked = blocked
	j.Next = next
	j.CheckError = problem
	j.CheckedAt = time.Now().Unix()
	j.VerifiedAt = j.CheckedAt
	j.UpdateDone = 0
	if next != nil && j.AutoUpdate && blocked == "" {
		j.Status = "update-queued"
	}
	if err := s.save(); err != nil {
		j.Status = "ready"
		j.CheckError = "Could not save the check result: " + err.Error()
		return
	}
	if j.Status == "update-queued" {
		s.notify()
	}
}

func candidateFor(j job) (job, error) {
	n := j.Next
	if n == nil || !revisionPattern.MatchString(n.Revision) || n.Revision == j.Revision || n.Size <= 0 || n.Expected == "" && n.BlobID == "" {
		return job{}, errors.New("Invalid update")
	}
	suffix := "/" + path.Join(j.Repo, j.Revision, j.Name)
	folder, ok := strings.CutSuffix(j.Path, suffix)
	if !ok || !safePath(folder) {
		return job{}, errors.New("Unknown library path")
	}
	return job{ID: j.ID + "-" + n.Revision, Repo: j.Repo, Name: j.Name, Revision: n.Revision, Size: n.Size, Expected: n.Expected, BlobID: n.BlobID, Path: path.Join(folder, j.Repo, n.Revision, j.Name)}, nil
}

// Stage in a separate revision directory, commit the catalog, then retire the
// previous file. The active entry stays readable throughout a failed download.
func (s *server) replace(ctx context.Context, j *job, before job) {
	fresh, err := candidateFor(before)
	if err == nil {
		fresh.Digest, err = s.download(ctx, &fresh, j)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	j.Status = "ready"
	j.UpdateDone = 0
	if err != nil {
		j.Error = "Update failed: " + err.Error()
		if ctx.Err() == context.Canceled {
			j.Status = "update-queued"
			j.Error = ""
		}
	} else {
		fresh.ID = before.ID
		fresh.AutoUpdate = j.AutoUpdate
		fresh.Done = fresh.Size
		fresh.Status = "ready"
		fresh.VerifiedAt = time.Now().Unix()
		fresh.CheckedAt = before.CheckedAt
		*j = fresh
	}
	if e := s.save(); e != nil {
		if err == nil {
			before.Status = "ready"
			before.AutoUpdate = j.AutoUpdate
			*j = before
			if e := s.root.Remove(fresh.Path); e != nil {
				log.Printf("Could not remove the new file (%v)", e)
			}
		}
		j.Error = fmt.Sprintf("Could not save the update (%v)", e)
		return
	}
	if err == nil {
		if e := s.root.Remove(before.Path); e != nil && !errors.Is(e, os.ErrNotExist) {
			j.Error = "Update installed. Could not remove the previous file: " + e.Error()
			if e = s.save(); e != nil {
				log.Print(e)
			}
		}
	}
}
