package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/auth"
	"thesisloom/internal/events"
	"thesisloom/internal/graph"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
	"thesisloom/internal/publish"
)

type RuntimeOverrides struct {
	Provider            string               `json:"provider,omitempty"`
	BaseURL             string               `json:"base_url,omitempty"`
	APIKey              string               `json:"api_key,omitempty"`
	Model               string               `json:"model,omitempty"`
	WorkerModel         string               `json:"worker_model,omitempty"`
	ReviewerModel       string               `json:"reviewer_model,omitempty"`
	FastModel           string               `json:"fast_model,omitempty"`
	EmbedModel          string               `json:"embed_model,omitempty"`
	RerankModel         string               `json:"rerank_model,omitempty"`
	ThinkingDepth       string               `json:"thinking_depth,omitempty"`
	MeetingParticipants []MeetingParticipant `json:"meeting_participants,omitempty"`
}

// DefaultLeadModel 是 planner 角色的最终兜底模型。
const DefaultLeadModel = "DeepSeek-V4.1-Flash"

type Manager struct {
	Events *events.Bus

	mu         sync.Mutex
	projLocks  map[string]*sync.Mutex
	activeRuns map[string]context.CancelFunc
}

func NewManager() *Manager {
	return &Manager{
		Events:     events.NewBus(),
		projLocks:  make(map[string]*sync.Mutex),
		activeRuns: make(map[string]context.CancelFunc),
	}
}

var DefaultManager = NewManager()

func (m *Manager) projectLock(slug string) *sync.Mutex {
	safe := paths.SafeProjectName(slug)
	m.mu.Lock()
	defer m.mu.Unlock()
	lk := m.projLocks[safe]
	if lk == nil {
		lk = &sync.Mutex{}
		m.projLocks[safe] = lk
	}
	return lk
}

func (m *Manager) WithBlackboard(slug string, fn func(bb *Blackboard) error) (*Blackboard, error) {
	lk := m.projectLock(slug)
	lk.Lock()
	defer lk.Unlock()

	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	if fn != nil {
		if err := fn(bb); err != nil {
			return bb, err
		}
		if err := SaveBlackboard(bb); err != nil {
			return bb, err
		}
	}
	return bb, nil
}

func (m *Manager) registerRun(slug string) (context.Context, context.CancelFunc) {
	safe := paths.SafeProjectName(slug)
	m.mu.Lock()
	if prev, ok := m.activeRuns[safe]; ok && prev != nil {
		prev()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.activeRuns[safe] = cancel
	m.mu.Unlock()
	return ctx, func() {
		cancel()
		m.mu.Lock()
		delete(m.activeRuns, safe)
		m.mu.Unlock()
	}
}

func (m *Manager) CancelRun(slug string) bool {
	safe := paths.SafeProjectName(slug)
	m.mu.Lock()
	cancel, ok := m.activeRuns[safe]
	if ok && cancel != nil {
		delete(m.activeRuns, safe)
	}
	m.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		m.Events.Publish(events.Event{
			Project: safe, Type: "run_cancelled", Agent: "lead_architect", Message: "已由用户中断当前执行",
		})
		return true
	}
	return false
}

func (m *Manager) IsRunning(slug string) bool {
	safe := paths.SafeProjectName(slug)
	m.mu.Lock()
	_, ok := m.activeRuns[safe]
	m.mu.Unlock()
	return ok
}

// ResolveModelRoles 解析「双模型指挥」的两个角色模型：
//   - planner（规划）= Lead Architect 对话循环 / 工具决策 / 任务拆解；
//   - executor（执行）= 并行写作 / 局部补丁 / 图表 / 审稿 / 卡片抽取 / 压缩摘要。
//
// 取值顺序：运行时覆盖 ov → 写作配置 profile.ModelRouting → 项目 inputs.json，
// 逐级回落；executor 缺失时按 worker_model → fast_model → lead_model 兜底。
// 返回的 baseReq.Model 已设为 planner 模型，调用方只需按角色覆盖 req.Model。
func (m *Manager) ResolveModelRoles(slug string, ov RuntimeOverrides) (leadModel, workerModel string, baseReq llm.CallRequest, eff profile.WritingProfile) {
	globalProf := profile.LoadGlobal()
	eff = globalProf
	if bb, err := LoadBlackboard(slug); err == nil && bb != nil {
		eff = profile.Merge(globalProf, bb.ProfileOverride)
	}
	inputs := readProjectInputsConfig(slug)
	baseReq = resolveRuntimeConnection(ov, inputs)
	activeProf := activeModelProfile()
	profLead, profWorker, profFast := "", "", ""
	if activeProf != nil {
		profLead = strings.TrimSpace(activeProf.LeadModel)
		profWorker = strings.TrimSpace(activeProf.WorkerModel)
		profFast = strings.TrimSpace(activeProf.FastModel)
	}

	// planner：planner 模型为空时回落 profile → inputs → 全局激活模型配置档 → 内置默认
	leadModel = firstNonEmptyStr(
		ov.Model,
		eff.ModelRouting.LeadModel,
		inputsStr(inputs, "lead_model"),
		inputsStr(inputs, "model"),
		profLead,
		DefaultLeadModel,
	)
	// executor：worker_model 为空 → fast_model → 全局激活模型配置档 → lead_model。
	workerModel = firstNonEmptyStr(
		ov.WorkerModel,
		ov.FastModel,
		eff.ModelRouting.WorkerModel,
		eff.ModelRouting.FastModel,
		inputsStr(inputs, "worker_model"),
		inputsStr(inputs, "fast_model"),
		profWorker,
		profFast,
		leadModel,
	)
	baseReq.Model = leadModel
	baseReq.ThinkingDepth = firstNonEmptyStr(
		ov.ThinkingDepth,
		inputsStr(inputs, "thinking_depth"),
		appcfg.Load().ThinkingDepth,
	)
	return leadModel, workerModel, baseReq, eff
}

// ResolveRuntimeLLMConfig 保留旧签名（其它调用点仍在使用），内部走 ResolveModelRoles，
// 返回 planner 模型作为默认 req.Model。
func (m *Manager) ResolveRuntimeLLMConfig(slug string, ov RuntimeOverrides) (llm.CallRequest, profile.WritingProfile, string) {
	leadModel, _, baseReq, eff := m.ResolveModelRoles(slug, ov)
	return baseReq, eff, leadModel
}

// ModelRoutingView 是模型路由的最终生效视图（三模型分工：规划 / 执行 / 审稿）。
type ModelRoutingView struct {
	LeadModel     string `json:"lead_model"`
	WorkerModel   string `json:"worker_model"`
	ReviewerModel string `json:"reviewer_model,omitempty"`
	FastModel     string `json:"fast_model"`
	EmbedModel    string `json:"embed_model"`
	RerankModel   string `json:"rerank_model"`
}

// ResolveReviewerModel 解析用于多视角对抗盲审的专用模型（缺省回落至规划模型/执行模型）。
func (m *Manager) ResolveReviewerModel(slug string, ov RuntimeOverrides) string {
	leadModel, workerModel, _, eff := m.ResolveModelRoles(slug, ov)
	inputs := readProjectInputsConfig(slug)
	profRev := ""
	if active := activeModelProfile(); active != nil {
		profRev = strings.TrimSpace(active.ReviewerModel)
	}
	return firstNonEmptyStr(
		ov.ReviewerModel,
		eff.ModelRouting.ReviewerModel,
		inputsStr(inputs, "reviewer_model"),
		profRev,
		leadModel,
		workerModel,
	)
}

// EffectiveModelRouting 解析并返回全部角色模型的最终生效值。
func (m *Manager) EffectiveModelRouting(slug string, ov RuntimeOverrides) ModelRoutingView {
	leadModel, workerModel, _, eff := m.ResolveModelRoles(slug, ov)
	inputs := readProjectInputsConfig(slug)
	profRev := ""
	if active := activeModelProfile(); active != nil {
		profRev = strings.TrimSpace(active.ReviewerModel)
	}
	reviewerModel := firstNonEmptyStr(
		ov.ReviewerModel,
		eff.ModelRouting.ReviewerModel,
		inputsStr(inputs, "reviewer_model"),
		profRev,
	)
	fastModel := firstNonEmptyStr(
		ov.FastModel,
		eff.ModelRouting.FastModel,
		inputsStr(inputs, "fast_model"),
		leadModel,
	)
	return ModelRoutingView{
		LeadModel:     leadModel,
		WorkerModel:   workerModel,
		ReviewerModel: reviewerModel,
		FastModel:     fastModel,
		EmbedModel: firstNonEmptyStr(
			ov.EmbedModel,
			eff.ModelRouting.EmbedModel,
			inputsStr(inputs, "embed_model"),
		),
		RerankModel: firstNonEmptyStr(
			ov.RerankModel,
			eff.ModelRouting.RerankModel,
			inputsStr(inputs, "rerank_model"),
		),
	}
}

// readProjectInputsConfig 读取项目 inputs.json（剥 UTF-8 BOM），失败返回空 map。
func readProjectInputsConfig(slug string) map[string]any {
	p := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), "inputs", "inputs.json")
	txt, err := paths.ReadFileText(p)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if json.Unmarshal([]byte(txt), &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// inputsStr 按顺序取 inputs.json 中第一个非空字符串值。
func inputsStr(inputs map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := inputs[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// firstNonEmptyStr 返回第一个 trim 后非空的字符串。
func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// activeModelProfile 返回全局 model_profiles.json 中当前激活的配置档（不存在返回 nil）。
func activeModelProfile() *ModelProfile {
	pf := loadModelProfilesFile()
	for i := range pf.Profiles {
		if pf.Profiles[i].ID == pf.ActiveID {
			p := pf.Profiles[i]
			return &p
		}
	}
	if len(pf.Profiles) > 0 {
		p := pf.Profiles[0]
		return &p
	}
	return nil
}

// resolveRuntimeConnection 解析连接参数：ov → inputs.json → 全局激活的 model_profiles.json。
// 公网多用户模式下（THESISLOOM_PUBLIC_MODE=1），严格禁用宿主机本地 Key 回退，必须由访问者自带 API Key。
func resolveRuntimeConnection(ov RuntimeOverrides, inputs map[string]any) llm.CallRequest {
	req := llm.CallRequest{
		Provider: strings.TrimSpace(ov.Provider),
		BaseURL:  strings.TrimSpace(ov.BaseURL),
		APIKey:   strings.TrimSpace(ov.APIKey),
	}
	if auth.IsPublicMode() {
		if llm.IsForbiddenBaseURL(req.BaseURL) {
			req.BaseURL = ""
		}
		return req
	}
	if req.BaseURL == "" {
		req.BaseURL = inputsStr(inputs, "base_url")
	}
	if req.APIKey == "" {
		req.APIKey = inputsStr(inputs, "model_api_key")
	}
	if req.Provider == "" {
		req.Provider = inputsStr(inputs, "model_provider")
	}
	// 已移除的内置测试代理（acai/onrender）不再使用：历史配置命中时按「未配置」处理
	if llm.IsForbiddenBaseURL(req.BaseURL) {
		req.BaseURL = ""
	}
	// 新建项目尚未单独保存接入参数时，自动继承全局激活的模型配置档
	if req.BaseURL == "" || req.APIKey == "" {
		if active := activeModelProfile(); active != nil {
			if req.BaseURL == "" && !llm.IsForbiddenBaseURL(active.BaseURL) {
				req.BaseURL = strings.TrimSpace(active.BaseURL)
			}
			if req.APIKey == "" {
				req.APIKey = strings.TrimSpace(active.APIKey)
			}
			if req.Provider == "" {
				req.Provider = strings.TrimSpace(active.Provider)
			}
		}
	}
	return req
}

func (m *Manager) DecidePatch(slug, patchID, decision string) (*Blackboard, error) {
	dec := strings.ToLower(strings.TrimSpace(decision))
	if dec != "accept" && dec != "reject" {
		return nil, fmt.Errorf("invalid decision: %s", decision)
	}
	var decided SectionPatch
	changed := false
	bb, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		idx := -1
		for i := range bb.Patches {
			if bb.Patches[i].ID == patchID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("patch %s not found", patchID)
		}
		p := &bb.Patches[idx]
		decided = *p
		// 幂等：已经决策过的补丁直接返回当前状态，避免前端拿到 400
		if p.Status != "pending" {
			return nil
		}
		changed = true
		if dec == "reject" {
			p.Status = "rejected"
			m.Events.Publish(events.Event{Project: bb.ProjectSlug, Type: "patch_decided", Message: "已拒绝补丁: " + p.SectionTitle})
			return nil
		}
		// 安全护栏：整节替换时若新内容远短于原文，说明模型只回了摘要/片段，
		// 直接应用会丢正文。拒绝并提示用户先选中片段。
		var curContent string
		for si := range bb.Sections {
			if bb.Sections[si].ID == p.SectionID {
				curContent = strings.TrimSpace(bb.Sections[si].Content)
				break
			}
		}
		beforeLen := len([]rune(strings.TrimSpace(p.Before)))
		afterLen := len([]rune(strings.TrimSpace(p.After)))
		curLen := len([]rune(curContent))
		wholeSectionPatch := beforeLen > 0 && strings.TrimSpace(p.Before) == curContent
		if wholeSectionPatch && beforeLen >= 400 && afterLen*100 < beforeLen*50 {
			return fmt.Errorf("补丁只包含原文的 %d%%（%d/%d 字），整节替换会丢失正文；请在画布中选中要改的片段后再生成补丁", afterLen*100/beforeLen, afterLen, beforeLen)
		}
		// 反向护栏：仅当局部片段补丁返回了接近整节体量（>= 整节 70% 且 > 2400 字）才判为误整节重写，
		// 避免误拦正常的「单句扩写为详实段落」。
		if !wholeSectionPatch && beforeLen > 0 && curLen >= 2500 && afterLen >= curLen*70/100 && afterLen > beforeLen*3 {
			return fmt.Errorf("补丁针对 %d 字的片段却返回了 %d 字（接近整节 %d 字），疑似整节重写；请重新生成只包含该片段替换内容的补丁", beforeLen, afterLen, curLen)
		}
		foundSec := false
		for si := range bb.Sections {
			if bb.Sections[si].ID != p.SectionID {
				continue
			}
			foundSec = true
			secBody := bb.Sections[si].Content
			if strings.TrimSpace(p.Before) != "" {
				if !strings.Contains(secBody, p.Before) {
					// P0 防数据丢失护栏：绝不允许在 Before 失效时用局部片段覆盖整章！
					return fmt.Errorf("补丁已过期（patch stale）：目标章节 %s 中已找不到原文片段，拒绝整节覆盖以防正文丢失；请基于最新正文重新生成补丁", p.SectionTitle)
				}
				idx := strings.Index(secBody, p.Before)
				prefix := secBody[:idx]
				suffix := secBody[idx+len(p.Before):]
				if hasBoundaryDuplication(prefix, p.After, suffix) {
					return fmt.Errorf("补丁边界与上下文重复，直接应用会产生复读句；请重新生成只包含目标片段的补丁")
				}
				bb.Sections[si].Content = prefix + p.After + suffix
			} else if strings.TrimSpace(secBody) == "" {
				bb.Sections[si].Content = p.After
			} else {
				return fmt.Errorf("补丁缺少原文对照（Before 为空）且目标章节已有正文，拒绝覆盖以防正文丢失")
			}
			bb.Sections[si].WordCount = len([]rune(bb.Sections[si].Content))
			bb.Sections[si].Status = "revised"
			bb.Sections[si].UpdatedAt = nowISO()
			bb.DocumentRevision++
			break
		}
		if !foundSec {
			return fmt.Errorf("section %s not found", p.SectionID)
		}
		p.Status = "accepted"
		if p.AnnotationID != "" {
			markAnnotationResolvedIfDone(bb, p.AnnotationID)
		}
		rebuildClaimsAndAudit(bb)
		m.Events.Publish(events.Event{
			Project: bb.ProjectSlug, Type: "patch_decided", Message: "已应用修订补丁: " + p.SectionTitle,
			Data: map[string]any{"patch_id": patchID, "section_id": p.SectionID},
		})
		return nil
	})
	if err != nil {
		return bb, err
	}
	// 情景记忆：记录这次人工决策 + 理由，供后续轮次召回
	if decided.ID != "" && changed {
		kind := "patch_rejected"
		prefix := "拒绝补丁："
		if dec == "accept" {
			kind = "patch_accepted"
			prefix = "采纳补丁："
		}
		m.appendEpisodic(slug, EpisodicEntry{
			Kind:      kind,
			Summary:   prefix + decided.SectionTitle,
			Feedback:  clipText(decided.Rationale, 200),
			SectionID: decided.SectionID,
		})
		// 采纳后刷新该章节的结构化交接与外置缓存，让 Lead 下一步立刻看到最新正文
		if dec == "accept" {
			_, _ = m.refreshHandoff(slug, decided.SectionID)
			if bb != nil {
				m.offloadCompletedSections(slug, bb)
			}
		}
	}
	return bb, nil
}

// hasBoundaryDuplication 检测局部替换文本是否把相邻前文/后文的整段子句重复拼了一遍。
func hasBoundaryDuplication(prefix, after, suffix string) bool {
	af := []rune(strings.TrimSpace(after))
	if len(af) < 24 {
		return false
	}
	pre := strings.TrimSpace(prefix)
	if len([]rune(pre)) >= 20 {
		head := string(af[:20])
		if strings.HasSuffix(pre, head) {
			return true
		}
	}
	suf := strings.TrimSpace(suffix)
	if len([]rune(suf)) >= 20 {
		tail := string(af[len(af)-20:])
		if strings.HasPrefix(suf, tail) {
			return true
		}
	}
	return false
}

func rebuildClaimsAndAudit(bb *Blackboard) {
	secMap := make(map[string]string, len(bb.Sections))
	for _, s := range bb.Sections {
		secMap[s.ID] = s.Content
	}
	combined := CombinedGroundTruthMaterials(bb.ProjectSlug, bb, 120000)
	bb.ClaimGraph = graph.RebuildGraph(secMap, combined, bb.PaperCards)
	bb.ConsistencyIssues = publish.AuditNumericConsistency(secMap, combined)
}

func (m *Manager) StartAsyncAction(slug, action string, params map[string]any, ov RuntimeOverrides) {
	ctx, cleanup := m.registerRun(slug)
	go func() {
		defer cleanup()
		// 双模型指挥：planner 负责规划与复杂批注推理，executor 负责并行写作与翻译
		leadModel, workerModel, baseReq, effProf := m.ResolveModelRoles(slug, ov)
		switch action {
		case "deep_research":
			q, _ := params["query"].(string)
			if strings.TrimSpace(q) == "" {
				if bb, err := LoadBlackboard(slug); err == nil {
					q = bb.Title
				}
			}
			_, _ = m.RunDeepResearchSwarm(ctx, slug, q, 6, true, baseReq, workerModel)
		case "draft_all":
			inst, _ := params["instruction"].(string)
			if strings.TrimSpace(inst) == "" {
				inst = "Draft or update all sections faithfully from provided materials."
			}
			_, _ = m.RunDocumentWriting(ctx, slug, inst, "保留所有实验数字，缺数据标注【待补充】。", nil, nil, effProf, baseReq, workerModel)
		case "write_document":
			goal, _ := params["goal"].(string)
			if strings.TrimSpace(goal) == "" {
				goal = "把还没写的部分补成完整初稿"
			}
			var targets, ids []string
			if raw, ok := params["targets"].([]any); ok {
				for _, x := range raw {
					if s, ok2 := x.(string); ok2 {
						targets = append(targets, s)
					}
				}
			}
			if raw, ok := params["attachment_ids"].([]any); ok {
				for _, x := range raw {
					if s, ok2 := x.(string); ok2 {
						ids = append(ids, s)
					}
				}
			}
			_, _ = m.RunDocumentWriting(ctx, slug, goal, "", targets, ids, effProf, baseReq, workerModel)
		case "peer_review":
			_, _ = m.RunPeerReviewSwarm(ctx, slug, effProf, baseReq, workerModel)
		case "audit":
			_, _ = m.RunAuditWorker(slug)
		case "figure":
			title, _ := params["title"].(string)
			desc, _ := params["description"].(string)
			format, _ := params["format"].(string)
			secID, _ := params["section_id"].(string)
			_, _ = m.RunFigureWorker(ctx, slug, title, desc, format, secID, baseReq, workerModel)
		case "translate":
			lang, _ := params["target_lang"].(string)
			if strings.TrimSpace(lang) == "" {
				lang = "zh"
			}
			force, _ := params["force"].(bool)
			var secIDs []string
			if raw, ok := params["section_ids"].([]any); ok {
				for _, x := range raw {
					if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
						secIDs = append(secIDs, strings.TrimSpace(s))
					}
				}
			}
			_, _ = m.RunContextAwareTranslation(ctx, slug, lang, secIDs, force, baseReq, workerModel)
		case "process_annotations":
			var annIDs []string
			if raw, ok := params["annotation_ids"].([]any); ok {
				for _, x := range raw {
					if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
						annIDs = append(annIDs, strings.TrimSpace(s))
					}
				}
			}
			_, _, _ = m.RunProcessAnnotations(ctx, slug, annIDs, baseReq, leadModel, workerModel)
		}
	}()
}
