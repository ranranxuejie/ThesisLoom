// Package attach 管理用户拖入对话的参考附件：落盘、抽取正文、
// 生成「模型定位描述」（这份文件是什么、能支撑论文哪一部分、关键定位点），
// 并按任务挑选注入上下文的片段。子智能体据此决定是否把某个附件带进任务。
package attach

// Locator 是附件内部的一个可定位锚点，例如「表 3」「§4.2」「第 7 页」。
type Locator struct {
	Kind  string `json:"kind"`            // section | table | figure | page | line | quote | whole
	Label string `json:"label"`           // 人类可读标签：Table 3 / §4.2 / p.7
	Range string `json:"range,omitempty"` // 页码或行号范围
	Quote string `json:"quote,omitempty"` // 支撑片段（短引文）
}

// Positioning 是「模型对附件的详细定位描述」，前端可展开查看。
type Positioning struct {
	Summary     string    `json:"summary"`
	Kind        string    `json:"kind"` // method | data | result | prior_work | figure | guideline | mixed | other
	Tags        []string  `json:"tags,omitempty"`
	KeyFacts    []string  `json:"key_facts"`
	UseFor      []string  `json:"use_for"` // 能支撑哪些章节/任务
	Locators    []Locator `json:"locators"`
	Confidence  float64   `json:"confidence"`
	GeneratedAt string    `json:"generated_at"`
	Model       string    `json:"model,omitempty"`
}

// Attachment 是一份已上传的参考文件。
type Attachment struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Ext         string       `json:"ext"`
	Kind        string       `json:"kind"`   // pdf | docx | md | txt | csv | tex | image | other
	Status      string       `json:"status"` // ready | partial | failed
	Error       string       `json:"error,omitempty"`
	Size        int64        `json:"size"`
	Chars       int          `json:"chars"`
	Tokens      int          `json:"tokens"`
	Pages       int          `json:"pages,omitempty"`
	Sha256      string       `json:"sha256"`
	AddedAt     string       `json:"added_at"`
	Extraction  string       `json:"extraction"` // native | partial | none
	Summary     string       `json:"summary"`
	Positioning *Positioning `json:"positioning,omitempty"`
	// Tags 是 2–5 个短标签，用于任务挑附件（可由模型生成或人工编辑）。
	Tags []string `json:"tags"`
	// UsedBy 记录哪些任务/章节用过这份附件，避免重复挑选与便于追溯。
	UsedBy []string `json:"used_by"`
	// UpdatedAt 是元数据最近一次变更时间（上传/描述/人工编辑）。
	UpdatedAt string `json:"updated_at,omitempty"`
}

// HasText 表示该附件可用于上下文注入。
func (a Attachment) HasText() bool {
	return a.Status != "failed" && a.Chars > 0
}
