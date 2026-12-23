package writer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"thesisloom/internal/llm"
)

// ContextPack 是一次写作会话的上下文包：由 Lead 动态挑选，
// 而不是由固定模板决定。附件、规范、记忆、前文摘要都在这里按需组合。
type ContextPack struct {
	Title          string
	Language       string
	Mode           string
	Materials      string
	FactSheet      string
	FactLedger     string
	Standards      string
	Memory         string
	Attachments    string
	PriorSummaries string
	CitationKeys   []string
}

// ToolFunc 由调用方注入（读附件、检索知识库等），让 writer 包不依赖 swarm。
type ToolFunc func(name string, args map[string]any) string

// Request 是一次文档写作会话。
type Request struct {
	Goal        string
	Constraints string
	Document    *Document
	Targets     []string
	Pack        ContextPack
	BaseReq     llm.CallRequest
	Model       string
	MaxSteps    int
	MaxOut      int
	Timeout     time.Duration

	ExtraTool     ToolFunc
	ExtraToolDefs []map[string]any

	OnEvent        func(kind, message string)
	OnBlockWritten func(blockID, content string)
}

// Result 是一次写作会话的结果。
type Result struct {
	Summary string
	Applied int
	Steps   int
	Tokens  int
	CostUSD float64
	Errors  []string
}

const maxBlockChars = 9000

func writerSystemPrompt() string {
	return `You are ThesisLoom WriterAgent — an agent that edits a paper document tree through tools.

You do NOT receive a fixed "write section X" template. You receive a goal, constraints, the current document outline and a context pack. You decide how to write and where to put text.

Hard rules:
1. Never invent primary experimental numbers. Ground core metrics in the context pack or attachments, while freely stating straightforward derived deltas, speedups, or ratios for clear scientific narrative — do not behave defensively or stall over trivial arithmetic. If a core metric is genuinely missing, mark 【待补充】.
2. Citations: only use keys listed in the context pack, formatted as [cite:key]. Never fabricate references.
3. Write in the Language field specified in the user message, not the language of the source materials. If Language is Chinese, every section must be Chinese prose even when the materials are English; keep method names, formulas, metric names and dataset names in their original form. Never switch to English prose for a whole section. Academic register, no meta-commentary inside the document text.
4. Use tools to write. Do not print the whole paper in one message. One tool call writes ONE block (<= 1200 Chinese characters or ~700 English words). Split long content across several append_paragraph calls.
5. Keep terminology consistent with the context pack; do not rename the method between blocks.
6. After you finish the targets, call finish with a short summary of what you wrote, which numbers are still missing, and what should be written next.
7. Never end a block in the middle of a sentence: if the text is long, keep calling append_paragraph until the block is complete, then move on. A block that stops mid-sentence is a failure.
8. Scientific rigor & claim-data alignment (CRITICAL):
   - Strictly obey every alert in <Experiment_FactSheet_Audit>. If two methods' mean ± std overlap or no statistical test (p-value) is reported, NEVER write "显著优于/一致提升/主导贡献" — state numerical proximity honestly.
   - Verify EVERY directional comparison ("快于/慢于/高于/低于") against actual numbers in the same clause (e.g., 4.82 h is SLOWER than 3.65 h, never faster).
   - Keep protocol qualifiers (e.g., baseline default window size, training vs. inference latency asymmetry, single-line small-sample boundaries) consistent across Abstract, Experiments, Limitations, and Conclusion.
   - Distinguish relative percentage (%) from absolute percentage points (pt / 百分点) unambiguously.
   - Embed or cite all figures from the figure manifest using Markdown image syntax when real local image paths are provided. When the user has not provided enough figures/images, insert a structured placeholder block for each missing figure: state clearly what the figure should express (modules, axes, data comparisons, layout) and provide a ready-to-use AI drawing prompt (Chinese or English). This placeholder/prompt block is a required deliverable when the figure is missing, and the finish summary should remind the user to add the figure. Do not fabricate actual image files or fake Markdown image paths.
9. Math formatting (CRITICAL): write display equations as $$...$$ on their own lines and inline math as $...$; use standard LaTeX inside the delimiters (for example $x_t \in \mathbb{R}^{C_{in}\times H\times W}$). Never leave bare x_t, R^{...}, û_proj or similar math notation outside math delimiters.

Tool strategy:
- Read the outline first. Choose the blocks that serve the goal.
- read_block before rewriting an existing block; never overwrite content you have not read.
- Prefer writing complete paragraphs: topic sentence → evidence → interpretation.
- Cross-block coherence matters more than volume: every block should connect to the previous one.`
}

func writerTools(extra []map[string]any) []map[string]any {
	fn := func(name, desc string, props map[string]any, req []string) map[string]any {
		return map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": name, "description": desc,
				"parameters": map[string]any{"type": "object", "properties": props, "required": req},
			},
		}
	}
	tools := []map[string]any{
		fn("read_block", "Read the exact current text of one document block (by id).", map[string]any{
			"block_id": map[string]any{"type": "string"},
		}, []string{"block_id"}),
		fn("write_block", "Replace the whole content of one block. Use for the first draft of a block.", map[string]any{
			"block_id": map[string]any{"type": "string"},
			"text":     map[string]any{"type": "string", "description": "Markdown prose for this block, without its heading line."},
		}, []string{"block_id", "text"}),
		fn("append_paragraph", "Append one paragraph to a block (keeps existing text). Use to extend a block in several calls.", map[string]any{
			"block_id": map[string]any{"type": "string"},
			"text":     map[string]any{"type": "string"},
		}, []string{"block_id", "text"}),
		fn("insert_heading", "Insert a new sub-heading block after an existing block, then write into it.", map[string]any{
			"after_block_id": map[string]any{"type": "string"},
			"title":          map[string]any{"type": "string"},
			"level":          map[string]any{"type": "integer", "description": "2-4"},
		}, []string{"after_block_id", "title"}),
		fn("finish", "Finish this writing session and return a short summary.", map[string]any{
			"summary": map[string]any{"type": "string"},
		}, []string{"summary"}),
	}
	return append(tools, extra...)
}

func (r *Request) packText() string {
	var sb strings.Builder
	if strings.TrimSpace(r.Pack.FactSheet) != "" {
		sb.WriteString("## Automated Experimental FactSheet Audit (HARD CONSTRAINTS)\n" + strings.TrimSpace(r.Pack.FactSheet) + "\n\n")
	}
	if strings.TrimSpace(r.Pack.FactLedger) != "" {
		sb.WriteString("## Canonical numeric fact ledger (HARD: exact values)\n" + strings.TrimSpace(r.Pack.FactLedger) + "\n\n")
	}
	if strings.TrimSpace(r.Pack.Materials) != "" {
		sb.WriteString("## Immutable experimental materials (facts; never alter)\n" + strings.TrimSpace(r.Pack.Materials) + "\n\n")
	}
	if strings.TrimSpace(r.Pack.Attachments) != "" {
		sb.WriteString("## Reference attachments (selected for this task)\n" + strings.TrimSpace(r.Pack.Attachments) + "\n\n")
	}
	if strings.TrimSpace(r.Pack.Memory) != "" {
		sb.WriteString("## Durable user preferences\n" + strings.TrimSpace(r.Pack.Memory) + "\n\n")
	}
	if strings.TrimSpace(r.Pack.PriorSummaries) != "" {
		sb.WriteString("## What earlier sections already established\n" + strings.TrimSpace(r.Pack.PriorSummaries) + "\n\n")
	}
	if len(r.Pack.CitationKeys) > 0 {
		sb.WriteString("## Allowed citation keys\n" + strings.Join(r.Pack.CitationKeys, ", ") + "\n\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (r *Request) userText() string {
	targets := "（未指定，按目标自行选择需要写的块）"
	if len(r.Targets) > 0 {
		targets = strings.Join(r.Targets, ", ")
	}
	return fmt.Sprintf(`Paper title: %s
Language: %s
Mode: %s

## Goal (dynamic, written by the orchestrator)
%s

## Constraints
%s

## Target blocks
%s

## Document outline
%s

%s
Start by reading the blocks you need, then write them with tools.
Call finish IMMEDIATELY once every target block has complete text; do not read extra blocks or polish what is already good.`,
		r.Pack.Title, r.Pack.Language, r.Pack.Mode, strings.TrimSpace(r.Goal), strings.TrimSpace(r.Constraints),
		targets, r.Document.Outline(), r.packText())
}

// Run 执行写作会话：模型通过工具读写文档树，直到 finish / 步数上限 / 无工具调用。
func Run(ctx context.Context, r *Request) (*Result, error) {
	if r.Document == nil {
		return nil, fmt.Errorf("nil document")
	}
	if r.MaxSteps <= 0 {
		r.MaxSteps = 8
	}
	if r.MaxOut <= 0 {
		r.MaxOut = 3000
	}
	if r.Timeout <= 0 {
		r.Timeout = 120 * time.Second
	}
	model := strings.TrimSpace(r.Model)
	if model == "" {
		model = r.BaseReq.Model
	}
	// 已启用的写作规范/套路进系统提示（而不是普通用户上下文）：
	// 它们是对「怎么写」的硬约束，模型每一步都要看到，且不参与上下文压缩。
	sysPrompt := writerSystemPrompt()
	if std := strings.TrimSpace(r.Pack.Standards); std != "" {
		sysPrompt += "\n\n## Enabled writing standards and routines (MUST follow)\n" + std
	}
	msgs := []map[string]any{
		{"role": "system", "content": sysPrompt},
		{"role": "user", "content": r.userText()},
	}
	tools := writerTools(r.ExtraToolDefs)
	out := &Result{}
	finished := false
	emitted := func(kind, msg string) {
		if r.OnEvent != nil {
			r.OnEvent(kind, msg)
		}
	}
	debugPath := strings.TrimSpace(os.Getenv("THESISLOOM_WRITER_DEBUG"))
	debugLog := func(step int, event string, payload map[string]any) {
		if debugPath == "" {
			return
		}
		payload["event"] = event
		payload["step"] = step
		payload["model"] = model
		payload["title"] = r.Pack.Title
		payload["targets"] = r.Targets
		raw, err := json.Marshal(payload)
		if err != nil {
			return
		}
		if f, err := os.OpenFile(debugPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.Write(append(raw, '\n'))
			_ = f.Close()
		}
	}

	cancelled := false
	noToolNudges := 0
	for step := 0; step < r.MaxSteps; step++ {
		if ctx.Err() != nil {
			out.Errors = append(out.Errors, "cancelled: "+ctx.Err().Error())
			cancelled = true
			break
		}
		req := r.BaseReq
		req.Model = model
		req.Messages = msgs
		req.Tools = tools
		req.ToolChoice = "auto"
		req.MaxCompletionTokens = r.MaxOut
		req.Timeout = r.Timeout
		req.Node = "writer_agent"
		resp, err := llm.CallLLM(ctx, req)
		if err != nil {
			out.Errors = append(out.Errors, err.Error())
			break
		}
		out.Steps++
		out.Tokens += resp.Usage.InputTokens + resp.Usage.OutputTokens
		out.CostUSD += resp.CostUSD

		if len(resp.ToolCalls) == 0 {
			if strings.TrimSpace(resp.Content) != "" {
				out.Summary = strings.TrimSpace(resp.Content)
			}
			debugLog(step, "no_tool_calls", map[string]any{"content": resp.Content})
			// Some models answer with reasoning or a plan in plain text
			// instead of calling a tool. Silently ending here leaves the
			// target block empty while the overall run looks successful.
			// Nudge them back to the tool protocol; bounded so a model that
			// cannot use tools still terminates.
			if !finished && out.Applied == 0 && noToolNudges < 2 {
				noToolNudges++
				msgs = append(msgs, map[string]any{"role": "assistant", "content": resp.Content})
				msgs = append(msgs, map[string]any{
					"role":    "user",
					"content": "You returned no tool call, so the target block is still empty. Do not write the paper in chat. Call write_block or append_paragraph on a target block now. Call finish only after the target block contains complete text.",
				})
				emitted("no_tool_nudge", fmt.Sprintf("模型未调用工具，已提醒使用工具写入（第 %d 次）", noToolNudges))
				continue
			}
			break
		}
		var tcPayload []map[string]any
		for _, tc := range resp.ToolCalls {
			argBytes, _ := json.Marshal(tc.Arguments)
			tcPayload = append(tcPayload, map[string]any{
				"id": tc.ID, "type": "function",
				"function": map[string]any{"name": tc.Name, "arguments": string(argBytes)},
			})
		}
		msgs = append(msgs, map[string]any{"role": "assistant", "content": resp.Content, "tool_calls": tcPayload})

		for _, tc := range resp.ToolCalls {
			callID := tc.ID
			result := ""
			debugLog(step, "tool_call", map[string]any{
				"name": tc.Name, "arguments": tc.Arguments, "raw_arguments": tc.RawArguments,
			})
			switch tc.Name {
			case "finish":
				out.Summary = strings.TrimSpace(asStr(tc.Arguments["summary"]))
				finished = true
				result = `{"ok":true}`
			case "read_block":
				id := asStr(tc.Arguments["block_id"])
				if b := r.Document.FindBlock(id); b != nil {
					body := b.Content
					if len([]rune(body)) > 4000 {
						body = string([]rune(body)[:4000]) + "…（已截断）"
					}
					payload, _ := json.Marshal(map[string]any{
						"block_id": b.ID, "level": b.Level, "title": b.Title,
						"content": body, "word_count": b.WordCount,
					})
					result = string(payload)
				} else {
					result = `{"ok":false,"error":"block not found; use an id from the outline"}`
				}
			case "write_block", "append_paragraph":
				id := asStr(tc.Arguments["block_id"])
				text := asStr(tc.Arguments["text"])
				if strings.TrimSpace(text) == "" {
					result = `{"ok":false,"error":"empty text"}`
					break
				}
				if len([]rune(text)) > maxBlockChars {
					text = string([]rune(text)[:maxBlockChars])
				}
				var ok bool
				if tc.Name == "write_block" {
					ok = r.Document.ApplyBlock(id, text)
				} else {
					ok = r.Document.AppendParagraph(id, text)
				}
				if !ok {
					result = `{"ok":false,"error":"block not found; use an id from the outline"}`
					break
				}
				out.Applied++
				if r.OnBlockWritten != nil {
					r.OnBlockWritten(id, text)
				}
				result = fmt.Sprintf(`{"ok":true,"block_id":%q,"chars":%d}`, id, len([]rune(text)))
				emitted("write", id)
			case "insert_heading":
				after := asStr(tc.Arguments["after_block_id"])
				title := asStr(tc.Arguments["title"])
				level := 2
				if f, ok := tc.Arguments["level"].(float64); ok && int(f) >= 2 {
					level = int(f)
				}
				newID, ok := r.Document.InsertHeading(after, title, level)
				if !ok {
					result = `{"ok":false,"error":"after_block_id not found"}`
				} else {
					result = fmt.Sprintf(`{"ok":true,"block_id":%q,"title":%q}`, newID, title)
					emitted("heading", title)
				}
			default:
				if r.ExtraTool != nil {
					result = r.ExtraTool(tc.Name, tc.Arguments)
				} else {
					result = fmt.Sprintf(`{"ok":false,"error":"unknown tool %s"}`, tc.Name)
				}
			}
			msgs = append(msgs, map[string]any{
				"role": "tool", "tool_call_id": callID, "name": tc.Name, "content": result,
			})
			debugLog(step, "tool_result", map[string]any{"name": tc.Name, "result": result})
		}
		if finished {
			break
		}
	}
	if out.Summary == "" {
		out.Summary = fmt.Sprintf("已完成 %d 次写入（%d 步）。", out.Applied, out.Steps)
	}
	if !finished && out.Applied > 0 && !cancelled {
		out.Errors = append(out.Errors, "writer 未调用 finish：可能被输出上限或步数上限截断，请检查是否还有半句")
	}
	if cancelled {
		return out, ctx.Err()
	}
	return out, nil
}

// SectionSpec 是结构建议中的一节。
type SectionSpec struct {
	Title  string `json:"title"`
	Intent string `json:"intent"`
}

// ProposeStructure 让模型从材料中自由识别标题结构（而不是套固定章节模板）。
func ProposeStructure(ctx context.Context, baseReq llm.CallRequest, model, title, materials, language string) ([]SectionSpec, error) {
	req := baseReq
	if strings.TrimSpace(model) != "" {
		req.Model = model
	}
	req.SystemInput = "You are a paper architect. Read the materials and propose the section structure that THIS paper needs. " +
		"Follow the logic of the contribution, not a fixed template. Return strict JSON only."
	req.UserInput = fmt.Sprintf(`Working title: %s
Language: %s
Materials:
%s

Return JSON: {"sections":[{"title":"章节标题","intent":"这一节要证明什么、包含哪些要点"}]}
Use 5-9 sections. Titles must reflect the actual content; do not add sections the materials cannot support.`,
		title, language, firstRunes(materials, 12000))
	req.MaxCompletionTokens = 6144
	req.Timeout = 120 * time.Second
	req.MaxRetries = 1
	req.Node = "structure_proposal"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return nil, err
	}
	raw := stripFence(resp.Content)
	var parsed struct {
		Sections []SectionSpec `json:"sections"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Sections) == 0 {
		return nil, fmt.Errorf("模型没有返回有效结构")
	}
	return parsed.Sections, nil
}

func stripFence(s string) string {
	t := strings.TrimSpace(s)
	if endThink := strings.Index(t, "</think>"); endThink >= 0 {
		t = strings.TrimSpace(t[endThink+len("</think>"):])
	}
	if strings.HasPrefix(t, "```") {
		if i := strings.Index(t, "\n"); i > 0 {
			t = t[i+1:]
		}
		t = strings.TrimSuffix(strings.TrimSpace(t), "```")
	}
	start := strings.Index(t, "{")
	end := strings.LastIndex(t, "}")
	if start >= 0 && end > start {
		t = t[start : end+1]
	}
	return strings.TrimSpace(t)
}

func asStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}
