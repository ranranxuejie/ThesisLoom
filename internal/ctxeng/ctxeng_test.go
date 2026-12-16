package ctxeng

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConstraintCompactorReconcilerAndLTM(t *testing.T) {
	tmp := t.TempDir()
	ledger := NewConstraintLedger()
	ledger.IngestTextConstraints("Never fabricate results. Define ADRL-TSC (Adaptive DRL) and cite [cite:doc_core_1].")
	if len(ledger.NegativeConstraints) == 0 || ledger.TerminologyGlossary["ADRL-TSC"] == "" || len(ledger.LockedCitationIDs) != 1 {
		t.Fatalf("ledger extraction failed: %+v", ledger)
	}

	comp := NewContextCompactor(100, 0.40, 2, nil)
	msgs := []map[string]any{
		{"role": "system", "content": "sys"},
		{"role": "user", "content": "Use [cite:doc_core_1] and ADRL-TSC."},
		{"role": "assistant", "content": "okay"},
		{"role": "user", "content": "later 1"},
		{"role": "assistant", "content": "later 2"},
	}
	newMsgs, info := comp.Compact(msgs, ledger, true)
	if compacted, _ := info["compacted"].(bool); !compacted || len(newMsgs) < 4 {
		t.Fatalf("expected compaction, info=%+v", info)
	}
	if !strings.Contains(newMsgs[2]["content"].(string), "doc_core_1") {
		t.Fatalf("expected backfill of doc_core_1 in summary: %s", newMsgs[2]["content"])
	}

	plan := ClassifyDelta("old line", "old line\n### SUB 2.1\nImprove latency plot", []string{"1.1", "2.1", "3.1"}, nil)
	if plan.DeltaType != "local_tweak" || len(plan.AffectedSubIDs) != 1 || plan.AffectedSubIDs[0] != "2.1" {
		t.Fatalf("unexpected reconcile plan: %+v", plan)
	}

	store := NewLongTermMemoryStore(filepath.Join(tmp, ".ltm.json"), 0.55)
	rej := store.UpsertConfirmedRule("Always use passive voice.", "semantic_preference", "voice", false, "user", "p1")
	if rej["ok"] != false {
		t.Fatalf("unconfirmed rule must be rejected")
	}
	acc := store.UpsertConfirmedRule("Always use passive voice in Methods.", "semantic_preference", "voice", true, "user", "p1")
	if acc["ok"] != true {
		t.Fatalf("confirmed rule should persist: %+v", acc)
	}
	_ = os.Remove(store.StorePath)
}
