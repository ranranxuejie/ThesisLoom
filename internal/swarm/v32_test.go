package swarm

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"thesisloom/internal/llm"
)

// ================= v3.2 双模型指挥机制（planner + executor） =================

// writeProjectInputsJSON 在隔离工作区里写入项目 inputs.json。
func writeProjectInputsJSON(t *testing.T, slug string, cfg map[string]any) {
	t.Helper()
	root := os.Getenv("THESISLOOM_WORKSPACE_ROOT")
	dir := filepath.Join(root, "projects", slug, "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir inputs: %v", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("marshal inputs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inputs.json"), raw, 0o644); err != nil {
		t.Fatalf("write inputs: %v", err)
	}
}

func TestResolveModelRolesFallbackChain(t *testing.T) {
	mgr, slug := newTestManager(t)

	// 1) inputs.json 同时给了 model 与 fast_model：planner 用 model，executor 回落到 fast_model
	writeProjectInputsJSON(t, slug, map[string]any{
		"model":      "lead-from-inputs",
		"fast_model": "fast-from-inputs",
	})
	lead, worker, baseReq, _ := mgr.ResolveModelRoles(slug, RuntimeOverrides{})
	if lead != "lead-from-inputs" {
		t.Fatalf("planner 应为 inputs.model，实际 %q", lead)
	}
	if worker != "fast-from-inputs" {
		t.Fatalf("executor 应回落到 fast_model，实际 %q", worker)
	}
	if baseReq.Model != lead {
		t.Fatalf("baseReq.Model 必须等于 planner 模型，实际 %q", baseReq.Model)
	}

	// 2) inputs.json 只有 model：worker_model 缺失 → fast_model 缺失 → 再回落到 lead
	writeProjectInputsJSON(t, slug, map[string]any{"model": "lead-only"})
	lead, worker, _, _ = mgr.ResolveModelRoles(slug, RuntimeOverrides{})
	if lead != "lead-only" || worker != "lead-only" {
		t.Fatalf("只给 model 时应 planner=executor=lead-only，实际 lead=%q worker=%q", lead, worker)
	}

	// 3) inputs.json 显式 lead_model 优先于旧的 model 键
	writeProjectInputsJSON(t, slug, map[string]any{
		"lead_model":   "planner-explicit",
		"model":        "legacy-model",
		"worker_model": "worker-explicit",
		"fast_model":   "fast-explicit",
	})
	lead, worker, _, _ = mgr.ResolveModelRoles(slug, RuntimeOverrides{})
	if lead != "planner-explicit" {
		t.Fatalf("lead_model 键应优先，实际 %q", lead)
	}
	if worker != "worker-explicit" {
		t.Fatalf("worker_model 键应优先于 fast_model，实际 %q", worker)
	}

	// 4) 运行时覆盖 ov 优先级最高
	lead, worker, baseReq, _ = mgr.ResolveModelRoles(slug, RuntimeOverrides{
		Model: "ov-lead", WorkerModel: "ov-worker", BaseURL: "https://ov.example/v1", APIKey: "sk-ov",
	})
	if lead != "ov-lead" || worker != "ov-worker" {
		t.Fatalf("ov 应覆盖 inputs.json，实际 lead=%q worker=%q", lead, worker)
	}
	if baseReq.BaseURL != "https://ov.example/v1" || baseReq.APIKey != "sk-ov" {
		t.Fatalf("ov 连接参数未生效: %+v", baseReq)
	}

	// 5) ov 只给 fast_model 时 executor 走 fast 兜底
	lead, worker, _, _ = mgr.ResolveModelRoles(slug, RuntimeOverrides{FastModel: "ov-fast"})
	if worker != "ov-fast" {
		t.Fatalf("worker_model 缺失时应回落到 fast_model，实际 %q", worker)
	}
	if lead != "planner-explicit" {
		t.Fatalf("planner 不应被 fast_model 影响，实际 %q", lead)
	}

	// 6) 全空时 planner 用内置默认模型，executor 跟随 planner
	writeProjectInputsJSON(t, slug, map[string]any{})
	lead, worker, _, _ = mgr.ResolveModelRoles(slug, RuntimeOverrides{})
	if lead != DefaultLeadModel {
		t.Fatalf("全空时 planner 应为默认模型 %q，实际 %q", DefaultLeadModel, lead)
	}
	if worker != lead {
		t.Fatalf("全空时 executor 应跟随 planner，实际 lead=%q worker=%q", lead, worker)
	}
}

func TestModelUsageAccounting(t *testing.T) {
	mgr, slug := newTestManager(t)

	// planner 两次调用应累加，executor 单独成行（key = model|role）
	mgr.recordModelUsage(slug, "lead-model", ModelRolePlanner, 1000, 200, 0.01)
	mgr.recordModelUsage(slug, "lead-model", ModelRolePlanner, 500, 100, 0.02)
	mgr.recordModelUsage(slug, "worker-model", ModelRoleExecutor, 3000, 400, 0.005)

	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	if len(bb.ModelUsage) != 2 {
		t.Fatalf("expected 2 usage rows, got %+v", bb.ModelUsage)
	}

	planner, ok := bb.ModelUsage["lead-model|"+ModelRolePlanner]
	if !ok {
		t.Fatalf("planner 用量缺失: %+v", bb.ModelUsage)
	}
	if planner.Model != "lead-model" || planner.Role != ModelRolePlanner {
		t.Fatalf("unexpected planner row: %+v", planner)
	}
	if planner.Calls != 2 || planner.InputTokens != 1500 || planner.OutputTokens != 300 {
		t.Fatalf("planner 累加错误: %+v", planner)
	}
	if math.Abs(planner.CostUSD-0.03) > 1e-9 {
		t.Fatalf("planner 成本累加错误: %v", planner.CostUSD)
	}

	executor, ok := bb.ModelUsage["worker-model|"+ModelRoleExecutor]
	if !ok {
		t.Fatalf("executor 用量缺失: %+v", bb.ModelUsage)
	}
	if executor.Calls != 1 || executor.InputTokens != 3000 || executor.OutputTokens != 400 {
		t.Fatalf("executor 记账错误: %+v", executor)
	}

	// 同一模型换角色应独立成行
	mgr.recordModelUsage(slug, "lead-model", ModelRoleExecutor, 10, 20, 0)
	bb, _ = LoadBlackboard(slug)
	if len(bb.ModelUsage) != 3 {
		t.Fatalf("同一模型不同角色应分开记账，实际 %+v", bb.ModelUsage)
	}
	if row := bb.ModelUsage["lead-model|"+ModelRoleExecutor]; row.Calls != 1 {
		t.Fatalf("executor 行错误: %+v", row)
	}
}

func TestWorkerUsesExecutorModel(t *testing.T) {
	baseReq := llm.CallRequest{
		Provider: "base_url", BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "planner-model",
	}
	sec := SectionDoc{ID: "method", Title: "3. Method", Content: "旧草稿"}

	writerReq := buildWriterRequest(baseReq, "executor-model", writerRequestInput{
		ProfBlock: "### profile", Title: "Paper", Mode: ModeDrafting, Instruction: "写方法章节",
		OutlineDigest: "- method", RawMaterials: "准确率 91.4%", CardsDigest: "- [k1] card", Section: sec,
	})
	if writerReq.Model != "executor-model" {
		t.Fatalf("SectionWriter 必须用 executor 模型，实际 %q", writerReq.Model)
	}
	if baseReq.Model != "planner-model" {
		t.Fatalf("构造请求不得修改调用方的 baseReq.Model，实际 %q", baseReq.Model)
	}
	if writerReq.Node != "writer_method" || writerReq.MaxCompletionTokens != 3500 {
		t.Fatalf("写作请求参数丢失: node=%q max=%d", writerReq.Node, writerReq.MaxCompletionTokens)
	}

	patchReq := buildPatchRequest(baseReq, "executor-model", patchRequestInput{
		ProfBlock: "### profile", Title: "Paper", SectionTitle: "3. Method", Instruction: "润色",
		RawMaterials: "准确率 91.4%", CardsDigest: "- [k1] card", BeforeText: "旧草稿",
		WholeSection: false, SectionID: "method",
	})
	if patchReq.Model != "executor-model" {
		t.Fatalf("PatchWorker 必须用 executor 模型，实际 %q", patchReq.Model)
	}
	if patchReq.Node != "patch_worker_method" {
		t.Fatalf("补丁请求 node 错误: %q", patchReq.Node)
	}

	// executor 模型为空时回落到 planner，避免发出空模型请求
	fallback := buildWriterRequest(baseReq, "", writerRequestInput{Section: sec})
	if fallback.Model != "planner-model" {
		t.Fatalf("executor 为空时应回落到 planner 模型，实际 %q", fallback.Model)
	}
}
