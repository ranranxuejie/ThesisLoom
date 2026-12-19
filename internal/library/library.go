// Package library 提供策略 9：跨项目个人学术资产库。
//
// 1. 全局共享参考文献库（<workspace>/library/papers.json）：任意项目核验过的 PaperCard / .bib
//    都可一键沉淀并在新项目中检索复用，写第二篇论文无需重复检索老文献；
// 2. 个人写作风格提取（ExtractWritingStyle）：从用户过往代表作中抽取句式节奏、术语习惯与表达偏好，
//    直接沉淀为可复用的写作规范。
package library

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/research"
)

// LibraryPaper 是全局跨项目文献库中的条目（在 PaperCard 基础上附带来源项目与标签）。
type LibraryPaper struct {
	research.PaperCard
	SourceProjects []string `json:"source_projects,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	SavedAt        string   `json:"saved_at"`
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore() *Store {
	return &Store{dir: filepath.Join(paths.WorkspaceRoot(), "library")}
}

func (s *Store) papersPath() string {
	return filepath.Join(s.dir, "papers.json")
}

func (s *Store) ListPapers(query string) []LibraryPaper {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.readUnlocked()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all
	}
	var out []LibraryPaper
	for _, p := range all {
		hay := strings.ToLower(p.CiteKey + " " + p.Title + " " + p.Authors + " " + p.Venue + " " + p.KeyFindings + " " + strings.Join(p.Tags, " "))
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}

func (s *Store) readUnlocked() []LibraryPaper {
	raw, err := os.ReadFile(s.papersPath())
	if err != nil {
		return []LibraryPaper{}
	}
	var items []LibraryPaper
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return []LibraryPaper{}
	}
	return items
}

func (s *Store) writeUnlocked(items []LibraryPaper) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Year != items[j].Year {
			return items[i].Year > items[j].Year
		}
		return items[i].Title < items[j].Title
	})
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.papersPath(), append(raw, '\n'), 0o644)
}

// UpsertCards 把一批 PaperCard 按 CiteKey（不区分大小写）去重合并进全局共享文献库。
func (s *Store) UpsertCards(cards []research.PaperCard, sourceProject string) (added int, total int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.readUnlocked()
	byKey := make(map[string]int, len(items))
	for i, it := range items {
		byKey[strings.ToLower(strings.TrimSpace(it.CiteKey))] = i
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, c := range cards {
		k := strings.ToLower(strings.TrimSpace(c.CiteKey))
		if k == "" || strings.TrimSpace(c.Title) == "" {
			continue
		}
		if idx, exists := byKey[k]; exists {
			if sourceProject != "" && !containsStr(items[idx].SourceProjects, sourceProject) {
				items[idx].SourceProjects = append(items[idx].SourceProjects, sourceProject)
			}
			if items[idx].KeyFindings == "" && c.KeyFindings != "" {
				items[idx].KeyFindings = c.KeyFindings
			}
			if items[idx].BibTeX == "" && c.BibTeX != "" {
				items[idx].BibTeX = c.BibTeX
			}
			continue
		}
		var srcs []string
		if sourceProject != "" {
			srcs = []string{sourceProject}
		}
		items = append(items, LibraryPaper{
			PaperCard:      c,
			SourceProjects: srcs,
			SavedAt:        now,
		})
		byKey[k] = len(items) - 1
		added++
	}
	if err := s.writeUnlocked(items); err != nil {
		return 0, len(items), err
	}
	return added, len(items), nil
}

func (s *Store) DeletePaper(citeKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	target := strings.ToLower(strings.TrimSpace(citeKey))
	items := s.readUnlocked()
	next := make([]LibraryPaper, 0, len(items))
	removed := false
	for _, it := range items {
		if strings.ToLower(strings.TrimSpace(it.CiteKey)) == target {
			removed = true
			continue
		}
		next = append(next, it)
	}
	if removed {
		_ = s.writeUnlocked(next)
	}
	return removed
}

// ExtractWritingStyle 从用户上传/粘贴的代表作正文中提炼个人学术写作风格指纹，输出可直接作为写作规范保存的 Markdown。
func ExtractWritingStyle(ctx context.Context, sampleText, authorLabel string, baseReq llm.CallRequest, model string) (string, error) {
	sample := strings.TrimSpace(sampleText)
	if len([]rune(sample)) < 120 {
		return "", fmt.Errorf("示例论文正文过短（至少需要 120 字），请粘贴 1–3 段代表作正文")
	}
	runes := []rune(sample)
	if len(runes) > 16000 {
		sample = string(runes[:16000])
	}
	req := baseReq
	if strings.TrimSpace(model) != "" {
		req.Model = model
	}
	req.SystemInput = `你是一位资深学术文体分析专家。请根据用户提供的代表作正文，提炼一份清晰、可执行、可直接注入大模型系统提示的「个人学术写作风格规范」（Markdown 格式）。
包含以下 5 个部分（简洁务实，总长度 600–1200 字，绝不照抄原文具体实验结论）：
1. 叙事结构与段落节奏（开头句式、论证展开习惯、段落长度）
2. 句法与连接词特征（高频逻辑转折词、主被动语态比例、长短句搭配）
3. 术语与符号表达规范（定义方式、缩写习惯、图表引述措辞）
4. 语气与学术克制尺度（如何陈述贡献与局限、偏好的限定副词）
5. 明确避坑与禁用腔调（与作者原风格冲突的 AI 套话）`
	req.UserInput = fmt.Sprintf("作者/课题组标识：%s\n\n代表作样本正文：\n%s", strings.TrimSpace(authorLabel), sample)
	cfg := appcfg.Load()
	maxOut := cfg.MaxOutputTokens
	if maxOut < 4096 {
		maxOut = 4096
	}
	if maxOut > 8192 {
		maxOut = 8192
	}
	req.MaxCompletionTokens = maxOut
	req.Timeout = time.Duration(maxInt(cfg.RequestTimeout, 120)) * time.Second
	req.Node = "style_fingerprint_extractor"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(resp.Content)
	if endThink := strings.Index(out, "</think>"); endThink >= 0 {
		out = strings.TrimSpace(out[endThink+len("</think>"):])
	}
	if out == "" {
		return "", fmt.Errorf("模型未返回有效风格分析")
	}
	return out, nil
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
