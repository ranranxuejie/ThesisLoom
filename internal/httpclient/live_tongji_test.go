package httpclient_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/agent"
	"thesisloom/internal/ctxeng"
	"thesisloom/internal/httpclient"
	"thesisloom/internal/llm"
	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
	"thesisloom/internal/tools"
)

func TestLiveTongjiAPI(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv("THESISLOOM_LIVE_API_KEY"))
	if apiKey == "" {
		t.Skip("THESISLOOM_LIVE_API_KEY not set; skipping live Tongji API test")
	}
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)
	_ = os.MkdirAll(filepath.Join(tmp, "inputs"), 0o755)
	const v1Base = "https://agi.tongji.edu.cn/v1"
	const anthBase = "https://agi.tongji.edu.cn/anthropic"

	// 1. /v1/models
	mRes := httpclient.FetchOpenAIModels(context.Background(), v1Base, apiKey)
	if ok, _ := mRes["ok"].(bool); !ok {
		t.Fatalf("FetchOpenAIModels failed: %+v", mRes)
	}
	models, _ := mRes["models"].([]string)
	if len(models) == 0 {
		t.Fatalf("expected non-empty Tongji model list")
	}
	t.Logf("1. Models discovered: %d", len(models))

	// 2. Streaming Chat + CallLLM with DeepSeek-V4.1-Flash
	tRes := httpclient.TestLLMConnection(context.Background(), v1Base, apiKey, "DeepSeek-V4.1-Flash", "base_url")
	if ok, _ := tRes["ok"].(bool); !ok {
		t.Fatalf("TestLLMConnection failed: %+v", tRes)
	}
	ctx := observability.WithTraceID(context.Background(), "tr_live_tongji")
	cResp, err := llm.CallLLM(ctx, llm.CallRequest{
		SystemInput: "You are concise.",
		UserInput:   "Say LIVE_GO_OK.",
		Model:       "DeepSeek-V4.1-Flash",
		Provider:    "base_url",
		BaseURL:     v1Base,
		APIKey:      apiKey,
		MaxCompletionTokens: 512,
		Node:        "live_stream_test",
	})
	if err != nil || strings.TrimSpace(cResp.Content) == "" {
		t.Fatalf("CallLLM stream failed: err=%v resp=%+v", err, cResp)
	}
	t.Logf("2. CallLLM DeepSeek-V4.1-Flash ok (%dms): %q", int(cResp.LatencyMS), cResp.Content)

	// 3. Embeddings + Reranker + CitationVerifier
	t.Setenv("THESISLOOM_EMBEDDING_URL", v1Base)
	t.Setenv("THESISLOOM_EMBEDDING_KEY", apiKey)
	t.Setenv("THESISLOOM_EMBEDDING_MODEL", "Qwen3-Embedding")
	t.Setenv("THESISLOOM_RERANK_URL", v1Base)
	t.Setenv("THESISLOOM_RERANK_KEY", apiKey)
	t.Setenv("THESISLOOM_RERANK_MODEL", "Qwen3-Reranker")

	ret := rag.NewHybridRetriever(rag.NewAPIEmbedder(v1Base, apiKey, "Qwen3-Embedding", 384))
	y2025 := 2025
	ret.AddDocument("ADRL-TSC achieves 28.4% lower delay on SUMO-Beijing64 than Fixed-Time.", "doc_live_1", "ADRL-TSC Paper", "paper", &y2025, "", "")
	hits := ret.Search("ADRL-TSC SUMO-Beijing64 28.4%", 1, nil, "hybrid", true)
	if len(hits) != 1 || ret.Embedder.Dim() <= 384 {
		t.Fatalf("expected live embedding dim > 384 and hit, dim=%d hits=%d", ret.Embedder.Dim(), len(hits))
	}
	t.Logf("3. Qwen3-Embedding dim=%d + Qwen3-Reranker hit=%s", ret.Embedder.Dim(), hits[0].DocID)

	// 4. Native tool_calls inside AgentLoop
	reg := tools.BuildDefaultRegistry(tools.BuiltinDeps{Retriever: ret, ProjectRoot: paths.GetActiveProjectRoot()})
	loop := agent.NewAgentLoop(reg, nil, nil, ctxeng.NewConstraintLedger(), nil, func(c context.Context, msgs, tdefs []map[string]any, model string) (*llm.LLMResponse, error) {
		return llm.CallLLM(c, llm.CallRequest{
			Messages: msgs, Tools: tdefs, ToolChoice: "auto", Model: model,
			Provider: "base_url", BaseURL: v1Base, APIKey: apiKey, MaxCompletionTokens: 512, Node: "live_agent_step",
		})
	}, "DeepSeek-V4.1-Flash", "drafting", []string{"query_knowledge_base"}, "live_agent_loop")
	res := loop.Run(ctx, "Use query_knowledge_base once, then call finish with answer containing [cite:doc_live_1].", "Cite ADRL-TSC improvement on SUMO-Beijing64.", nil)
	if res.Status == "" || len(res.ToolObservations) == 0 {
		t.Fatalf("expected AgentLoop tool calls on Tongji API, got %+v", res)
	}
	t.Logf("4. Live AgentLoop status=%s steps=%d obs=%d", res.Status, res.Steps, len(res.ToolObservations))

	// 5. Anthropic compatibility endpoint + Traces check
	aRes := httpclient.TestLLMConnection(context.Background(), anthBase, apiKey, "DeepSeek-V4.1-Flash", "anthropic")
	if ok, _ := aRes["ok"].(bool); !ok {
		t.Logf("5. Anthropic compat note: %+v", aRes)
	} else {
		t.Logf("5. Anthropic compat ok: %q", aRes["reply"])
	}
	spans := observability.ReadTraces("", "tr_live_tongji", 50)
	if len(spans) == 0 {
		t.Fatalf("expected trace spans recorded for tr_live_tongji")
	}
	t.Logf("6. Trace spans recorded: %d", len(spans))
}
