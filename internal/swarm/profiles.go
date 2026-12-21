package swarm

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/auth"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
)

// profiles.go —— 多套 API 配置的保存与切换。
//
// 配置文件：<workspace>/model_profiles.json（含密钥，权限 0600，原子写，UTF-8 无 BOM）。
// 只允许两类端点：DeepSeek 官方 与 用户自备的 OpenAI 兼容端点（见 llm.NormalizeBaseURL）。

const modelProfilesFileName = "model_profiles.json"

// ModelProfile 是一套可保存、可随时切换的 API 配置。
type ModelProfile struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"` // deepseek | openai_compat
	BaseURL       string `json:"base_url"`
	APIKey        string `json:"api_key"`
	LeadModel     string `json:"lead_model"`
	WorkerModel   string `json:"worker_model"`
	ReviewerModel string `json:"reviewer_model,omitempty"`
	FastModel     string `json:"fast_model,omitempty"`
	UpdatedAt     string `json:"updated_at"`
}

// ModelRouting 是激活配置后写入项目的模型路由快照（与 ModelRoutingView 同形）。
type ModelRouting = ModelRoutingView

// modelProfilesFile 是磁盘上的配置档集合。
type modelProfilesFile struct {
	ActiveID string         `json:"active_id"`
	Profiles []ModelProfile `json:"profiles"`
}

// ModelProfilesPath 返回配置档文件路径。
func ModelProfilesPath() string {
	return filepath.Join(paths.WorkspaceRoot(), modelProfilesFileName)
}

// loadModelProfilesFile 读取配置档文件（剥 BOM）；文件缺失或损坏时返回空集合。
func loadModelProfilesFile() modelProfilesFile {
	f := modelProfilesFile{Profiles: []ModelProfile{}}
	txt, err := paths.ReadFileText(ModelProfilesPath())
	if err != nil {
		return f
	}
	if err := json.Unmarshal([]byte(txt), &f); err != nil {
		return modelProfilesFile{Profiles: []ModelProfile{}}
	}
	if f.Profiles == nil {
		f.Profiles = []ModelProfile{}
	}
	return f
}

// saveModelProfilesFile 原子写回配置档文件（0600，UTF-8 无 BOM）。
func saveModelProfilesFile(f modelProfilesFile) error {
	if f.Profiles == nil {
		f.Profiles = []ModelProfile{}
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 model_profiles.json 失败: %w", err)
	}
	p := ModelProfilesPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("写入 model_profiles.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("替换 model_profiles.json 失败: %w", err)
	}
	// Windows 上 os.WriteFile 的 0600 会被忽略，替换后再显式收紧一次权限
	_ = os.Chmod(p, 0o600)
	return nil
}

// ListModelProfiles 返回当前激活的配置 ID 与全部配置档。
func (m *Manager) ListModelProfiles() (string, []ModelProfile) {
	f := loadModelProfilesFile()
	out := make([]ModelProfile, len(f.Profiles))
	copy(out, f.Profiles)
	return f.ActiveID, out
}

// UpsertModelProfile 新增或更新一套配置：id 为空则生成 prof_<nano>；
// 同 id 更新时 APIKey 为空表示保留旧密钥；provider/base_url 走统一准入校验。
func (m *Manager) UpsertModelProfile(p ModelProfile) (ModelProfile, error) {
	canon, err := llm.CanonicalProvider(p.Provider)
	if err != nil {
		return ModelProfile{}, err
	}
	baseURL, err := llm.NormalizeBaseURL(canon, p.BaseURL)
	if err != nil {
		return ModelProfile{}, err
	}

	f := loadModelProfilesFile()
	id := strings.TrimSpace(p.ID)
	idx := -1
	if id != "" {
		for i := range f.Profiles {
			if f.Profiles[i].ID == id {
				idx = i
				break
			}
		}
	}
	if id == "" {
		id = fmt.Sprintf("prof_%d", time.Now().UnixNano())
	}

	apiKey := strings.TrimSpace(p.APIKey)
	if auth.IsPublicMode() {
		apiKey = ""
	} else if apiKey == "" && idx >= 0 {
		// 前端只会回显掩码，空密钥代表「不修改」
		apiKey = f.Profiles[idx].APIKey
	}
	saved := ModelProfile{
		ID:            id,
		Name:          strings.TrimSpace(p.Name),
		Provider:      canon,
		BaseURL:       baseURL,
		APIKey:        apiKey,
		LeadModel:     strings.TrimSpace(p.LeadModel),
		WorkerModel:   strings.TrimSpace(p.WorkerModel),
		ReviewerModel: strings.TrimSpace(p.ReviewerModel),
		FastModel:     strings.TrimSpace(p.FastModel),
		UpdatedAt:     nowISO(),
	}
	if saved.Name == "" {
		saved.Name = profileHostName(saved.BaseURL)
	}
	if idx >= 0 {
		f.Profiles[idx] = saved
	} else {
		f.Profiles = append(f.Profiles, saved)
	}
	if err := saveModelProfilesFile(f); err != nil {
		return ModelProfile{}, err
	}
	return saved, nil
}

// DeleteModelProfile 删除一套配置；若删的是当前激活项，同时清空 active_id。
func (m *Manager) DeleteModelProfile(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	f := loadModelProfilesFile()
	kept := make([]ModelProfile, 0, len(f.Profiles))
	removed := false
	for _, p := range f.Profiles {
		if p.ID == id {
			removed = true
			continue
		}
		kept = append(kept, p)
	}
	if !removed {
		return false
	}
	f.Profiles = kept
	if f.ActiveID == id {
		f.ActiveID = ""
	}
	if err := saveModelProfilesFile(f); err != nil {
		return false
	}
	return true
}

// ActivateModelProfile 把指定配置写入项目 inputs.json，同步全局写作配置的模型路由，
// 并把 active_id 写回 model_profiles.json。
func (m *Manager) ActivateModelProfile(project, id string) (ModelRouting, error) {
	id = strings.TrimSpace(id)
	f := loadModelProfilesFile()
	idx := -1
	for i := range f.Profiles {
		if f.Profiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ModelRouting{}, fmt.Errorf("配置 %q 不存在", id)
	}
	target := f.Profiles[idx]

	slug := paths.SafeProjectName(project)
	inputs := readProjectInputsConfig(slug)
	// 运行时统一走 OpenAI 兼容通道（DeepSeek 官方同样是 OpenAI 兼容接口）
	inputs["model_provider"] = "base_url"
	inputs["base_url"] = target.BaseURL
	if auth.IsPublicMode() {
		delete(inputs, "model_api_key")
	} else {
		inputs["model_api_key"] = target.APIKey
	}
	inputs["lead_model"] = target.LeadModel
	inputs["model"] = target.LeadModel
	inputs["worker_model"] = target.WorkerModel
	inputs["reviewer_model"] = target.ReviewerModel
	inputs["fast_model"] = target.FastModel
	if err := WriteProjectInputsConfig(slug, inputs); err != nil {
		return ModelRouting{}, err
	}

	// 同步全局路由：profile 的优先级高于项目 inputs.json，必须覆盖成同一套值，
	// 否则切换配置后旧的全局路由会继续生效。
	gp := profile.LoadGlobal()
	gp.ModelRouting.LeadModel = target.LeadModel
	gp.ModelRouting.WorkerModel = target.WorkerModel
	gp.ModelRouting.ReviewerModel = target.ReviewerModel
	gp.ModelRouting.FastModel = target.FastModel
	if err := profile.SaveGlobal(gp); err != nil {
		return ModelRouting{}, err
	}

	f.ActiveID = target.ID
	if err := saveModelProfilesFile(f); err != nil {
		return ModelRouting{}, err
	}
	return m.EffectiveModelRouting(slug, RuntimeOverrides{}), nil
}

// ClearModelProfileSecrets removes persisted API keys from the global profile
// file. Public mode calls it at startup so legacy deployments stop serving
// previously stored credentials after a restart. Local/self-hosted mode keeps
// its existing behavior and does not call this function.
func ClearModelProfileSecrets() error {
	p := ModelProfilesPath()
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	txt, err := paths.ReadFileText(p)
	if err != nil {
		return err
	}
	f := modelProfilesFile{Profiles: []ModelProfile{}}
	if err := json.Unmarshal([]byte(txt), &f); err != nil {
		// A corrupt file cannot be safely inspected. Overwrite it rather than
		// leaving potentially credential-bearing bytes in public mode.
		return saveModelProfilesFile(f)
	}
	if f.Profiles == nil {
		f.Profiles = []ModelProfile{}
	}
	changed := false
	for i := range f.Profiles {
		if f.Profiles[i].APIKey != "" {
			f.Profiles[i].APIKey = ""
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return saveModelProfilesFile(f)
}

// profileHostName 用 base_url 的 host 作为默认配置名。
func profileHostName(baseURL string) string {
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil && strings.TrimSpace(u.Host) != "" {
		return u.Host
	}
	return strings.TrimSpace(baseURL)
}

// WriteProjectInputsConfig 原子写回项目 inputs.json（UTF-8 无 BOM，tmp + rename）。
func WriteProjectInputsConfig(slug string, cfg map[string]any) error {
	if cfg == nil {
		cfg = map[string]any{}
	}
	dir := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 inputs 目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 inputs.json 失败: %w", err)
	}
	p := filepath.Join(dir, "inputs.json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("写入 inputs.json 失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("替换 inputs.json 失败: %w", err)
	}
	return nil
}
