package swarm

import "testing"

func TestStandardCategoriesAreLazy(t *testing.T) {
	draft := standardCategoriesForText(ModeDrafting, "根据我的实验结果撰写方法章节")
	if !containsString(draft, "writing") {
		t.Fatalf("drafting should include writing standards: %v", draft)
	}
	for _, want := range []string{"method", "logic", "evidence", "style", "integrity"} {
		if !containsString(draft, want) {
			t.Fatalf("method drafting should include %s: %v", want, draft)
		}
	}
	if containsString(draft, "revision") {
		t.Fatalf("ordinary drafting must not inject the revision framework: %v", draft)
	}
	review := standardCategoriesForText(ModeDrafting, "请帮我审稿并给出改稿意见")
	if !containsString(review, "revision") || !containsString(review, "venue") {
		t.Fatalf("review intent should add revision/venue standards: %v", review)
	}
	for _, want := range []string{"abstract", "intro", "related", "method", "results", "discussion", "conclusion"} {
		if !containsString(review, want) {
			t.Fatalf("whole-manuscript review should include %s: %v", want, review)
		}
	}
}

func TestStandardCategoriesForSections(t *testing.T) {
	cases := []struct {
		text string
		want []string
		deny []string
	}{
		{"请重写摘要和标题，突出核心贡献", []string{"abstract"}, []string{"method", "results"}},
		{"写引言，说明研究缺口与贡献", []string{"intro"}, []string{"abstract", "results"}},
		{"写相关工作，按机制轴综述文献", []string{"related"}, []string{"method", "conclusion"}},
		{"写方法章节，说明模型与公式", []string{"method"}, []string{"abstract", "conclusion"}},
		{"写实验结果和消融分析", []string{"results"}, []string{"intro", "conclusion"}},
		{"写讨论与局限，解释结果的意义", []string{"discussion"}, []string{"method", "related"}},
		{"写结论，回答引言的问题", []string{"conclusion"}, []string{"related", "method"}},
		{"撰写完整初稿，覆盖所有章节", []string{"abstract", "intro", "related", "method", "results", "discussion", "conclusion"}, nil},
	}
	for _, tc := range cases {
		got := standardCategoriesForText(ModeDrafting, tc.text)
		for _, want := range tc.want {
			if !containsString(got, want) {
				t.Fatalf("%q should include %s: %v", tc.text, want, got)
			}
		}
		for _, deny := range tc.deny {
			if containsString(got, deny) {
				t.Fatalf("%q should not include %s: %v", tc.text, deny, got)
			}
		}
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
