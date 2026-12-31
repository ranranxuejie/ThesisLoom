package llm

import "testing"

func TestNormalizeThinkingDepthAndFallback(t *testing.T) {
	cases := map[string]string{
		"":        "",
		"OFF":     "off",
		"Low":     "low",
		"medium":  "medium",
		"HIGH":    "high",
		"max":     "max",
		"xhigh":   "max",
		"unknown": "",
	}
	for in, want := range cases {
		if got := NormalizeThinkingDepth(in); got != want {
			t.Fatalf("NormalizeThinkingDepth(%q) = %q, want %q", in, got, want)
		}
	}
	cands := openAIReasoningCandidates("max")
	if len(cands) != 3 || cands[0] != "xhigh" || cands[1] != "high" || cands[2] != "" {
		t.Fatalf("unexpected max candidates: %v", cands)
	}
	if !isReasoningParamRejected(400, `{"error":"Unknown parameter: reasoning_effort"}`) {
		t.Fatalf("expected 400 unknown reasoning_effort to trigger graceful fallback")
	}
	if isReasoningParamRejected(401, `{"error":"invalid api key"}`) {
		t.Fatalf("401 must not trigger reasoning fallback")
	}
}
