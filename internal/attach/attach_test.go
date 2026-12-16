package attach

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/llm"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	return NewStore("attach_demo"), root
}

// unreachableLLM 指向必然拒连的本地端口，让 describe 快速回退到确定性启发式。
func unreachableLLM() llm.CallRequest {
	return llm.CallRequest{
		Provider: "base_url", BaseURL: "http://127.0.0.1:1/v1",
		APIKey: "test", Model: "stub-model",
	}
}

func TestUploadListTextAndDelete(t *testing.T) {
	store, root := newTestStore(t)
	body := []byte("# 数据说明\n\nCWRU 数据集按 6:2:2 划分，基线准确率 91.4%。\n\n| 方法 | Acc |\n| --- | --- |\n| CNN | 91.4% |\n")
	att, err := store.Add("data_notes.md", body)
	if err != nil {
		t.Fatalf("add attachment: %v", err)
	}
	if att.ID == "" || !strings.HasPrefix(att.ID, "att_") {
		t.Fatalf("附件 id 形状异常: %q", att.ID)
	}
	if att.Status != "ready" || att.Kind != "md" || att.Ext != ".md" {
		t.Fatalf("附件元数据异常: %+v", att)
	}
	if att.Chars == 0 || att.Size != int64(len(body)) {
		t.Fatalf("字数/字节数异常: chars=%d size=%d", att.Chars, att.Size)
	}
	// 落盘文件 + index.json 都在项目 inputs/attachments 下
	filePath := filepath.Join(root, "projects", "attach_demo", "inputs", "attachments", "files", att.ID+".md")
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("附件原文件未落盘: %v", err)
	}
	idxPath := filepath.Join(root, "projects", "attach_demo", "inputs", "attachments", "index.json")
	if _, err := os.Stat(idxPath); err != nil {
		t.Fatalf("index.json 未写出: %v", err)
	}

	// 相同内容去重
	again, err := store.Add("copy.md", body)
	if err != nil {
		t.Fatalf("dedupe add: %v", err)
	}
	if again.ID != att.ID {
		t.Fatalf("相同内容应复用同一条目，%s != %s", again.ID, att.ID)
	}
	if got := len(store.List()); got != 1 {
		t.Fatalf("列表应只有 1 条，实际 %d", got)
	}

	// 按 id 取正文
	text, ok := store.TextByID(att.ID)
	if !ok || !strings.Contains(text, "91.4%") {
		t.Fatalf("TextByID 未取到正文: ok=%v text=%q", ok, text)
	}

	// 删除后文件、正文缓存、索引条目都应消失
	if !store.Delete(att.ID) {
		t.Fatalf("删除附件失败")
	}
	if len(store.List()) != 0 {
		t.Fatalf("删除后列表应为空")
	}
	if _, ok := store.TextByID(att.ID); ok {
		t.Fatalf("删除后不应再取到正文")
	}
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("删除后原文件应被移除: %v", err)
	}
}

func TestDescribeFallsBackWhenLLMUnavailable(t *testing.T) {
	store, _ := newTestStore(t)
	att, err := store.Add("dataset.md", []byte("# Dataset\n\n表 3 给出 CWRU 数据集划分与基线准确率 91.4%，图 2 为混淆矩阵。\n"))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	// LLM 不可达：Describe 必须降级为确定性定位描述，而不是返回错误
	p := store.Describe(context.Background(), att, unreachableLLM(), "stub-model")
	if strings.TrimSpace(p.Summary) == "" {
		t.Fatalf("降级定位描述不应为空: %+v", p)
	}
	if len(p.Tags) == 0 {
		t.Fatalf("降级定位描述应带兜底标签: %+v", p)
	}
	if p.Confidence <= 0 {
		t.Fatalf("降级定位描述应有置信度: %+v", p)
	}
	if len(p.Locators) == 0 {
		t.Fatalf("应抽取到表/图/小节等定位点: %+v", p)
	}
	if err := store.SetPositioning(att, p); err != nil {
		t.Fatalf("set positioning: %v", err)
	}
	got, ok := store.Get(att.ID)
	if !ok || got.Positioning == nil || got.Positioning.Summary == "" {
		t.Fatalf("定位描述未持久化: %+v", got)
	}
	if len(got.Tags) == 0 {
		t.Fatalf("定位描述里的标签应同步到附件: %+v", got)
	}
	if got.UpdatedAt == "" {
		t.Fatalf("元数据更新应记录 updated_at")
	}
}

func TestMarkUsedDedupesAndCaps(t *testing.T) {
	store, _ := newTestStore(t)
	att, err := store.Add("notes.txt", []byte("参考材料：实验设置与随机种子。"))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if !store.MarkUsed(att.ID, "section:intro") {
		t.Fatalf("MarkUsed 首次应成功")
	}
	store.MarkUsed(att.ID, "section:intro")
	store.MarkUsed(att.ID, "section:method")
	got, _ := store.Get(att.ID)
	if len(got.UsedBy) != 2 {
		t.Fatalf("used_by 应去重为 2 条，实际 %v", got.UsedBy)
	}
	for i := 0; i < 30; i++ {
		store.MarkUsed(att.ID, "task:"+strings.Repeat("x", i+1))
	}
	got, _ = store.Get(att.ID)
	if len(got.UsedBy) > 20 {
		t.Fatalf("used_by 应封顶 20 条，实际 %d", len(got.UsedBy))
	}
	if store.MarkUsed(got.ID, "   ") {
		t.Fatalf("空白 ref 不应写入 used_by")
	}
	got, _ = store.Get(att.ID)
	if len(got.UsedBy) > 20 {
		t.Fatalf("空白 ref 不应增加 used_by")
	}
}

func TestManualMetaUpdate(t *testing.T) {
	store, _ := newTestStore(t)
	att, err := store.Add("manual.md", []byte("手工维护的参考材料。"))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	att.Summary = "人工摘要：这份材料说明数据集划分。"
	att.Tags = []string{"数据集", "划分"}
	att.Positioning = &Positioning{
		Summary: "写 4.1 实验设置时传入",
		Kind:    "data",
		UseFor:  []string{"实验设置"},
		Locators: []Locator{
			{Kind: "table", Label: "Table 3", Quote: "CWRU 划分"},
		},
		Confidence: 0.9,
	}
	if err := store.Update(att); err != nil {
		t.Fatalf("update meta: %v", err)
	}
	got, ok := store.Get(att.ID)
	if !ok {
		t.Fatalf("附件丢失")
	}
	if got.Summary != att.Summary || len(got.Tags) != 2 {
		t.Fatalf("人工编辑的摘要/标签未保存: %+v", got)
	}
	if got.Positioning == nil || len(got.Positioning.Locators) != 1 || got.Positioning.Locators[0].Label != "Table 3" {
		t.Fatalf("人工编辑的定位点未保存: %+v", got.Positioning)
	}
}
