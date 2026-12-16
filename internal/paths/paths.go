package paths

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const DefaultProjectName = "default"

var safeProjectRe = regexp.MustCompile(`[^A-Za-z0-9_.\-\p{Han}]+`)

// WorkspaceRoot resolves the ThesisLoom workspace directory containing projects/ and inputs/.
func WorkspaceRoot() string {
	if envRoot := strings.TrimSpace(os.Getenv("THESISLOOM_WORKSPACE_ROOT")); envRoot != "" {
		if abs, err := filepath.Abs(envRoot); err == nil {
			return abs
		}
		return envRoot
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if hasWorkspaceMarkers(exeDir) {
			return exeDir
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		cur := cwd
		for i := 0; i < 4; i++ {
			if hasWorkspaceMarkers(cur) {
				return cur
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
		return cwd
	}
	return "."
}

func hasWorkspaceMarkers(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return true
	}
	if st, err := os.Stat(filepath.Join(dir, "projects")); err == nil && st.IsDir() {
		return true
	}
	if st, err := os.Stat(filepath.Join(dir, "inputs")); err == nil && st.IsDir() {
		return true
	}
	return false
}

func ProjectsDir() string {
	return filepath.Join(WorkspaceRoot(), "projects")
}

func ActiveProjectFile() string {
	return filepath.Join(ProjectsDir(), ".active_project.json")
}

func SafeProjectName(name string) string {
	cleaned := safeProjectRe.ReplaceAllString(strings.TrimSpace(name), "_")
	cleaned = strings.Trim(cleaned, "._")
	if cleaned == "" {
		return DefaultProjectName
	}
	return cleaned
}

type activeProjectMeta struct {
	Name     string `json:"name"`
	RootPath string `json:"root_path,omitempty"`
	Root     string `json:"root,omitempty"`
}

func readActiveProjectMeta() (string, string) {
	raw, err := os.ReadFile(ActiveProjectFile())
	if err != nil {
		return DefaultProjectName, ""
	}
	raw = stripUTF8BOM(raw)
	var meta activeProjectMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return DefaultProjectName, ""
	}
	rootPath := strings.TrimSpace(meta.RootPath)
	if rootPath == "" {
		rootPath = strings.TrimSpace(meta.Root)
	}
	return SafeProjectName(meta.Name), rootPath
}

func resolveProjectRoot(name, rootPath string) string {
	raw := strings.TrimSpace(rootPath)
	if raw != "" {
		if strings.HasPrefix(raw, "~") {
			if home, err := os.UserHomeDir(); err == nil {
				raw = filepath.Join(home, strings.TrimPrefix(raw, "~"))
			}
		}
		if !filepath.IsAbs(raw) {
			if abs, err := filepath.Abs(filepath.Join(WorkspaceRoot(), raw)); err == nil {
				return abs
			}
		}
		if abs, err := filepath.Abs(raw); err == nil {
			return abs
		}
		return raw
	}
	if abs, err := filepath.Abs(filepath.Join(ProjectsDir(), SafeProjectName(name))); err == nil {
		return abs
	}
	return filepath.Join(ProjectsDir(), SafeProjectName(name))
}

func ListProjects() []string {
	pdir := ProjectsDir()
	_ = os.MkdirAll(pdir, 0o755)
	entries, err := os.ReadDir(pdir)
	names := make([]string, 0)
	if err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
				continue
			}
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	active := GetActiveProjectName()
	contains := func(list []string, target string) bool {
		for _, item := range list {
			if item == target {
				return true
			}
		}
		return false
	}
	if active != "" && !contains(names, active) {
		names = append([]string{active}, names...)
	}
	if !contains(names, DefaultProjectName) {
		names = append([]string{DefaultProjectName}, names...)
	}
	return names
}

func GetActiveProjectName() string {
	name, _ := readActiveProjectMeta()
	return SafeProjectName(name)
}

func SetActiveProject(name, rootPath string) (string, error) {
	_ = os.MkdirAll(ProjectsDir(), 0o755)
	safeName := SafeProjectName(name)
	resolvedRoot := resolveProjectRoot(safeName, rootPath)
	payload := map[string]string{"name": safeName}
	if strings.TrimSpace(rootPath) != "" {
		payload["root_path"] = resolvedRoot
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(ActiveProjectFile(), append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	EnsureProjectStructure(resolvedRoot)
	return safeName, nil
}

func GetActiveProjectRoot() string {
	_ = os.MkdirAll(ProjectsDir(), 0o755)
	name, rootPath := readActiveProjectMeta()
	root := resolveProjectRoot(SafeProjectName(name), rootPath)
	EnsureProjectStructure(root)
	return root
}

func ProjectPath(parts ...string) string {
	root := GetActiveProjectRoot()
	if len(parts) == 0 {
		return root
	}
	all := append([]string{root}, parts...)
	joined := filepath.Join(all...)
	if abs, err := filepath.Abs(joined); err == nil {
		return abs
	}
	return joined
}

func AbsolutePathInProject(relPath string) string {
	rel := strings.TrimSpace(strings.ReplaceAll(relPath, "\\", "/"))
	parts := make([]string, 0)
	for _, p := range strings.Split(rel, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return ProjectPath(parts...)
}

func RelativeToProject(absPath string) string {
	root := GetActiveProjectRoot()
	absTarget, err1 := filepath.Abs(absPath)
	absRoot, err2 := filepath.Abs(root)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(absRoot, absTarget); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return absPath
}

func GetProjectRootByName(name string) string {
	safeName := SafeProjectName(name)
	if safeName == "" {
		return ""
	}
	activeName, activeRootRaw := readActiveProjectMeta()
	if safeName == SafeProjectName(activeName) {
		root := resolveProjectRoot(safeName, activeRootRaw)
		if st, err := os.Stat(root); err == nil && st.IsDir() {
			return root
		}
		return ""
	}
	root := filepath.Join(ProjectsDir(), safeName)
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		return root
	}
	return ""
}

func IsSafeRelPath(rel string) bool {
	p := strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, ":") || strings.Contains(p, "..") {
		return false
	}
	return true
}

func IsSubpath(path, root string) bool {
	absP, err1 := filepath.Abs(path)
	absR, err2 := filepath.Abs(root)
	if err1 != nil || err2 != nil {
		return false
	}
	cleanP := filepath.Clean(absP)
	cleanR := filepath.Clean(absR)
	if strings.EqualFold(cleanP, cleanR) {
		return true
	}
	rel, err := filepath.Rel(cleanR, cleanP)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func stripUTF8BOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

func ReadFileText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(stripUTF8BOM(b)), nil
}
