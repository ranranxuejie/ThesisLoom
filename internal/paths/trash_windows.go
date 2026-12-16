//go:build windows

package paths

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	foDelete          = 3
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
)

type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

var (
	shell32             = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperation = shell32.NewProc("SHFileOperationW")
)

func MoveProjectToRecycleBin(name string) map[string]any {
	safeName := SafeProjectName(name)
	if safeName == DefaultProjectName {
		return map[string]any{"ok": false, "message": "默认项目不可移至回收站"}
	}
	root := filepath.Join(ProjectsDir(), safeName)
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return map[string]any{"ok": false, "message": fmt.Sprintf("项目不存在: %s", safeName)}
	}
	utf16Path := append(utf16.Encode([]rune(root)), 0, 0)
	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &utf16Path[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent,
	}
	ret, _, callErr := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 || op.fAnyOperationsAborted != 0 {
		return map[string]any{"ok": false, "message": fmt.Sprintf("移至回收站失败: code=%d err=%v", ret, callErr)}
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
	return exec.Command("explorer", folder).Start()
}
