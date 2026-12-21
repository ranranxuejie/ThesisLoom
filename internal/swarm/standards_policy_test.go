package swarm

import "testing"

func TestStandardCategoriesAreLazy(t *testing.T) {
	draft := standardCategoriesForText(ModeDrafting, "根据我的实验结果撰写方法章节")
	if !containsString(draft, "writing") {
		t.Fatalf("drafting should include writing standards: %v", draft)
	}
	if containsString(draft, "revision") {
		t.Fatalf("ordinary drafting must not inject the revision framework: %v", draft)
	}
	review := standardCategoriesForText(ModeDrafting, "请帮我审稿并给出改稿意见")
	if !containsString(review, "revision") || !containsString(review, "venue") {
		t.Fatalf("review intent should add revision/venue standards: %v", review)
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
