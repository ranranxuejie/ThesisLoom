package attach

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
)

const maxAttachmentBytes = 25 * 1024 * 1024

// Store 是单个项目的附件库。
type Store struct {
	slug string
	dir  string
}

// NewStore 返回项目附件库（不保证目录已存在）。
func NewStore(slug string) *Store {
	root := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), "inputs", "attachments")
	return &Store{slug: paths.SafeProjectName(slug), dir: root}
}

func (s *Store) indexPath() string { return filepath.Join(s.dir, "index.json") }
func (s *Store) filesDir() string  { return filepath.Join(s.dir, "files") }
func (s *Store) textDir() string   { return filepath.Join(s.dir, "text") }

// List 返回全部附件（按上传时间倒序）。
func (s *Store) List() []Attachment {
	raw, err := paths.ReadFileText(s.indexPath())
	if err != nil || strings.TrimSpace(raw) == "" {
		return []Attachment{}
	}
	var items []Attachment
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return []Attachment{}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].AddedAt > items[j].AddedAt })
	return items
}

func (s *Store) saveIndex(items []Attachment) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.indexPath(), append(data, '\n'), 0o644)
}

// Get 按 ID 取附件。
func (s *Store) Get(id string) (Attachment, bool) {
	for _, a := range s.List() {
		if a.ID == id {
			return a, true
		}
	}
	return Attachment{}, false
}

// Update 覆盖某条附件的元数据。
func (s *Store) Update(a Attachment) error {
	items := s.List()
	for i := range items {
		if items[i].ID == a.ID {
			items[i] = a
			return s.saveIndex(items)
		}
	}
	return fmt.Errorf("attachment %s not found", a.ID)
}

// Delete 删除附件及其落盘文件。
func (s *Store) Delete(id string) bool {
	items := s.List()
	next := make([]Attachment, 0, len(items))
	var removed *Attachment
	for _, a := range items {
		if a.ID == id {
			cp := a
			removed = &cp
			continue
		}
		next = append(next, a)
	}
	if removed == nil {
		return false
	}
	_ = os.Remove(filepath.Join(s.filesDir(), removed.ID+removed.Ext))
	_ = os.Remove(filepath.Join(s.textDir(), removed.ID+".txt"))
	_ = s.saveIndex(next)
	return true
}

// Add 落盘一份附件并抽取正文；相同内容按 sha256 去重，直接复用已有条目。
func (s *Store) Add(name string, data []byte) (Attachment, error) {
	if len(data) == 0 {
		return Attachment{}, fmt.Errorf("空文件")
	}
	if len(data) > maxAttachmentBytes {
		return Attachment{}, fmt.Errorf("文件超过 %d MB，请拆分后上传", maxAttachmentBytes/1024/1024)
	}
	ext := NormalizeExt(name)
	kind := KindOf(ext)
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	for _, a := range s.List() {
		if a.Sha256 == hash {
			return a, nil
		}
	}
	id := "att_" + hash[:10]
	now := time.Now().UTC().Format(time.RFC3339)
	att := Attachment{
		ID: id, Name: strings.TrimSpace(filepath.Base(name)), Ext: ext, Kind: kind,
		Size: int64(len(data)), Sha256: hash, AddedAt: now, Status: "ready", UpdatedAt: now,
	}
	if err := os.MkdirAll(s.filesDir(), 0o755); err != nil {
		return att, err
	}
	if err := os.MkdirAll(s.textDir(), 0o755); err != nil {
		return att, err
	}
	stored := filepath.Join(s.filesDir(), id+ext)
	if err := os.WriteFile(stored, data, 0o644); err != nil {
		return att, err
	}
	text, pages, quality, err := Extract(att.Name, data)
	if err != nil {
		att.Status = "failed"
		att.Error = err.Error()
		att.Extraction = quality
	} else {
		att.Extraction = quality
		att.Pages = pages
		att.Chars = len([]rune(text))
		att.Tokens = rag.EstimateTokens(text)
		att.Summary = firstRunes(text, 220)
		if quality == "partial" {
			att.Status = "partial"
		}
		_ = os.WriteFile(filepath.Join(s.textDir(), id+".txt"), []byte(text), 0o644)
	}
	items := append([]Attachment{att}, s.List()...)
	if err := s.saveIndex(items); err != nil {
		return att, err
	}
	return att, nil
}

// ReadText 读取附件正文（无正文返回空串）。
func (s *Store) ReadText(a Attachment) string {
	raw, err := paths.ReadFileText(filepath.Join(s.textDir(), a.ID+".txt"))
	if err != nil {
		return ""
	}
	return raw
}

// SetPositioning 保存模型生成的定位描述。
func (s *Store) SetPositioning(a Attachment, p Positioning) error {
	a.Positioning = &p
	a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if len(p.Tags) > 0 {
		a.Tags = p.Tags
	}
	return s.Update(a)
}

// TextByID 按附件 id 读取正文（给 writer / 工具层用；不存在或无正文返回 false）。
func (s *Store) TextByID(id string) (string, bool) {
	a, ok := s.Get(id)
	if !ok {
		return "", false
	}
	text := s.ReadText(a)
	if strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// MarkUsed 记录「这份附件被哪个任务/章节用过」，去重并保留最近 20 条。
func (s *Store) MarkUsed(id, ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return false
	}
	a, ok := s.Get(id)
	if !ok {
		return false
	}
	for _, u := range a.UsedBy {
		if u == ref {
			return true
		}
	}
	a.UsedBy = append(a.UsedBy, ref)
	if len(a.UsedBy) > 20 {
		a.UsedBy = a.UsedBy[len(a.UsedBy)-20:]
	}
	a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return s.Update(a) == nil
}

// Excerpt 按查询词挑选最相关的若干段落（保持原文顺序与 Markdown 表格/脚注完整性）。
func Excerpt(text, query string, maxChars int) string {
	text = strings.TrimSpace(text)
	if text == "" || maxChars <= 0 {
		return ""
	}
	// 文件本身在预算内时整篇原文直出，绝不破坏表格结构或丢弃短脚注
	if len([]rune(text)) <= maxChars {
		return text
	}
	paras := splitParagraphs(text)
	if len(paras) == 0 {
		return firstRunes(text, maxChars)
	}
	qTokens := rag.TokenizeMixed(query)
	if len(qTokens) == 0 {
		return firstRunes(text, maxChars)
	}
	type scored struct {
		idx   int
		score float64
	}
	rows := make([]scored, 0, len(paras))
	for i, p := range paras {
		rows = append(rows, scored{idx: i, score: overlapScore(p, qTokens)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].score > rows[j].score })
	chosen := map[int]bool{0: true}
	used := len([]rune(paras[0]))
	for _, r := range rows {
		if r.score <= 0 {
			break
		}
		if chosen[r.idx] {
			continue
		}
		l := len([]rune(paras[r.idx]))
		if used+l > maxChars {
			continue
		}
		chosen[r.idx] = true
		used += l
		if used >= maxChars {
			break
		}
	}
	var sb strings.Builder
	last := -2
	for i := 0; i < len(paras); i++ {
		if !chosen[i] {
			continue
		}
		if last >= 0 && i != last+1 {
			sb.WriteString("\n[...]\n")
		}
		sb.WriteString(paras[i] + "\n")
		last = i
	}
	out := strings.TrimSpace(sb.String())
	return firstRunes(out, maxChars)
}

func splitParagraphs(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var paras []string
	var buf []string
	inFence := false
	flush := func() {
		if len(buf) == 0 {
			return
		}
		s := strings.TrimSpace(strings.Join(buf, "\n"))
		if s != "" {
			paras = append(paras, s)
		}
		buf = nil
	}
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			buf = append(buf, ln)
			continue
		}
		if !inFence && t == "" {
			flush()
			continue
		}
		if !inFence && strings.HasPrefix(t, "#") {
			flush()
			buf = append(buf, t)
			continue
		}
		buf = append(buf, ln)
	}
	flush()
	if len(paras) == 0 && strings.TrimSpace(text) != "" {
		paras = []string{strings.TrimSpace(text)}
	}
	return paras
}

func overlapScore(para string, qTokens []string) float64 {
	lower := strings.ToLower(para)
	hit := 0
	for _, t := range qTokens {
		if len([]rune(t)) < 2 {
			continue
		}
		if strings.Contains(lower, strings.ToLower(t)) {
			hit++
		}
	}
	if hit == 0 {
		return 0
	}
	return float64(hit) / float64(len(qTokens))
}

// ContextBlock 渲染选中附件的上下文块：优先完整注入全部附件原文（不因省 token 而丢细节），
// 仅当总体积超出预算时才按比例保留并回退至相关性摘录。
func (s *Store) ContextBlock(ids []string, query string, budgetTokens int) (string, []string) {
	if len(ids) == 0 {
		return "", nil
	}
	if budgetTokens < 8000 {
		budgetTokens = 8000
	}
	items := s.List()
	byID := make(map[string]Attachment, len(items))
	for _, a := range items {
		byID[a.ID] = a
	}
	type entry struct {
		att    Attachment
		text   string
		tokens int
	}
	var entries []entry
	totalTok := 0
	for _, id := range ids {
		a, ok := byID[id]
		if !ok {
			continue
		}
		text := strings.TrimSpace(s.ReadText(a))
		if text == "" {
			continue
		}
		tk := rag.EstimateTokens(text) + 64
		entries = append(entries, entry{att: a, text: text, tokens: tk})
		totalTok += tk
	}
	if len(entries) == 0 {
		return "", nil
	}
	fullFit := totalTok <= budgetTokens
	var sb strings.Builder
	sb.WriteString("<Attachments selected for this task>\n")
	used := 0
	included := make([]string, 0, len(entries))
	for idx, e := range entries {
		a := e.att
		header := fmt.Sprintf("\n### %s (%s, %d 字, id=%s)\n", a.Name, a.Kind, a.Chars, a.ID)
		block := header
		if a.Positioning != nil {
			block += "定位: " + a.Positioning.Summary + "\n"
			if len(a.Positioning.UseFor) > 0 {
				block += "可用于: " + strings.Join(a.Positioning.UseFor, "；") + "\n"
			}
			if len(a.Positioning.Locators) > 0 {
				var labels []string
				for _, l := range a.Positioning.Locators {
					if strings.TrimSpace(l.Label) != "" {
						labels = append(labels, l.Label)
					}
				}
				if len(labels) > 0 {
					block += "定位点: " + strings.Join(labels, "、") + "\n"
				}
			}
		}
		if fullFit {
			block += "完整内容:\n" + e.text + "\n"
		} else {
			remFiles := maxInt(1, len(entries)-idx)
			remBudget := maxInt(1000, budgetTokens-used)
			perFile := remBudget / remFiles
			if e.tokens <= perFile {
				block += "完整内容:\n" + e.text + "\n"
			} else {
				block += "摘录:\n" + Excerpt(e.text, query, perFile*3) + "\n"
			}
		}
		tk := rag.EstimateTokens(block)
		if used+tk > budgetTokens+1024 && len(included) > 0 {
			break
		}
		sb.WriteString(block)
		used += tk
		included = append(included, a.ID)
	}
	sb.WriteString("</Attachments>\n")
	if len(included) == 0 {
		return "", nil
	}
	return sb.String(), included
}

func firstRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
