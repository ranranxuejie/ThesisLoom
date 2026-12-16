package tools

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchemaValidationAndExecutorConcurrency(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)

	reg := NewToolRegistry()
	var concurrent atomic.Int32
	var maxSeen atomic.Int32
	_ = reg.Register(&ToolSpec{
		Name: "fast_read", Description: "read",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"q": map[string]any{"type": "string", "minLength": 2},
			},
			"required": []string{"q"}, "additionalProperties": false,
		},
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			cur := concurrent.Add(1)
			for {
				prev := maxSeen.Load()
				if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(35 * time.Millisecond)
			concurrent.Add(-1)
			return map[string]any{"ok": true, "q": args["q"]}, nil
		},
		Permission: PermissionReadOnly, Idempotent: true, Stages: []string{"all"},
	})

	exec := NewToolExecutor(reg, 4)
	badRes := exec.ExecuteOne(context.Background(), "fast_read", map[string]any{"q": "a"}, "c1")
	if badRes.OK || badRes.ErrorType != "schema_validation_error" {
		t.Fatalf("expected schema_validation_error, got %+v", badRes)
	}

	batch := exec.ExecuteBatch(context.Background(), []CallSpec{
		{ID: "1", Name: "fast_read", Arguments: map[string]any{"q": "alpha"}},
		{ID: "2", Name: "fast_read", Arguments: map[string]any{"q": "beta"}},
		{ID: "3", Name: "fast_read", Arguments: map[string]any{"q": "gamma"}},
	})
	if len(batch) != 3 || !batch[0].OK || !batch[1].OK || !batch[2].OK {
		t.Fatalf("expected all 3 batch calls ok: %+v", batch)
	}
	if maxSeen.Load() < 2 {
		t.Fatalf("expected concurrent execution, maxSeen=%d", maxSeen.Load())
	}

	if _, err := ResolveSandboxedProjectPath("../../etc/passwd", tmp); err == nil {
		t.Fatalf("expected sandbox escape error")
	}
}
