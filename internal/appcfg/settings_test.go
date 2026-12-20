package appcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func freshWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	Invalidate()
	t.Cleanup(Invalidate)
	return root
}

func TestDefaultSettingsIncludeV33Fields(t *testing.T) {
	freshWorkspace(t)
	d := Default()
	if d.ContextWindowTokens != 1_000_000 {
		t.Fatalf("默认上下文窗口应为 1M，实际 %d", d.ContextWindowTokens)
	}
	if d.MaxOutputTokens != 65_536 {
		t.Fatalf("默认输出上限应为 65536，实际 %d", d.MaxOutputTokens)
	}
	if d.MaxLLMRetries != 3 || d.MaxToolRetries != 3 {
		t.Fatalf("默认重试应为 3/3，实际 %d/%d", d.MaxLLMRetries, d.MaxToolRetries)
	}
	if d.ToolTimeout != 180 {
		t.Fatalf("默认工具超时应为 180s，实际 %d", d.ToolTimeout)
	}
	if d.RetainRatio != 0.20 {
		t.Fatalf("默认保留比例应为 0.20，实际 %v", d.RetainRatio)
	}
	if d.Concurrency != 4 {
		t.Fatalf("默认并发应为 4，实际 %d", d.Concurrency)
	}
	if d.MaxRunTokens != 4_000_000 || d.MaxRunCostUSD != 50 {
		t.Fatalf("默认单轮预算应为 4000000 tokens / 50 USD，实际 %d / %v", d.MaxRunTokens, d.MaxRunCostUSD)
	}
	if d.Theme != "mono-dark" {
		t.Fatalf("默认主题应为暗色 mono-dark，实际 %q", d.Theme)
	}
}

func TestNormalizeKeepsExplicitLightThemeAndFallsBackToDark(t *testing.T) {
	s := Default()
	s.Theme = "mono-light"
	s.Normalize()
	if s.Theme != "mono-light" {
		t.Fatalf("显式亮色主题应保留，实际 %q", s.Theme)
	}

	s.Theme = "unknown"
	s.Normalize()
	if s.Theme != "mono-dark" {
		t.Fatalf("未知主题应回落暗色 mono-dark，实际 %q", s.Theme)
	}
}

func TestLoadWithoutFileReturnsDefaults(t *testing.T) {
	root := freshWorkspace(t)
	got := Load()
	if got.ContextWindowTokens != 1_000_000 {
		t.Fatalf("无 settings.json 时应回落默认 1M，实际 %d", got.ContextWindowTokens)
	}
	if _, err := os.Stat(Path()); !os.IsNotExist(err) {
		t.Fatalf("Load 不应创建 settings.json: %v", err)
	}
	if !strings.HasPrefix(Path(), root) {
		t.Fatalf("settings.json 应位于工作区根：%s 不在 %s 下", Path(), root)
	}
}

func TestSaveAndLoadRoundTripV33Fields(t *testing.T) {
	root := freshWorkspace(t)
	s := Default()
	s.ContextWindowTokens = 200_000
	s.MaxOutputTokens = 4096
	s.CompactionRatio = 0.6
	s.RetainRatio = 0.2
	s.MaxLLMRetries = 1
	s.MaxToolRetries = 3
	s.MaxAgentSteps = 6
	s.RequestTimeout = 150
	s.ToolTimeout = 45
	s.Concurrency = 5
	s.MaxRunTokens = 120_000
	s.MaxRunCostUSD = 1.5
	s.Temperature = 0.7
	if err := Save(s); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	// 文件必须落在工作区根，且是合法 JSON（无 BOM）
	p := filepath.Join(root, "settings.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("settings.json 未写出: %v", err)
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		t.Fatalf("settings.json 不应写 BOM")
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatalf("settings.json 非法 JSON: %v", err)
	}
	for _, key := range []string{"tool_timeout_seconds", "retain_ratio", "max_llm_retries", "max_tool_retries", "max_run_tokens"} {
		if _, ok := probe[key]; !ok {
			t.Fatalf("settings.json 缺少 v3.3 字段 %q: %s", key, string(raw))
		}
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(p); err == nil && st.Mode().Perm() != 0o600 {
			t.Fatalf("settings.json 权限应为 0600，实际 %o", st.Mode().Perm())
		}
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("原子写不应残留 .tmp 文件")
	}

	Invalidate()
	got := Load()
	if got.ContextWindowTokens != 200_000 || got.ToolTimeout != 45 || got.RetainRatio != 0.2 {
		t.Fatalf("回读设置不一致: %+v", got)
	}
	if got.MaxLLMRetries != 1 || got.MaxToolRetries != 3 || got.MaxAgentSteps != 6 {
		t.Fatalf("回读重试/步数不一致: %+v", got)
	}
	if got.Concurrency != 5 || got.MaxRunTokens != 120_000 || got.MaxRunCostUSD != 1.5 {
		t.Fatalf("回读并发/预算不一致: %+v", got)
	}
	if got.RequestTimeout != 150 || got.CompactionRatio != 0.6 || got.Temperature != 0.7 {
		t.Fatalf("回读超时/水位/温度不一致: %+v", got)
	}
}

func TestNormalizeClampsOutOfRangeV33Fields(t *testing.T) {
	cases := []struct {
		name string
		in   Settings
		want func(Settings) bool
		desc string
	}{
		{
			name: "window too small",
			in:   Settings{ContextWindowTokens: 100},
			want: func(s Settings) bool { return s.ContextWindowTokens == 1_000_000 },
			desc: "窗口过小应回落 1M",
		},
		{
			name: "output tokens too large",
			in:   Settings{MaxOutputTokens: 2_000_000},
			want: func(s Settings) bool { return s.MaxOutputTokens == 1_000_000 },
			desc: "输出上限应收敛到 1000000",
		},
		{
			name: "request timeout too small",
			in:   Settings{RequestTimeout: 3},
			want: func(s Settings) bool { return s.RequestTimeout == Default().RequestTimeout },
			desc: "模型超时过小应回落默认",
		},
		{
			name: "tool timeout too large",
			in:   Settings{ToolTimeout: 9999},
			want: func(s Settings) bool { return s.ToolTimeout == 1800 },
			desc: "工具超时应收敛到 1800",
		},
		{
			name: "retain ratio out of range",
			in:   Settings{RetainRatio: 9},
			want: func(s Settings) bool { return s.RetainRatio == Default().RetainRatio },
			desc: "保留比例越界应回落默认",
		},
		{
			name: "concurrency too large",
			in:   Settings{Concurrency: 99},
			want: func(s Settings) bool { return s.Concurrency == 16 },
			desc: "并发度应收敛到 16",
		},
		{
			name: "agent steps too large",
			in:   Settings{MaxAgentSteps: 999},
			want: func(s Settings) bool { return s.MaxAgentSteps == 200 },
			desc: "步数应收敛到 200",
		},
		{
			name: "llm retries too large",
			in:   Settings{MaxLLMRetries: 99},
			want: func(s Settings) bool { return s.MaxLLMRetries == 5 },
			desc: "模型重试应收敛到 5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			freshWorkspace(t)
			s := Default()
			// 只覆盖被测字段，其余保持默认，避免相互影响
			switch tc.name {
			case "window too small":
				s.ContextWindowTokens = tc.in.ContextWindowTokens
			case "output tokens too large":
				s.MaxOutputTokens = tc.in.MaxOutputTokens
			case "request timeout too small":
				s.RequestTimeout = tc.in.RequestTimeout
			case "tool timeout too large":
				s.ToolTimeout = tc.in.ToolTimeout
			case "retain ratio out of range":
				s.RetainRatio = tc.in.RetainRatio
			case "concurrency too large":
				s.Concurrency = tc.in.Concurrency
			case "agent steps too large":
				s.MaxAgentSteps = tc.in.MaxAgentSteps
			case "llm retries too large":
				s.MaxLLMRetries = tc.in.MaxLLMRetries
			}
			s.Normalize()
			if !tc.want(s) {
				t.Fatalf("%s: 归一化失败 %+v", tc.desc, s)
			}
		})
	}
}

func TestSaveKeepsUnknownKeys(t *testing.T) {
	root := freshWorkspace(t)
	// 模拟旧版本/其它模块写入的额外键（外观、记忆开关等）
	raw := `{"theme":"mono-dark","font_scale":1.3,"context_window_tokens":500000}`
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(raw), 0o600); err != nil {
		t.Fatalf("write seed settings: %v", err)
	}
	Invalidate()
	s := Load()
	if s.ContextWindowTokens != 500_000 {
		t.Fatalf("应读到旧字段 context_window_tokens=500000，实际 %d", s.ContextWindowTokens)
	}
	s.MaxToolRetries = 4
	if err := Save(s); err != nil {
		t.Fatalf("save: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	var probe map[string]any
	if err := json.Unmarshal(data, &probe); err != nil {
		t.Fatalf("非法 JSON: %v", err)
	}
	if probe["theme"] != "mono-dark" {
		t.Fatalf("Save 不应丢掉未知键 theme: %s", string(data))
	}
	if _, ok := probe["font_scale"]; !ok {
		t.Fatalf("Save 不应丢掉未知键 font_scale: %s", string(data))
	}
}
