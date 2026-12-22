// Package standards 管理「写作规范 / 写作套路 / 审稿视角」库。
//
// 与长期记忆（一条条偏好规则）不同，这里存放的是成篇的可复用方法论：
// 用户导入的 skill、固定写作套路、目标期刊格式要求、导师审稿风格等。
// 启用的规范会被注入到写作与审稿 agent 的系统提示里，形成永久记忆。
package standards

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/paths"
)

//go:embed assets/*.md
var assets embed.FS

// Standard 是一条写作规范 / 套路。
type Standard struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"` // writing | abstract | intro | related | method | results | discussion | conclusion | logic | evidence | style | revision | venue | integrity
	Source    string `json:"source"`   // builtin | import | manual
	Content   string `json:"content"`
	Summary   string `json:"summary"`
	Enabled   bool   `json:"enabled"`
	Builtin   bool   `json:"builtin"`
	Chars     int    `json:"chars"`
	UpdatedAt string `json:"updated_at"`
}

// Store 是工作区级的规范库。
type Store struct {
	dir string
}

// NewStore 返回规范库（目录在工作区根下）。
func NewStore() *Store {
	return &Store{dir: filepath.Join(paths.WorkspaceRoot(), "standards")}
}

func (s *Store) indexPath() string { return filepath.Join(s.dir, "index.json") }

// List 返回全部规范；首次调用时自动植入内置规范。
func (s *Store) List() []Standard {
	raw, err := paths.ReadFileText(s.indexPath())
	if err != nil || strings.TrimSpace(raw) == "" {
		items := seed()
		_ = s.write(items)
		sortStandards(items)
		return items
	}
	var items []Standard
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		items = seed()
		_ = s.write(items)
		sortStandards(items)
		return items
	}
	// 老库缺少内置条目时补齐（不覆盖用户对 enabled 的修改）
	existing := make(map[string]bool, len(items))
	for _, it := range items {
		existing[it.ID] = true
	}
	changed := false
	for i := range items {
		lowSum := strings.ToLower(strings.TrimSpace(items[i].Summary))
		if strings.HasPrefix(lowSum, "name:") || strings.HasPrefix(lowSum, "---") || strings.Contains(lowSum, "description:") {
			clean := summarize(items[i].Content, 160)
			if clean != items[i].Summary {
				items[i].Summary = clean
				changed = true
			}
		}
	}
	for _, b := range seed() {
		if !existing[b.ID] {
			items = append(items, b)
			changed = true
		}
	}
	if changed {
		_ = s.write(items)
	}
	sortStandards(items)
	return items
}

func sortStandards(items []Standard) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return items[i].Name < items[j].Name
	})
}

func (s *Store) write(items []Standard) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.indexPath(), append(data, '\n'), 0o644)
}

// Get 按 ID 取规范。
func (s *Store) Get(id string) (Standard, bool) {
	for _, it := range s.List() {
		if it.ID == id {
			return it, true
		}
	}
	return Standard{}, false
}

// Upsert 新增或更新一条规范（内置条目只允许改启用状态与内容副本）。
func (s *Store) Upsert(in Standard) (Standard, error) {
	items := s.List()
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Standard{}, fmt.Errorf("规范名称不能为空")
	}
	if strings.TrimSpace(in.Content) == "" {
		return Standard{}, fmt.Errorf("规范内容不能为空")
	}
	if in.ID == "" {
		in.ID = "std_" + shortHash(name)
	}
	in.Name = name
	in.Content = strings.TrimSpace(in.Content)
	in.Chars = len([]rune(in.Content))
	in.Summary = summarize(in.Content, 160)
	in.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if in.Category == "" {
		in.Category = "writing"
	}
	if in.Source == "" {
		in.Source = "manual"
	}
	found := false
	for i := range items {
		if items[i].ID == in.ID {
			if items[i].Builtin {
				in.Builtin = true
				in.Source = items[i].Source
			}
			items[i] = in
			found = true
			break
		}
	}
	if !found {
		items = append(items, in)
	}
	if err := s.write(items); err != nil {
		return Standard{}, err
	}
	return in, nil
}

// Toggle 启用/停用一条规范。
func (s *Store) Toggle(id string, enabled bool) bool {
	items := s.List()
	ok := false
	for i := range items {
		if items[i].ID == id {
			items[i].Enabled = enabled
			items[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			ok = true
			break
		}
	}
	if ok {
		_ = s.write(items)
	}
	return ok
}

// Delete 删除一条规范（内置条目不允许删除，只能停用）。
func (s *Store) Delete(id string) (bool, string) {
	items := s.List()
	next := make([]Standard, 0, len(items))
	removed := false
	for _, it := range items {
		if it.ID == id {
			if it.Builtin {
				return false, "内置规范不可删除，可以停用"
			}
			removed = true
			continue
		}
		next = append(next, it)
	}
	if removed {
		_ = s.write(next)
	}
	return removed, ""
}

const standardsImportMaxBytes = 256 * 1024

var htmlTagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// ImportFromURL 由后端拉取链接内容并导入为写作规范（纯文本或 HTML 都支持）。
// 失败时返回错误，API 层转 400，不会写入半成品条目。
func (s *Store) ImportFromURL(ctx context.Context, name, category, urlStr string) (Standard, error) {
	raw := strings.TrimSpace(urlStr)
	if raw == "" {
		return Standard{}, fmt.Errorf("url 不能为空")
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return Standard{}, fmt.Errorf("只支持 http/https 链接")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, raw, nil)
	if err != nil {
		return Standard{}, fmt.Errorf("链接无效: %v", err)
	}
	req.Header.Set("User-Agent", "ThesisLoom/3.3 (+standards-import)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Standard{}, fmt.Errorf("拉取失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Standard{}, fmt.Errorf("拉取失败: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, standardsImportMaxBytes))
	if err != nil {
		return Standard{}, fmt.Errorf("读取失败: %v", err)
	}
	text := string(body)
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "html") || strings.Contains(text, "<html") || strings.Contains(text, "<body") {
		text = stripHTMLToText(text)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return Standard{}, fmt.Errorf("链接内容为空，无法导入")
	}
	if strings.TrimSpace(name) == "" {
		name = raw
		if i := strings.LastIndex(strings.TrimRight(name, "/"), "/"); i >= 0 && i+1 < len(name) {
			name = name[i+1:]
		}
	}
	return s.Upsert(Standard{
		Name: name, Category: category, Content: text, Source: "import", Enabled: true,
	})
}

// stripHTMLToText 把 HTML 粗转成纯文本（够用于导入套路/规范）。
func stripHTMLToText(html string) string {
	s := htmlTagRe.ReplaceAllString(html, "\n")
	s = strings.NewReplacer(
		"&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">",
		"&quot;", `"`, "&#39;", "'", "&mdash;", "—", "&ndash;", "–",
	).Replace(s)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			if blank {
				continue
			}
			blank = true
			out = append(out, "")
			continue
		}
		blank = false
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// RenderPromptBlock 把启用的规范渲染成提示块；按总预算动态分配，避免长规范在预算充裕时被腰斩。
func (s *Store) RenderPromptBlock(budgetTokens int) (string, []string) {
	return s.renderPromptBlock(budgetTokens, nil)
}

// RenderPromptBlockForCategories 只注入与当前任务相关的规范类别。
// 例如普通对话/撰写不必每轮携带完整的改稿审稿框架，审稿时再加载 revision。
func (s *Store) RenderPromptBlockForCategories(budgetTokens int, categories ...string) (string, []string) {
	return s.renderPromptBlock(budgetTokens, categories)
}

func (s *Store) renderPromptBlock(budgetTokens int, categories []string) (string, []string) {
	if budgetTokens <= 0 {
		budgetTokens = 6000
	}
	allowed := make(map[string]bool, len(categories))
	for _, category := range categories {
		allowed[strings.TrimSpace(category)] = true
	}
	items := s.List()
	var enabled []Standard
	for _, it := range items {
		if it.Enabled && (len(allowed) == 0 || allowed[it.Category]) {
			enabled = append(enabled, it)
		}
	}
	if len(enabled) == 0 {
		return "", nil
	}
	// 先按字数升序统计短规范，再把剩余全部预算给长规范（如 31k 字王教授指南不再被 budget/2 腰斩）
	totalChars := 0
	for _, it := range enabled {
		totalChars += len([]rune(it.Content))
	}
	maxRunesTotal := budgetTokens * 2
	var sb strings.Builder
	names := make([]string, 0, len(enabled))
	usedRunes := 0
	sb.WriteString("<Writing_Standards enabled=true>\n")
	for idx, it := range enabled {
		remRunes := maxRunesTotal - usedRunes
		if remRunes < 800 && len(names) > 0 {
			break
		}
		origLen := len([]rune(it.Content))
		// 若全部规范总字数在预算内，完整注入；否则按剩余条数均分保底并把富余让给当前条目
		limit := origLen
		if totalChars > maxRunesTotal {
			leftCount := len(enabled) - idx
			fair := remRunes / leftCount
			if fair < 1200 {
				fair = 1200
			}
			if limit > fair {
				limit = fair
			}
		}
		if limit > remRunes {
			limit = remRunes
		}
		body := firstRunes(it.Content, limit)
		sb.WriteString(fmt.Sprintf("\n### %s（category=%s, id=%s）\n%s\n", it.Name, it.Category, it.ID, body))
		if origLen > limit {
			sb.WriteString(fmt.Sprintf("（全文 %d 字已省略；需要完整细节时调用 read_standard(standard_id=%q)）\n", it.Chars, it.ID))
		}
		usedRunes += len([]rune(body)) + 80
		names = append(names, it.ID)
	}
	sb.WriteString("</Writing_Standards>")
	return sb.String(), names
}

// EnabledNames 返回启用规范的名称列表（供 UI 与提示使用）。
func (s *Store) EnabledNames() []string {
	var out []string
	for _, it := range s.List() {
		if it.Enabled {
			out = append(out, it.Name)
		}
	}
	return out
}

func seed() []Standard {
	now := time.Now().UTC().Format(time.RFC3339)
	var items []Standard
	if raw, err := assets.ReadFile("assets/professor-wang-paper-revision-advisor.md"); err == nil {
		content := strings.TrimSpace(string(raw))
		items = append(items, Standard{
			ID: "std_professor_wang_revision", Name: "王教授论文修改审稿框架",
			Category: "revision", Source: "builtin", Content: content,
			Summary: summarize(content, 160), Enabled: true, Builtin: true,
			Chars: len([]rune(content)), UpdatedAt: now,
		})
	}
	for _, it := range builtinRoutines(now) {
		items = append(items, it)
	}
	return items
}

func builtinRoutines(now string) []Standard {
	routines := []struct {
		id, name, category, content string
	}{
		{
			id: "std_paper_skeleton", name: "论文写作套路：论证骨架", category: "writing",
			content: `# 论文写作套路：论证骨架（写作前先立骨架，再逐块填肉）

## 骨架顺序（不要按章节平铺，要按"论证链"组织）
1. 问题：这个领域现在做不到什么？为什么重要？
2. 缺口：已有工作做到哪一步、还差什么（用具体数字说明差距）。
3. 洞察：我们发现了什么别人没利用的结构/约束/现象。
4. 方法：如何把这个洞察变成可执行机制（模块与公式一一对应洞察）。
5. 证据：主结果、消融、效率、案例，每条证据只证明一个主张。
6. 边界：失效条件、代价、与最近工作的差异。

## 每段必须回答一个问题
- 每段开头一句话给出该段结论，后面才是支撑。
- 段落之间必须有显式逻辑连接词（因此/然而/更重要的是），不允许"并列堆料"。
- 每个数字必须能追溯到原始实验结果；不得四舍五入或改写单位。

## 摘要五句式
背景一句 → 现有方法缺陷一句 → 本文做法一句 → 最强结果一句（带数字）→ 意义一句。

## 引言四段式
第1段领域重要性；第2段已有方法与局限（引用≥5篇）；第3段本文洞察与贡献（3条，动词开头）；第4段贡献清单与论文结构。

## 方法与实验的对应关系
方法里出现的每个模块，实验里必须有对应消融；实验里出现的每个指标，方法里必须解释它衡量什么。

## 自检清单
- [ ] 标题是否包含方法名 + 任务 + 场景？
- [ ] 摘要里的数字与正文表格是否完全一致？
- [ ] 每张图是否在正文被引用并解释？
- [ ] 是否明确写出与最强基线的差距来源？
- [ ] 结论是否只复述结果、没有引入新主张？`,
		},
		{
			id: "std_revision_pass", name: "论文修改套路：三遍改稿法", category: "revision",
			content: `# 论文修改套路：三遍改稿法

## 第一遍：结构（只看骨架，不看句子）
1. 打印/导出大纲，检查每一节是否只承担一个论证任务。
2. 检查"问题→缺口→洞察→方法→证据→边界"链条是否完整，是否有断点。
3. 检查章节长度比例：引言与方法不应超过全文 45%，实验与讨论应占 30% 以上。
4. 检查每个贡献是否都有对应实验支撑；没有支撑的贡献要么补实验要么删掉。

## 第二遍：证据与一致性
1. 数字一致性：正文/摘要/表格/图注四处逐项比对。
2. 引用一致性：每条引用是否真的支撑该句主张；删除"装饰性引用"。
3. 术语一致性：同一概念只用一个词，首次出现给定义。
4. 图表可读性：图注能否脱离正文独立读懂。

## 第三遍：语言与节奏
1. 删除"very/显著地/众所周知"等空词。
2. 每个长句拆成两个短句；每段不超过 6 行。
3. 被动语态只用于方法步骤，主张句用主动语态。
4. 通读时标记"读到这里我想问什么"，把问题补成一句话。

## 修改记录
每次修改都写一行：位置 / 问题 / 改法 / 依据。便于回复审稿人与自我复盘。`,
		},
		{
			id: "std_venue_ieee", name: "投稿红线：IEEE 期刊格式与表达", category: "venue",
			content: `# 投稿红线：IEEE 期刊（通用）

1. 摘要 150–250 词，不引用文献、不出现未定义缩写。
2. 索引词 3–5 个，按字母序。
3. 图注在图下方，表题在表上方；图表必须在正文引用。
4. 公式按 (1)(2) 连续编号；符号表在首次使用处给出。
5. 参考文献按出现顺序编号；每条至少包含作者、题名、出处、年份、页码/DOI。
6. 不写"首次提出"除非有检索证据；不写"显著优于"除非有统计检验。
7. 实验必须给出数据集划分、超参数、重复次数与随机种子。
8. 自引不超过 15%，且必须说明差异。`,
		},
	}
	out := make([]Standard, 0, len(routines))
	for _, r := range routines {
		out = append(out, Standard{
			ID: r.id, Name: r.name, Category: r.category, Source: "builtin",
			Content: r.content, Summary: summarize(r.content, 160), Enabled: true,
			Builtin: true, Chars: len([]rune(r.content)), UpdatedAt: now,
		})
	}
	for _, spec := range builtinAssetSpecs {
		raw, err := assets.ReadFile(spec.file)
		if err != nil {
			continue
		}
		content := strings.TrimSpace(string(raw))
		out = append(out, Standard{
			ID: spec.id, Name: spec.name, Category: spec.category, Source: "builtin",
			Content: content, Summary: summarize(content, 160), Enabled: true,
			Builtin: true, Chars: len([]rune(content)), UpdatedAt: now,
		})
	}
	return out
}

var builtinAssetSpecs = []struct {
	id, name, category, file string
}{
	{"std_arch_argument_chain", "文章架构：章节分工与论证链", "writing", "assets/writing-architecture.md"},
	{"std_title_abstract_moves", "标题与摘要：一句话主张与五步证据链", "abstract", "assets/writing-title-abstract.md"},
	{"std_intro_gap_funnel", "引言：漏斗、缺口与贡献定位", "intro", "assets/writing-introduction.md"},
	{"std_related_mechanism_axes", "相关工作：机制轴综合而非逐篇罗列", "related", "assets/writing-related-work.md"},
	{"std_method_three_elements", "方法：目的—机制—可复现", "method", "assets/writing-method.md"},
	{"std_results_evidence_ladder", "结果：证据阶梯与数字口径", "results", "assets/writing-results.md"},
	{"std_discussion_meaning_boundary", "讨论：解释、竞争解释与边界", "discussion", "assets/writing-discussion.md"},
	{"std_conclusion_scope", "结论：贡献—证据—边界", "conclusion", "assets/writing-conclusion.md"},
	{"std_logic_given_new", "行文逻辑：一段一义与已知到未知", "logic", "assets/writing-logic.md"},
	{"std_evidence_citation_chain", "证据与引用：主张—证据—出处", "evidence", "assets/writing-evidence-citation.md"},
	{"std_style_clarity_control", "语言表达：清晰、克制、去模板腔", "style", "assets/writing-style.md"},
	{"std_integrity_ai_boundary", "学术诚信与 AI 使用边界", "integrity", "assets/writing-integrity.md"},
	{"std_venue_reporting_checklist", "投稿规范：格式、报告清单与图表", "venue", "assets/writing-venue.md"},
}

func summarize(s string, n int) string {
	t := strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	// 去掉 YAML frontmatter（skill 文件常见），否则摘要会变成 name/description 字段
	if strings.HasPrefix(t, "---") {
		if i := strings.Index(t[3:], "\n---"); i >= 0 {
			t = strings.TrimSpace(t[3+i+4:])
		}
	}
	lines := strings.Split(t, "\n")
	var parts []string
	for _, ln := range lines {
		ln = strings.TrimSpace(strings.TrimLeft(ln, "#>-* "))
		if ln == "" || strings.HasPrefix(ln, "[") {
			continue
		}
		low := strings.ToLower(ln)
		if strings.HasPrefix(low, "name:") || strings.HasPrefix(low, "description:") ||
			strings.HasPrefix(low, "license:") || strings.HasPrefix(low, "version:") ||
			strings.HasPrefix(low, "allowed-tools:") || strings.HasPrefix(low, "---") {
			continue
		}
		parts = append(parts, ln)
		if len([]rune(strings.Join(parts, " "))) > n {
			break
		}
	}
	return firstRunes(strings.Join(parts, " "), n)
}

func firstRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:5])
}
