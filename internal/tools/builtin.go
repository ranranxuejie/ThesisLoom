package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
	"thesisloom/internal/search"
)

// DraftStateView decouples built-in tools from the workflow state struct to avoid package cycles.
type DraftStateView interface {
	OpenAlexKey() string
	ReadDraftSection(sectionID string) (title string, content string, ok bool)
	PatchDraftSection(sectionID, targetText, replacementText string) (title string, updated string, err error)
}

type BuiltinDeps struct {
	State       DraftStateView
	Retriever   *rag.HybridRetriever
	Verifier    *rag.CitationVerifier
	Offloader   *ctxeng.ArtifactOffloader
	ProjectRoot string
}

func ResolveSandboxedProjectPath(relOrAbs, projectRoot string) (string, error) {
	root := strings.TrimSpace(projectRoot)
	if root == "" {
		root = paths.GetActiveProjectRoot()
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}
	raw := strings.TrimSpace(relOrAbs)
	if raw == "" {
		return "", fmt.Errorf("Path must be non-empty")
	}
	cand := raw
	if !filepath.IsAbs(cand) {
		cand = filepath.Join(absRoot, filepath.FromSlash(raw))
	}
	resolved, err := filepath.Abs(cand)
	if err != nil {
		return "", err
	}
	if !paths.IsSubpath(resolved, absRoot) {
		return "", fmt.Errorf("Sandbox violation: path '%s' escapes project root '%s'", raw, absRoot)
	}
	return resolved, nil
}

func readLinesSlice(text string, lineRange any) map[string]any {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if text == "" {
		lines = []string{}
	}
	total := len(lines)
	if arr, ok := toAnySlice(lineRange); ok && len(arr) >= 2 {
		sVal, ok1 := toNumber(arr[0])
		eVal, ok2 := toNumber(arr[1])
		if ok1 && ok2 {
			start := int(sVal)
			if start < 1 {
				start = 1
			}
			end := int(eVal)
			if end < start {
				end = start
			}
			if end > total {
				end = total
			}
			if start > total {
				return map[string]any{"total_lines": total, "start_line": start, "end_line": end, "content": ""}
			}
			return map[string]any{
				"total_lines": total, "start_line": start, "end_line": end,
				"content": strings.Join(lines[start-1:end], "\n"),
			}
		}
	}
	startLine := 0
	if total > 0 {
		startLine = 1
	}
	return map[string]any{"total_lines": total, "start_line": startLine, "end_line": total, "content": text}
}

func BuildDefaultRegistry(deps BuiltinDeps) *ToolRegistry {
	reg := NewToolRegistry()
	oaKey := strings.TrimSpace(os.Getenv("OPENALEX_API_KEY"))
	if deps.State != nil && strings.TrimSpace(deps.State.OpenAlexKey()) != "" {
		oaKey = strings.TrimSpace(deps.State.OpenAlexKey())
	}
	ensureRet := func() *rag.HybridRetriever {
		if deps.Retriever != nil {
			return deps.Retriever
		}
		return rag.GetProjectRetriever(deps.ProjectRoot, false)
	}

	_ = reg.Register(&ToolSpec{
		Name:        "search_openalex",
		Description: "Search OpenAlex scholarly works by query string and return titles, authors, years, venues, URLs, and abstracts.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "minLength": 2, "description": "Concise academic search query"},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 25, "description": "Max results (default 8)"},
			},
			"required": []string{"query"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			q := fmt.Sprintf("%v", args["query"])
			lim := argInt(args["limit"], 8, 1, 25)
			papers, err := search.SearchOpenAlex(ctx, q, lim, oaKey)
			if err != nil {
				return nil, err
			}
			return map[string]any{"source": "OpenAlex", "query": q, "count": len(papers), "papers": papers}, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 25, Idempotent: true,
		Stages: []string{"pre_research", "reviewing", "mcp"}, Tags: []string{"search", "literature", "openalex", "papers"},
	})

	_ = reg.Register(&ToolSpec{
		Name:        "search_semantic_scholar",
		Description: "Search Semantic Scholar graph API for peer-reviewed papers and abstracts.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "minLength": 2},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
			},
			"required": []string{"query"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			q := fmt.Sprintf("%v", args["query"])
			lim := argInt(args["limit"], 8, 1, 20)
			papers, err := search.SearchSemanticScholar(ctx, q, lim)
			if err != nil {
				return nil, err
			}
			return map[string]any{"source": "Semantic Scholar", "query": q, "count": len(papers), "papers": papers}, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 25, Idempotent: true,
		Stages: []string{"pre_research", "reviewing", "mcp"}, Tags: []string{"search", "literature", "semantic_scholar", "papers"},
	})

	_ = reg.Register(&ToolSpec{
		Name:        "search_core",
		Description: "Search CORE open-access academic repository for articles and full-text links.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "minLength": 2},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
			},
			"required": []string{"query"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			q := fmt.Sprintf("%v", args["query"])
			lim := argInt(args["limit"], 8, 1, 20)
			papers, err := search.SearchCORE(ctx, q, lim)
			if err != nil {
				return nil, err
			}
			return map[string]any{"source": "CORE", "query": q, "count": len(papers), "papers": papers}, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 25, Idempotent: true,
		Stages: []string{"pre_research", "mcp"}, Tags: []string{"search", "literature", "core", "open_access"},
	})

	registerLocalAndDraftSpecs(reg, deps, ensureRet)
	return reg
}

func registerLocalAndDraftSpecs(reg *ToolRegistry, deps BuiltinDeps, ensureRet func() *rag.HybridRetriever) {
	_ = reg.Register(&ToolSpec{
		Name:        "read_local_note",
		Description: "Read a local project input file or note inside the active project sandbox (supports optional line_range [start, end]).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":       map[string]any{"type": "string", "minLength": 1, "description": "Relative path under project root, e.g. inputs/existing_material.md"},
				"line_range": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 1}, "description": "Optional [start_line, end_line] 1-based inclusive slice"},
			},
			"required": []string{"path"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			p := fmt.Sprintf("%v", args["path"])
			resolved, err := ResolveSandboxedProjectPath(p, deps.ProjectRoot)
			if err != nil {
				return nil, err
			}
			txt, err := paths.ReadFileText(resolved)
			if err != nil {
				return map[string]any{"ok": false, "error": "File not found: " + p}, nil
			}
			out := readLinesSlice(txt, args["line_range"])
			out["ok"] = true
			out["path"] = p
			return out, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 10, Idempotent: true,
		Stages: []string{"pre_research", "drafting", "reviewing", "mcp"}, Tags: []string{"local", "notes", "inputs", "file"},
	})

	_ = reg.Register(&ToolSpec{
		Name:        "query_knowledge_base",
		Description: "Hybrid RAG (BM25 + dense vector + RRF + parent expansion) search over local project notes, PDFs, and recalled papers.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":       map[string]any{"type": "string", "minLength": 2},
				"top_k":       map[string]any{"type": "integer", "minimum": 1, "maximum": 12},
				"source_type": map[string]any{"type": "string"},
				"year_min":    map[string]any{"type": "integer", "minimum": 1900, "maximum": 2100},
			},
			"required": []string{"query"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			q := fmt.Sprintf("%v", args["query"])
			topK := argInt(args["top_k"], 5, 1, 12)
			filters := map[string]any{}
			if st, ok := args["source_type"].(string); ok && strings.TrimSpace(st) != "" {
				filters["source_type"] = strings.TrimSpace(st)
			}
			if ym, ok := toNumber(args["year_min"]); ok {
				filters["year_min"] = int(ym)
			}
			hits := ensureRet().Search(q, topK, filters, "hybrid", true)
			if hits == nil {
				hits = []rag.RetrievalHit{}
			}
			return map[string]any{"ok": true, "query": q, "count": len(hits), "results": hits}, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 15, Idempotent: true,
		Stages: []string{"pre_research", "drafting", "reviewing", "mcp"}, Tags: []string{"rag", "search", "knowledge_base", "citation", "evidence"},
	})

	registerVerifyAndDraftSpecs(reg, deps, ensureRet)
}

func registerVerifyAndDraftSpecs(reg *ToolRegistry, deps BuiltinDeps, ensureRet func() *rag.HybridRetriever) {
	_ = reg.Register(&ToolSpec{
		Name:        "verify_citation",
		Description: "Verify whether a citation doc_id exists in the indexed knowledge base and optionally evaluate claim faithfulness against its evidence.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"doc_id": map[string]any{"type": "string", "minLength": 1},
				"claim":  map[string]any{"type": "string"},
			},
			"required": []string{"doc_id"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			did := fmt.Sprintf("%v", args["doc_id"])
			claim := ""
			if c, ok := args["claim"].(string); ok {
				claim = c
			}
			v := deps.Verifier
			if v == nil {
				v = rag.NewCitationVerifier(ensureRet(), nil, 0.12, nil)
			}
			return v.VerifySingleCitation(did, claim), nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 15, Idempotent: true,
		Stages: []string{"drafting", "reviewing", "mcp"}, Tags: []string{"citation", "verify", "fact_check", "hallucination"},
	})

	_ = reg.Register(&ToolSpec{
		Name:        "read_draft_section",
		Description: "Read full or line-sliced text of an already-written thesis subsection by section_id (e.g. '2.1').",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"section_id": map[string]any{"type": "string", "minLength": 1},
				"line_range": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 1}},
			},
			"required": []string{"section_id"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			sid := strings.TrimSpace(fmt.Sprintf("%v", args["section_id"]))
			if deps.Offloader != nil {
				if txt, ok := deps.Offloader.ReadSection(sid); ok {
					out := readLinesSlice(txt, args["line_range"])
					out["ok"] = true
					out["section_id"] = sid
					return out, nil
				}
			}
			if deps.State != nil {
				if title, txt, ok := deps.State.ReadDraftSection(sid); ok {
					out := readLinesSlice(txt, args["line_range"])
					out["ok"] = true
					out["section_id"] = sid
					out["title"] = title
					return out, nil
				}
			}
			rel := fmt.Sprintf("completed_history/artifacts/section_%s.md", strings.ReplaceAll(sid, ".", "_"))
			if artPath, err := ResolveSandboxedProjectPath(rel, deps.ProjectRoot); err == nil {
				if txt, err2 := paths.ReadFileText(artPath); err2 == nil {
					out := readLinesSlice(txt, args["line_range"])
					out["ok"] = true
					out["section_id"] = sid
					return out, nil
				}
			}
			return map[string]any{"ok": false, "error": fmt.Sprintf("Draft section '%s' not found", sid)}, nil
		},
		Permission: PermissionReadOnly, TimeoutSeconds: 10, Idempotent: true,
		Stages: []string{"drafting", "reviewing", "mcp"}, Tags: []string{"draft", "section", "read", "context"},
	})

	_ = reg.Register(&ToolSpec{
		Name:        "patch_draft_section",
		Description: "Apply a surgical text replacement to an existing draft subsection inside the active project.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"section_id":       map[string]any{"type": "string", "minLength": 1},
				"target_text":      map[string]any{"type": "string", "minLength": 1},
				"replacement_text": map[string]any{"type": "string"},
			},
			"required": []string{"section_id", "target_text", "replacement_text"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			if deps.State == nil {
				return map[string]any{"ok": false, "error": "No active workflow state available for patch_draft_section"}, nil
			}
			sid := strings.TrimSpace(fmt.Sprintf("%v", args["section_id"]))
			target := fmt.Sprintf("%v", args["target_text"])
			repl := fmt.Sprintf("%v", args["replacement_text"])
			title, updated, err := deps.State.PatchDraftSection(sid, target, repl)
			if err != nil {
				return map[string]any{"ok": false, "error": err.Error()}, nil
			}
			if deps.Offloader != nil {
				deps.Offloader.OffloadSection(sid, title, updated)
			}
			return map[string]any{"ok": true, "section_id": sid, "new_length": len([]rune(updated))}, nil
		},
		Permission: PermissionWrite, TimeoutSeconds: 10, Idempotent: false,
		Stages: []string{"reviewing"}, Tags: []string{"draft", "section", "write", "patch"},
	})
}

func argInt(v any, fb, minV, maxV int) int {
	n, ok := toNumber(v)
	if !ok {
		return fb
	}
	iv := int(n)
	if iv < minV {
		return minV
	}
	if iv > maxV {
		return maxV
	}
	return iv
}
