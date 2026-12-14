package main

import (
	"net/http"
	"sort"
	"strings"
)

// Individual files can track main independently. Pinned requests remain revision-specific.
type snapshot struct {
	ID       string           `json:"id"`
	ModelID  string           `json:"modelId"`
	Revision string           `json:"sha"`
	Files    []map[string]any `json:"siblings"`
}

func (s *server) localModels(w http.ResponseWriter, r *http.Request) {
	repo := r.PathValue("owner") + "/" + r.PathValue("repo")
	rev := r.PathValue("revision")
	search := strings.ToLower(r.URL.Query().Get("search"))
	results := map[string]*snapshot{}
	s.mu.Lock()
	// Match serveFile: the last available entry per filename wins on main.
	seen := map[string]bool{}
	for i := len(s.jobs) - 1; i >= 0; i-- {
		j := s.jobs[i]
		key := j.Repo + "/" + j.Name
		if seen[key] || j.Blocked != "" || j.Digest == "" || (repo != "/" && j.Repo != repo) || (rev != "" && rev != "main" && rev != j.Revision) || !strings.Contains(strings.ToLower(j.Repo), search) {
			continue
		}
		seen[key] = true
		entry := results[j.Repo]
		if entry == nil {
			entry = &snapshot{ID: j.Repo, ModelID: j.Repo, Revision: j.Revision}
			results[j.Repo] = entry
		} else if entry.Revision != j.Revision {
			entry.Revision = "main"
		}
		entry.Files = append(entry.Files, map[string]any{"rfilename": j.Name, "size": j.Size, "revision": j.Revision})
	}
	s.mu.Unlock()
	if repo != "/" {
		if results[repo] == nil {
			fail(w, 404, "Repository or revision is not available locally")
			return
		}
		output(w, results[repo])
		return
	}
	items := make([]*snapshot, 0, len(results))
	for _, item := range results {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	output(w, items)
}
