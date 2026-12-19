// Package writer 把论文当成「可自由识别的文档树」而不是固定章节槽位：
// 标题层级从正文中实时解析，agent 通过工具读写任意块，
// 子智能体按目标块 + 附件上下文动态获取任务说明，不再依赖"每章节一个固定提示词"。
package writer

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Block 是文档树的一个节点。Level=1 是章节标题（来自 Sections），
// Level=2..6 是正文中识别出的标题，Level=0 是普通段落块。
type Block struct {
	ID        string `json:"id"`
	SectionID string `json:"section_id"`
	Level     int    `json:"level"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Order     int    `json:"order"`
	ParentID  string `json:"parent_id,omitempty"`
	Status    string `json:"status"`
	WordCount int    `json:"word_count"`
}

// Section 是文档的顶层章节（与黑板 Sections 一一对应）。
type Section struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Order     int    `json:"order"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	WordCount int    `json:"word_count"`
}

// Document 是整篇论文的树形视图。
type Document struct {
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// Stats 是文档统计。
type Stats struct {
	Words    int `json:"words"`
	Blocks   int `json:"blocks"`
	Sections int `json:"sections"`
	Drafted  int `json:"drafted"`
}

var headingRe = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)

// FromSections 把扁平章节转换成文档树：章节 = Level 1，正文里的 #/## 标题逐级识别。
func FromSections(title string, secs []Section) *Document {
	sorted := append([]Section(nil), secs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })
	doc := &Document{Title: title}
	for _, s := range sorted {
		sectionID := s.ID
		doc.Blocks = append(doc.Blocks, Block{
			ID: "b:" + sectionID + ":h", SectionID: sectionID, Level: 1,
			Title: s.Title, Content: "", Order: len(doc.Blocks),
			Status: s.Status, WordCount: 0,
		})
		// 正文里如果又写了一遍章节标题（模型常见行为），先剥掉，避免 Markdown 输出里出现重复标题
		doc.Blocks = append(doc.Blocks, parseContent(sectionID, stripLeadingTitle(s.Content, s.Title))...)
	}
	doc.Reindex()
	return doc
}

// stripLeadingTitle 去掉正文开头与章节标题重复的那一行标题。
func stripLeadingTitle(content, title string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) {
		if m := headingRe.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil {
			if strings.TrimSpace(m[2]) == strings.TrimSpace(title) {
				return strings.Join(lines[i+1:], "\n")
			}
		}
	}
	return content
}

// parseContent 把一段 Markdown 拆成块；标题层级相对章节降一级（# → Level 2）。
func parseContent(sectionID, content string) []Block {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	var blocks []Block
	var buf []string
	// 段落块：标题块只承载标题本身，正文另起一个 Level 0 块，
	// 这样文档树才能「标题折叠 + 段落逐块编辑」，也便于写作代理按块写入。
	flushPara := func() {
		text := strings.TrimSpace(strings.Join(buf, "\n"))
		buf = nil
		if text == "" {
			return
		}
		blocks = append(blocks, Block{
			ID: fmt.Sprintf("b:%s:%d", sectionID, len(blocks)), SectionID: sectionID,
			Level: 0, Content: text,
		})
	}
	inFence := false
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "```") {
			inFence = !inFence
		}
		if !inFence {
			if m := headingRe.FindStringSubmatch(ln); m != nil {
				flushPara()
				// 章节内子标题 ### -> Level=2，#### -> Level=3，与 ToSections() 的 Level+1 严格互逆（杜绝每次保存叠加 #）
				lvl := len(m[1]) - 1
				if lvl < 2 {
					lvl = 2
				}
				if lvl > 3 {
					lvl = 3
				}
				blocks = append(blocks, Block{
					ID: fmt.Sprintf("b:%s:%d", sectionID, len(blocks)), SectionID: sectionID,
					Level: lvl, Title: strings.TrimSpace(m[2]),
				})
				continue
			}
		}
		buf = append(buf, ln)
	}
	flushPara()
	if len(blocks) == 0 {
		blocks = append(blocks, Block{
			ID: fmt.Sprintf("b:%s:0", sectionID), SectionID: sectionID, Level: 0, Title: "", Content: "",
		})
	}
	return blocks
}

// Reindex 重新计算顺序、父子关系与字数。
func (d *Document) Reindex() {
	parent := ""
	for i := range d.Blocks {
		b := &d.Blocks[i]
		b.Order = i
		b.WordCount = len([]rune(strings.TrimSpace(b.Content)))
		if b.Level == 1 {
			parent = b.ID
			b.ParentID = ""
			continue
		}
		if b.Level == 0 {
			b.ParentID = parent
			continue
		}
		b.ParentID = parent
		parent = b.ID
	}
}

// ToSections 把文档树还原成章节（用于写回黑板）。
func (d *Document) ToSections() []Section {
	byID := map[string]*Section{}
	var order []string
	for _, b := range d.Blocks {
		if b.Level == 1 {
			sec := &Section{ID: b.SectionID, Title: b.Title, Status: b.Status}
			byID[b.SectionID] = sec
			order = append(order, b.SectionID)
		}
	}
	for _, b := range d.Blocks {
		if b.Level == 1 {
			continue
		}
		sec := byID[b.SectionID]
		if sec == nil {
			continue
		}
		text := strings.TrimSpace(b.Content)
		if b.Level >= 2 {
			hashes := b.Level + 1
			if hashes > 4 {
				hashes = 4
			}
			sec.Content += strings.Repeat("#", hashes) + " " + b.Title + "\n"
		}
		if text != "" {
			sec.Content += text + "\n\n"
		}
	}
	out := make([]Section, 0, len(order))
	for i, id := range order {
		sec := byID[id]
		sec.Order = i + 1
		sec.Content = strings.TrimSpace(sec.Content)
		sec.WordCount = len([]rune(sec.Content))
		if strings.TrimSpace(sec.Content) != "" && (sec.Status == "" || sec.Status == "empty") {
			sec.Status = "drafted"
		}
		if strings.TrimSpace(sec.Content) == "" {
			sec.Status = "empty"
		}
		out = append(out, *sec)
	}
	return out
}

// Stats 返回文档统计。
func (d *Document) Stats() Stats {
	st := Stats{Blocks: len(d.Blocks)}
	for _, b := range d.Blocks {
		if b.Level == 1 {
			st.Sections++
			if strings.TrimSpace(b.Title) != "" {
				st.Drafted++
			}
		}
		st.Words += b.WordCount
	}
	return st
}

// FindBlock 返回块指针。
func (d *Document) FindBlock(id string) *Block {
	for i := range d.Blocks {
		if d.Blocks[i].ID == id {
			return &d.Blocks[i]
		}
	}
	return nil
}

// ApplyBlock 覆盖某个块的内容。
func (d *Document) ApplyBlock(id, content string) bool {
	b := d.FindBlock(id)
	if b == nil {
		return false
	}
	b.Content = strings.TrimSpace(content)
	b.WordCount = len([]rune(b.Content))
	return true
}

// AppendParagraph 在块内容后追加一段。
func (d *Document) AppendParagraph(id, text string) bool {
	b := d.FindBlock(id)
	if b == nil || strings.TrimSpace(text) == "" {
		return false
	}
	if strings.TrimSpace(b.Content) == "" {
		b.Content = strings.TrimSpace(text)
	} else {
		b.Content = strings.TrimSpace(b.Content) + "\n\n" + strings.TrimSpace(text)
	}
	b.WordCount = len([]rune(b.Content))
	return true
}

// InsertHeading 在指定块之后插入一个新标题块，返回新块 ID。
func (d *Document) InsertHeading(afterID, title string, level int) (string, bool) {
	if level < 2 {
		level = 2
	}
	if level > 6 {
		level = 6
	}
	idx := -1
	sectionID := ""
	for i := range d.Blocks {
		if d.Blocks[i].ID == afterID {
			idx = i
			sectionID = d.Blocks[i].SectionID
			break
		}
	}
	if idx < 0 {
		return "", false
	}
	id := fmt.Sprintf("b:%s:new%d", sectionID, len(d.Blocks))
	block := Block{ID: id, SectionID: sectionID, Level: level, Title: strings.TrimSpace(title), Status: "drafting"}
	next := make([]Block, 0, len(d.Blocks)+1)
	next = append(next, d.Blocks[:idx+1]...)
	next = append(next, block)
	next = append(next, d.Blocks[idx+1:]...)
	d.Blocks = next
	d.Reindex()
	return id, true
}

// AddSection 在文末追加一个章节，返回章节 ID。
func (d *Document) AddSection(title string) string {
	id := fmt.Sprintf("sec_%d", len(d.Blocks)+1)
	d.Blocks = append(d.Blocks, Block{
		ID: "b:" + id + ":h", SectionID: id, Level: 1, Title: strings.TrimSpace(title), Status: "empty",
	})
	d.Reindex()
	return id
}

// Outline 渲染给模型看的紧凑大纲（不含正文，避免上下文爆炸）。
func (d *Document) Outline() string {
	var sb strings.Builder
	for _, b := range d.Blocks {
		switch {
		case b.Level == 1:
			sb.WriteString(fmt.Sprintf("- [%s] H1 %s | %s | %d 字\n", b.ID, b.Title, b.Status, b.WordCount))
		case b.Level >= 2:
			sb.WriteString(fmt.Sprintf("  %s H%d %s | %s | %d 字 (id=%s)\n",
				strings.Repeat("  ", b.Level-2), b.Level, b.Title, b.Status, b.WordCount, b.ID))
		default:
			preview := firstRunes(strings.ReplaceAll(b.Content, "\n", " "), 60)
			if preview == "" {
				preview = "(空)"
			}
			sb.WriteString(fmt.Sprintf("    · 段落 %d 字 (id=%s): %s\n", b.WordCount, b.ID, preview))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// Markdown 渲染整篇论文。
func (d *Document) Markdown() string {
	var sb strings.Builder
	if strings.TrimSpace(d.Title) != "" {
		sb.WriteString("# " + strings.TrimSpace(d.Title) + "\n\n")
	}
	for _, b := range d.Blocks {
		switch {
		case b.Level == 1:
			sb.WriteString("\n## " + b.Title + "\n\n")
		case b.Level >= 2:
			sb.WriteString(strings.Repeat("#", b.Level) + " " + b.Title + "\n\n")
		}
		if strings.TrimSpace(b.Content) != "" {
			sb.WriteString(strings.TrimSpace(b.Content) + "\n\n")
		}
	}
	return strings.TrimSpace(sb.String())
}

// EmptyTargets 返回还没有正文的可写块（章节标题块与空段落块）。
func (d *Document) EmptyTargets() []string {
	var ids []string
	for _, b := range d.Blocks {
		if b.Level == 1 {
			continue
		}
		if strings.TrimSpace(b.Content) == "" {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// SectionBlocks 返回某章节下的全部非标题块。
func (d *Document) SectionBlocks(sectionID string) []string {
	var ids []string
	for _, b := range d.Blocks {
		if b.SectionID == sectionID && b.Level != 1 {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// WithSectionContent 用新的 Markdown 正文替换某章节下的全部非标题块，
// 并重新识别其中的标题层级（画布上的"自由标题识别"就靠它）。
func (d *Document) WithSectionContent(sectionID, content string) *Document {
	next := &Document{Title: d.Title}
	inserted := false
	for _, b := range d.Blocks {
		if b.SectionID != sectionID {
			next.Blocks = append(next.Blocks, b)
			continue
		}
		if b.Level == 1 {
			next.Blocks = append(next.Blocks, b)
			next.Blocks = append(next.Blocks, parseContent(sectionID, content)...)
			inserted = true
		}
	}
	if !inserted {
		return nil
	}
	next.Reindex()
	return next
}

// RemoveBlock 删除一个非章节标题块。
func (d *Document) RemoveBlock(id string) bool {
	next := make([]Block, 0, len(d.Blocks))
	removed := false
	for _, b := range d.Blocks {
		if b.ID == id && b.Level != 1 {
			removed = true
			continue
		}
		next = append(next, b)
	}
	if !removed {
		return false
	}
	d.Blocks = next
	d.Reindex()
	return true
}

func firstRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
