package tools

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/rag"
)

type ToolPermission string

const (
	PermissionReadOnly      ToolPermission = "read_only"
	PermissionWrite         ToolPermission = "write"
	PermissionHighRiskWrite ToolPermission = "high_risk_write"
)

type ToolHandler func(ctx context.Context, args map[string]any) (any, error)

type ToolSpec struct {
	Name           string
	Description    string
	Parameters     map[string]any
	Handler        ToolHandler
	Permission     ToolPermission
	TimeoutSeconds float64
	Idempotent     bool
	Stages         []string
	Tags           []string
	MaxOutputChars int
}

func (s *ToolSpec) ToOpenAISchema() map[string]any {
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        s.Name,
			"description": s.Description,
			"parameters":  s.Parameters,
		},
	}
}

func (s *ToolSpec) ToAnthropicSchema() map[string]any {
	return map[string]any{
		"name":         s.Name,
		"description":  s.Description,
		"input_schema": s.Parameters,
	}
}

func (s *ToolSpec) ToMCPSchema() map[string]any {
	return map[string]any{
		"name":        s.Name,
		"description": s.Description,
		"inputSchema": s.Parameters,
		"annotations": map[string]any{
			"readOnlyHint":   s.Permission == PermissionReadOnly,
			"idempotentHint": s.Idempotent,
			"stages":         append([]string{}, s.Stages...),
		},
	}
}

type ToolRegistry struct {
	mu    sync.RWMutex
	tools map[string]*ToolSpec
	order []string
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: make(map[string]*ToolSpec)}
}

func (r *ToolRegistry) Register(spec *ToolSpec) error {
	if spec == nil || strings.TrimSpace(spec.Name) == "" {
		return errors.New("ToolSpec.Name must be non-empty")
	}
	name := strings.TrimSpace(spec.Name)
	spec.Name = name
	if spec.Permission == "" {
		spec.Permission = PermissionReadOnly
	}
	if spec.TimeoutSeconds <= 0 {
		spec.TimeoutSeconds = 30.0
	}
	if len(spec.Stages) == 0 {
		spec.Stages = []string{"all"}
	}
	if spec.MaxOutputChars <= 0 {
		spec.MaxOutputChars = 6000
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; !exists {
		r.order = append(r.order, name)
	}
	r.tools[name] = spec
	return nil
}

func (r *ToolRegistry) Get(name string) *ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.tools[strings.TrimSpace(name)]
}

func (r *ToolRegistry) ListSpecs(stage string, names []string, query string, maxTools int) []*ToolSpec {
	r.mu.RLock()
	specs := make([]*ToolSpec, 0, len(r.order))
	for _, nm := range r.order {
		if sp, ok := r.tools[nm]; ok {
			specs = append(specs, sp)
		}
	}
	r.mu.RUnlock()

	if names != nil {
		allowed := make(map[string]bool, len(names))
		for _, n := range names {
			allowed[strings.TrimSpace(n)] = true
		}
		filtered := specs[:0]
		for _, sp := range specs {
			if allowed[sp.Name] {
				filtered = append(filtered, sp)
			}
		}
		specs = filtered
	}
	if strings.TrimSpace(stage) != "" {
		st := strings.ToLower(strings.TrimSpace(stage))
		var filtered []*ToolSpec
		for _, sp := range specs {
			hasStage := false
			for _, x := range sp.Stages {
				lx := strings.ToLower(x)
				if lx == "all" || lx == st {
					hasStage = true
					break
				}
			}
			if hasStage {
				filtered = append(filtered, sp)
			}
		}
		specs = filtered
	}
	if strings.TrimSpace(query) != "" {
		toks := make(map[string]bool)
		for _, t := range rag.TokenizeMixed(query) {
			if len([]rune(t)) > 1 || ([]rune(t)[0] > 127) {
				toks[t] = true
			}
		}
		scoreFn := func(sp *ToolSpec) int {
			hay := strings.ToLower(sp.Name + " " + sp.Description + " " + strings.Join(sp.Tags, " "))
			sc := 0
			for tok := range toks {
				if strings.Contains(hay, tok) {
					sc++
				}
			}
			return sc
		}
		sort.SliceStable(specs, func(i, j int) bool { return scoreFn(specs[i]) > scoreFn(specs[j]) })
	}
	if maxTools > 0 && len(specs) > maxTools {
		specs = specs[:maxTools]
	}
	return specs
}

func (r *ToolRegistry) ExportMCPTools(stage, query string) []map[string]any {
	specs := r.ListSpecs(stage, nil, query, 0)
	out := make([]map[string]any, len(specs))
	for i, sp := range specs {
		out[i] = sp.ToMCPSchema()
	}
	return out
}

func (s *ToolSpec) TimeoutDuration() time.Duration {
	if s.TimeoutSeconds <= 0.1 {
		return 100 * time.Millisecond
	}
	return time.Duration(s.TimeoutSeconds * float64(time.Second))
}
