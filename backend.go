package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

var backendClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s *server) backend(ctx context.Context, strata bool, method, route string, body io.Reader, size int64) (*http.Response, error) {
	base := s.ollama
	if strata {
		base = s.strata
	}
	if base == "" {
		return nil, errors.New("Backend is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+route, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if size > 0 {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if strata && s.strataToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.strataToken)
	}
	resp, err := backendClient.Do(req)
	if err != nil {
		return nil, errors.New("Backend is unreachable or timed out")
	}
	return resp, nil
}

type inventory struct {
	Data []map[string]any `json:"data"`
}

func (s *server) inventory(ctx context.Context, strata bool) (inventory, error) {
	var out inventory
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := s.backend(ctx, strata, "GET", "/v1/models", nil, 0)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return out, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil || out.Data == nil {
		return out, errors.New("Invalid model list")
	}
	return out, nil
}
func (s *server) models(w http.ResponseWriter, r *http.Request) {
	type result struct {
		name string
		list inventory
		err  error
	}
	results := make(chan result, 2)
	n := 0
	for name, base := range map[string]string{"ollama": s.ollama, "strata": s.strata} {
		if base == "" {
			continue
		}
		n++
		go func() { list, err := s.inventory(r.Context(), name == "strata"); results <- result{name, list, err} }()
	}
	models := []map[string]any{}
	failures := 0
	for range n {
		res := <-results
		if res.err != nil {
			w.Header().Set("X-ModelDock-"+res.name, "error")
			failures++
			continue
		}
		w.Header().Set("X-ModelDock-"+res.name, "ok")
		for _, model := range res.list.Data {
			id, _ := model["id"].(string)
			if id == "" {
				continue
			}
			if res.name == "strata" {
				model["id"] = "strata/" + id
			}
			models = append(models, model)
		}
	}
	if n != 0 && failures == n {
		fail(w, 502, "No inference server responded. Check the backend URLs and API keys.")
		return
	}
	output(w, map[string]any{"object": "list", "data": models})
}
func (s *server) proxy(w http.ResponseWriter, r *http.Request) {
	var body io.Reader
	strata := false
	if r.Method == "POST" {
		buf, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err != nil {
			fail(w, 413, "Request exceeds the 32 MiB limit")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			var fields map[string]json.RawMessage
			var model string
			if json.Unmarshal(buf, &fields) != nil || json.Unmarshal(fields["model"], &model) != nil || model == "" {
				fail(w, 400, "Missing model field")
				return
			}
			if id, ok := strings.CutPrefix(model, "strata/"); ok {
				strata = true
				fields["model"], _ = json.Marshal(id)
				buf, _ = json.Marshal(fields)
			}
		}
		body = bytes.NewReader(buf)
	}
	resp, err := s.backend(r.Context(), strata, r.Method, r.URL.Path, body, 0)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(resp.StatusCode)
	buf := make([]byte, 32*1024)
	for {
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, err = w.Write(buf[:n]); err != nil {
				return
			}
			if err = http.NewResponseController(w).Flush(); err != nil {
				return
			}
		}
		if e != nil {
			return
		}
	}
}

func (s *server) importFile(ctx context.Context, j *job) error {
	if problem := s.inspect(j); problem != "" {
		return errors.New(problem)
	}
	models, err := s.inventory(ctx, false)
	if err != nil {
		return err
	}
	for _, m := range models.Data {
		if m["id"] == j.Model || m["id"] == j.Model+":latest" {
			return errors.New("This name is already in use in Ollama. Choose another name.")
		}
	}
	digest := "sha256:" + j.Digest
	route := "/api/blobs/" + digest
	head, err := s.backend(ctx, false, "HEAD", route, nil, 0)
	if err != nil {
		return err
	}
	head.Body.Close()
	if head.StatusCode == 404 {
		file, err := s.root.Open(j.Path)
		if err != nil {
			return err
		}
		defer file.Close()
		upload, err := s.backend(ctx, false, "POST", route, file, j.Size)
		if err != nil {
			return err
		}
		upload.Body.Close()
		if upload.StatusCode/100 != 2 {
			return fmt.Errorf("Ollama upload returned HTTP %d", upload.StatusCode)
		}
	} else if head.StatusCode != 200 {
		return fmt.Errorf("Ollama blob lookup returned HTTP %d", head.StatusCode)
	}
	payload, _ := json.Marshal(map[string]any{"model": j.Model, "files": map[string]string{path.Base(j.Name): digest}, "stream": false})
	resp, err := s.backend(ctx, false, "POST", "/api/create", bytes.NewReader(payload), 0)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result struct{ Status, Error string }
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result)
	if result.Error != "" {
		return errors.New(result.Error)
	}
	if resp.StatusCode/100 != 2 || result.Status != "success" {
		return fmt.Errorf("Ollama import failed (HTTP %d)", resp.StatusCode)
	}
	return nil
}
