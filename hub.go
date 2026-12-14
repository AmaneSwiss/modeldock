package main

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

var repoPattern = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,95}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,95}$")
var revisionPattern = regexp.MustCompile("^[a-f0-9]{40}$")
var partPattern = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_ .+@()-]{0,199}$")

func safePath(name string) bool {
	if len(name) > 800 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !partPattern.MatchString(part) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

type modelFile struct {
	Name   string `json:"rfilename"`
	BlobID string `json:"blobId"`
	Size   int64  `json:"size"`
	LFS    *struct {
		SHA string `json:"sha256"`
	} `json:"lfs,omitempty"`
}
type manifest struct {
	SHA   string      `json:"sha"`
	Files []modelFile `json:"siblings"`
}

var hubClient = &http.Client{
	Transport: func() *http.Transport {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = 60 * time.Second
		return t
	}(),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || req.URL.Scheme != "https" {
			return errors.New("Invalid redirect")
		}
		if req.URL.Host != via[0].URL.Host {
			req.Header.Del("Authorization")
		}
		return nil
	},
}

func (s *server) get(ctx context.Context, endpoint string, offset int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.hub+endpoint, nil)
	if err != nil {
		return nil, err
	}
	if s.hfToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.hfToken)
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := hubClient.Do(req)
	if err != nil {
		return nil, errors.New("Hugging Face is unreachable or timed out")
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		resp.Body.Close()
		return nil, fmt.Errorf("Hugging Face returned HTTP %d. Check the model ID, access permissions and HF_ACCESS_TOKEN.", resp.StatusCode)
	}
	return resp, nil
}
func (s *server) metadata(ctx context.Context, endpoint string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	resp, err := s.get(ctx, endpoint, 0)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}
func (s *server) search(w http.ResponseWriter, r *http.Request) {
	q := url.Values{"limit": {"30"}, "sort": {"downloads"}, "search": {strings.TrimSpace(r.URL.Query().Get("q"))}}
	if r.URL.Query().Get("gguf") == "1" {
		q.Set("filter", "gguf")
	}
	var out []struct {
		ID        string `json:"id"`
		Downloads int64  `json:"downloads"`
		Likes     int    `json:"likes"`
	}
	if err := s.metadata(r.Context(), "/api/models?"+q.Encode(), &out); err != nil {
		fail(w, 502, err.Error())
		return
	}
	output(w, out)
}
func (s *server) list(ctx context.Context, repo, rev string) (manifest, error) {
	var m manifest
	if !repoPattern.MatchString(repo) || (rev != "" && !revisionPattern.MatchString(rev)) {
		return m, errors.New("Invalid repository or revision")
	}
	endpoint := "/api/models/" + repo
	if rev != "" {
		endpoint += "/revision/" + rev
	}
	if err := s.metadata(ctx, endpoint+"?blobs=true", &m); err != nil {
		return m, err
	}
	if !revisionPattern.MatchString(m.SHA) || rev != "" && rev != m.SHA {
		return m, errors.New("Could not verify the revision")
	}
	files := make([]modelFile, 0, len(m.Files))
	for _, f := range m.Files {
		if safePath(f.Name) && f.Size > 0 {
			files = append(files, f)
		}
	}
	m.Files = files
	return m, nil
}
func (s *server) files(w http.ResponseWriter, r *http.Request) {
	m, err := s.list(r.Context(), r.URL.Query().Get("repo"), "")
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	output(w, m)
}
func (s *server) serveFile(w http.ResponseWriter, r *http.Request) {
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	rev, name := r.PathValue("revision"), r.PathValue("file")
	s.mu.Lock()
	var found *job
	if rev == "main" {
		for i := len(s.jobs) - 1; i >= 0; i-- {
			j := s.jobs[i]
			if j.Repo == repo && j.Name == name && j.Digest != "" && j.Blocked == "" {
				rev = j.Revision
				break
			}
		}
	}
	for _, j := range s.jobs {
		if j.Repo == repo && j.Name == name && j.Revision == rev && j.Digest != "" && j.Blocked == "" {
			found = j
		}
	}
	if found == nil {
		s.mu.Unlock()
		fail(w, 404, "File is not available locally")
		return
	}
	f, err := s.root.Open(found.Path)
	digest, commit, expected := found.Digest, found.Revision, found.Size
	s.mu.Unlock()
	if err != nil {
		fail(w, 404, "File is missing from storage")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != expected || isGGUF(name) && checkGGUF(f) != nil {
		fail(w, 409, "Local file validation failed")
		return
	}
	w.Header().Set("ETag", fmt.Sprintf("%q", digest))
	w.Header().Set("X-Repo-Commit", commit)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
	http.ServeContent(w, r, path.Base(name), info.ModTime(), f)
}

func (s *server) download(ctx context.Context, j, owner *job) (string, error) {
	if err := s.root.MkdirAll(path.Dir(j.Path), 0700); err != nil {
		return "", err
	}
	tmp := ".partial/" + j.ID
	f, err := s.root.OpenFile(tmp, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	offset := info.Size()
	if offset > j.Size {
		return "", errors.New("Partial file exceeds the expected size")
	}
	h := sha256.New()
	// Git blob identifiers are used only for files outside Git LFS.
	git := sha1.New()
	writer := io.Writer(h)
	if j.Expected == "" && j.BlobID != "" {
		writer = io.MultiWriter(h, git)
	}
	initHash := func() {
		h.Reset()
		git.Reset()
		fmt.Fprintf(git, "blob %d\x00", j.Size)
	}
	initHash()
	for remaining := offset; remaining > 0; {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		n, err := io.CopyN(writer, f, min(remaining, 4<<20))
		if err != nil {
			return "", err
		}
		remaining -= n
	}
	s.progress(owner, offset)
	if offset < j.Size {
		u := url.URL{Path: "/" + j.Repo + "/resolve/" + j.Revision + "/" + j.Name}
		resp, err := s.get(ctx, u.EscapedPath(), offset)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode == 200 && offset != 0 {
			if err = f.Truncate(0); err != nil {
				return "", err
			}
			if _, err = f.Seek(0, 0); err != nil {
				return "", err
			}
			offset = 0
			initHash()
		}
		if resp.StatusCode == 206 && resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, j.Size-1, j.Size) {
			return "", errors.New("Unexpected download range")
		}
		if resp.ContentLength >= 0 && resp.ContentLength != j.Size-offset {
			return "", errors.New("File size differs from the expected size")
		}
		reader := io.LimitReader(resp.Body, j.Size-offset)
		buf := make([]byte, 256*1024)
		for offset < j.Size {
			n, e := reader.Read(buf)
			if n > 0 {
				if _, err = f.Write(buf[:n]); err != nil {
					return "", err
				}
				writer.Write(buf[:n])
				offset += int64(n)
				s.progress(owner, offset)
			}
			if e != nil && offset < j.Size {
				return "", errors.New("Download interrupted. Retry to resume.")
			}
		}
		if resp.ContentLength < 0 {
			if _, e := io.ReadFull(resp.Body, buf[:1]); e != io.EOF {
				if err = f.Truncate(0); err != nil {
					return "", err
				}
				s.progress(owner, 0)
				return "", errors.New("Unexpected data or transfer error at the end of the file")
			}
		}
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if j.Expected != "" && digest != j.Expected {
		if err = f.Truncate(0); err != nil {
			return "", err
		}
		s.progress(owner, 0)
		return "", errors.New("SHA-256 mismatch. Download the file again.")
	}
	if j.Expected == "" && j.BlobID != "" && hex.EncodeToString(git.Sum(nil)) != j.BlobID {
		if err = f.Truncate(0); err != nil {
			return "", err
		}
		s.progress(owner, 0)
		return "", errors.New("Git blob ID mismatch")
	}
	if isGGUF(j.Name) {
		if err = checkGGUF(f); err != nil {
			if truncateErr := f.Truncate(0); truncateErr != nil {
				return "", truncateErr
			}
			s.progress(owner, 0)
			return "", fmt.Errorf("GGUF validation failed: %w", err)
		}
	}
	if err = f.Sync(); err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	if _, err = s.root.Stat(j.Path); err == nil {
		return "", errors.New("Destination file already exists")
	}
	if err = s.root.Rename(tmp, j.Path); err != nil {
		return "", err
	}
	return digest, nil
}
