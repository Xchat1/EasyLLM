package openai

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CachedCodexModel describes a model in the local Codex model catalog.
type CachedCodexModel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// LocalCodexModels reads only Codex's model catalog; it never reads auth files
// or sends a network request. The catalog may be stale or account-specific.
func LocalCodexModels() []CachedCodexModel {
	dir := strings.TrimSpace(os.Getenv("CODEX_HOME"))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		dir = filepath.Join(home, ".codex")
	}
	f, err := os.Open(filepath.Join(dir, "models_cache.json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var catalog struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&catalog) != nil {
		return nil
	}
	result := make([]CachedCodexModel, 0, len(catalog.Models))
	seen := make(map[string]bool)
	for _, model := range catalog.Models {
		id := strings.TrimSpace(model.Slug)
		if id == "" || seen[id] || (model.Visibility != "" && model.Visibility != "list") {
			continue
		}
		seen[id] = true
		label := strings.TrimSpace(model.DisplayName)
		if label == "" {
			label = id
		}
		result = append(result, CachedCodexModel{ID: id, Label: label})
	}
	return result
}
