//go:build !windows

package paths

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func MoveProjectToRecycleBin(name string) map[string]any {
	safeName := SafeProjectName(name)
	if safeName == DefaultProjectName {
		return map[string]any{"ok": false, "message": "默认项目不可移至回收站"}
	}
	root := filepath.Join(ProjectsDir(), safeName)
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return map[string]any{"ok": false, "message": fmt.Sprintf("项目不存在: %s", safeName)}
	}
	if err := os.RemoveAll(root); err != nil {
		return map[string]any{"ok": false, "message": fmt.Sprintf("移除失败: %v", err)}
	}
	active := GetActiveProjectName()
	if active == safeName {
		_, _ = SetActiveProject(DefaultProjectName, "")
		active = GetActiveProjectName()
	}
	return map[string]any{
		"ok":             true,
		"project_name":   safeName,
		"active_project": active,
	}
}

func OpenFolderInOS(folder string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", folder).Start()
	}
	return exec.Command("xdg-open", folder).Start()
}
