package api

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
)

const demoProjectBaseSlug = "demo_omniphys_moe"

var demoSeedMu sync.Mutex

// EnsureDemoProjectForUser seeds a per-user copy of the demo paper project
// once for each user in public mode so new users have a ready-to-explore example.
func EnsureDemoProjectForUser(username string) {
	if !auth.IsPublicMode() {
		return
	}
	u := strings.ToLower(strings.TrimSpace(username))
	if u == "" {
		return
	}
	demoSeedMu.Lock()
	defer demoSeedMu.Unlock()

	templateDir := filepath.Join(paths.WorkspaceRoot(), "demo_template", demoProjectBaseSlug)
	if st, err := os.Stat(templateDir); err != nil || !st.IsDir() {
		return
	}

	projectsDir := paths.ProjectsDir()
	_ = os.MkdirAll(projectsDir, 0o755)
	scopedSlug := auth.ScopedSlug(u, demoProjectBaseSlug)
	dstDir := filepath.Join(projectsDir, scopedSlug)
	markerPath := filepath.Join(projectsDir, ".demo_seeded_"+paths.SafeProjectName(u))
	if _, err := os.Stat(markerPath); err == nil {
		writeProjectOrigin(dstDir, "demo")
		return
	}

	if _, err := os.Stat(dstDir); err == nil {
		writeProjectOrigin(dstDir, "demo")
		_ = os.WriteFile(markerPath, []byte("ok\n"), 0o644)
		return
	}

	if err := copyDirRecursive(templateDir, dstDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return
	}
	rewriteDemoProjectSlug(filepath.Join(dstDir, "v3_blackboard.json"), scopedSlug)
	writeProjectOrigin(dstDir, "demo")
	_ = os.WriteFile(markerPath, []byte("ok\n"), 0o644)
}

func copyDirRecursive(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func rewriteDemoProjectSlug(bbPath, scopedSlug string) {
	raw, err := os.ReadFile(bbPath)
	if err != nil {
		return
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return
	}
	obj["project_slug"] = scopedSlug
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(bbPath, append(out, '\n'), 0o644)
}
