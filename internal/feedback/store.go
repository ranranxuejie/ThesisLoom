// Package feedback stores lightweight user feedback (text + optional images)
// outside of individual project workspaces so submissions survive project
// switches and are available to administrators.
package feedback

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"thesisloom/internal/paths"
)

const (
	MaxTextRunes  = 4000
	MaxImages     = 4
	MaxImageBytes = 5 * 1024 * 1024
)

type ImageInput struct {
	Name string
	Data []byte
}

type Image struct {
	Name string `json:"name"`
	File string `json:"file"`
	Mime string `json:"mime"`
	Size int    `json:"size"`
	URL  string `json:"url,omitempty"`
}

type Entry struct {
	ID        string  `json:"id"`
	CreatedAt string  `json:"created_at"`
	Username  string  `json:"username,omitempty"`
	IsAdmin   bool    `json:"is_admin,omitempty"`
	Text      string  `json:"text"`
	Project   string  `json:"project,omitempty"`
	Page      string  `json:"page,omitempty"`
	Images    []Image `json:"images"`
	Status    string  `json:"status,omitempty"` // ""|"pending"|"adopted"
	AdoptedAt string  `json:"adopted_at,omitempty"`
	AdminNote string  `json:"admin_note,omitempty"`
}

type Input struct {
	Text    string
	Project string
	Page    string
	Images  []ImageInput
}

var storeMu sync.Mutex

func rootDir() string {
	return filepath.Join(paths.WorkspaceRoot(), "feedback")
}

func imagesDir() string {
	return filepath.Join(rootDir(), "images")
}

func logPath() string {
	return filepath.Join(rootDir(), "feedback.jsonl")
}

func imageExt(mime string) string {
	switch mime {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		return ""
	}
}

func clipRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func displayName(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	name = path.Base(name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		name = "image"
	}
	return clipRunes(name, 120)
}

func newID() string {
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("fb_%s", time.Now().UTC().Format("20060102_150405.000000000"))
	}
	return fmt.Sprintf("fb_%s_%s", time.Now().UTC().Format("20060102_150405"), hex.EncodeToString(b[:]))
}

// Submit validates and persists one feedback entry. Image bytes are checked by
// content (not just filename) and written under generated filenames.
func Submit(in Input, username string, isAdmin bool) (Entry, error) {
	text := strings.TrimSpace(in.Text)
	if utf8.RuneCountInString(text) > MaxTextRunes {
		return Entry{}, fmt.Errorf("反馈文字不能超过 %d 字", MaxTextRunes)
	}
	if len(in.Images) > MaxImages {
		return Entry{}, fmt.Errorf("最多上传 %d 张图片", MaxImages)
	}
	if text == "" && len(in.Images) == 0 {
		return Entry{}, errors.New("请填写反馈内容或添加图片")
	}

	type validatedImage struct {
		input ImageInput
		mime  string
		ext   string
	}
	validated := make([]validatedImage, 0, len(in.Images))
	for _, img := range in.Images {
		if len(img.Data) == 0 {
			return Entry{}, errors.New("图片内容为空")
		}
		if len(img.Data) > MaxImageBytes {
			return Entry{}, fmt.Errorf("单张图片不能超过 %d MB", MaxImageBytes/(1024*1024))
		}
		mime := http.DetectContentType(img.Data)
		ext := imageExt(mime)
		if ext == "" {
			return Entry{}, errors.New("仅支持 PNG、JPG、WebP 或 GIF 图片")
		}
		validated = append(validated, validatedImage{input: img, mime: mime, ext: ext})
	}

	username = strings.TrimSpace(username)
	if username == "" {
		username = "local"
	}
	username = clipRunes(username, 64)

	storeMu.Lock()
	defer storeMu.Unlock()

	if err := os.MkdirAll(imagesDir(), 0o755); err != nil {
		return Entry{}, fmt.Errorf("无法创建反馈目录: %w", err)
	}

	id := newID()
	entry := Entry{
		ID:        id,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Username:  username,
		IsAdmin:   isAdmin,
		Text:      text,
		Project:   clipRunes(in.Project, 200),
		Page:      clipRunes(in.Page, 80),
		Images:    make([]Image, 0, len(validated)),
	}

	written := make([]string, 0, len(validated))
	cleanup := func() {
		for _, name := range written {
			_ = os.Remove(filepath.Join(imagesDir(), name))
		}
	}
	for i, item := range validated {
		fileName := fmt.Sprintf("%s_%d%s", id, i+1, item.ext)
		target := filepath.Join(imagesDir(), fileName)
		if err := os.WriteFile(target, item.input.Data, 0o600); err != nil {
			cleanup()
			return Entry{}, fmt.Errorf("保存反馈图片失败: %w", err)
		}
		written = append(written, fileName)
		entry.Images = append(entry.Images, Image{
			Name: displayName(item.input.Name),
			File: fileName,
			Mime: item.mime,
			Size: len(item.input.Data),
		})
	}

	raw, err := json.Marshal(entry)
	if err != nil {
		cleanup()
		return Entry{}, err
	}
	f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		cleanup()
		return Entry{}, fmt.Errorf("保存反馈失败: %w", err)
	}
	_, writeErr := f.Write(append(raw, '\n'))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		cleanup()
		if writeErr != nil {
			return Entry{}, fmt.Errorf("保存反馈失败: %w", writeErr)
		}
		return Entry{}, fmt.Errorf("保存反馈失败: %w", closeErr)
	}
	return entry, nil
}

// List returns newest feedback first. Malformed historical lines are skipped
// instead of making the whole admin page unusable.
func List(limit int) ([]Entry, error) {
	storeMu.Lock()
	defer storeMu.Unlock()

	raw, err := os.ReadFile(logPath())
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	out := make([]Entry, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.Images == nil {
			entry.Images = []Image{}
		}
		out = append(out, entry)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// UpdateStatus updates the adoption status and optional admin note of a feedback
// entry in feedback.jsonl atomically.
func UpdateStatus(id, status, note string) (Entry, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Entry{}, errors.New("反馈 ID 不能为空")
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "adopted" && status != "pending" {
		return Entry{}, errors.New("状态仅支持 adopted 或 pending")
	}
	note = clipRunes(note, 500)

	storeMu.Lock()
	defer storeMu.Unlock()

	raw, err := os.ReadFile(logPath())
	if err != nil {
		return Entry{}, err
	}
	lines := strings.Split(string(raw), "\n")
	var updated Entry
	found := false
	outLines := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(trimmed), &entry); err != nil {
			outLines = append(outLines, trimmed)
			continue
		}
		if entry.ID == id {
			found = true
			entry.Status = status
			if status == "adopted" {
				entry.AdoptedAt = time.Now().UTC().Format(time.RFC3339)
			} else {
				entry.AdoptedAt = ""
			}
			if note != "" || status == "pending" {
				entry.AdminNote = note
			}
			if entry.Images == nil {
				entry.Images = []Image{}
			}
			updated = entry
			b, err := json.Marshal(entry)
			if err != nil {
				return Entry{}, err
			}
			outLines = append(outLines, string(b))
			continue
		}
		outLines = append(outLines, trimmed)
	}
	if !found {
		return Entry{}, fmt.Errorf("未找到反馈条目: %s", id)
	}
	tmp := logPath() + ".tmp"
	content := strings.Join(outLines, "\n") + "\n"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(tmp, logPath()); err != nil {
		_ = os.Remove(tmp)
		return Entry{}, err
	}
	return updated, nil
}

// ImagePath resolves a stored image basename to a regular file inside the
// feedback images directory. It rejects traversal and absolute paths.
func ImagePath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\\`) {
		return "", errors.New("非法图片名")
	}
	target := filepath.Join(imagesDir(), name)
	st, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("图片不存在")
	}
	return target, nil
}
