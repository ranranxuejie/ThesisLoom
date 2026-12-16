package swarm

import (
	"regexp"
	"strings"
)

// textclean.go —— 清洗模型输出里的"思考泄漏"。
//
// 推理模型（如 DeepSeek 思考模式）在没有独立 reasoning 通道时，可能把
// 英文思维链直接写进正文开头（"The user wants me to... Let me consider..."）。
// 论文正文必须是成稿散文，因此这里做**保守**的确定性清洗：
// 只从开头逐段删除"明显是思维链/规划"的段落，遇到第一段正常正文就停止；
// 绝不改动已经干净的正文。

// metaStartRe 匹配思维链/规划段落的开头特征（中英双语）。
var metaStartRe = regexp.MustCompile(`(?i)^(` +
	`the user|the instruction|target section|target is|` +
	`i need|i should|i will|i'll|i think|let me|let's|` +
	`hmm|wait|okay|alright|sure[,.]|first, i|so i |looking at|` +
	`given the instruction|based on the instruction|` +
	`rules:|chapter \d+ structure|draft plan|plan:|` +
	`用户|让我|我需要|我先|我想|首先我|好的[，,。]|嗯[，,。]|等一下|` +
	`指令|目标章节|规则[:：]|计划[:：]` +
	`)`)

// StripMetaPreamble 去掉正文前的思维链/规划段落。
func StripMetaPreamble(content string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if trimmed == "" {
		return trimmed
	}
	paras := strings.Split(trimmed, "\n\n")
	cut := 0
	for cut < len(paras) {
		p := strings.TrimSpace(paras[cut])
		if p == "" {
			cut++
			continue
		}
		if !metaStartRe.MatchString(p) {
			break
		}
		cut++
	}
	if cut == 0 || cut >= len(paras) {
		return trimmed
	}
	rest := strings.TrimSpace(strings.Join(paras[cut:], "\n\n"))
	// 安全阀：清洗后至少保留 20% 内容，否则视为误判，原样返回
	if len([]rune(rest)) < len([]rune(trimmed))*20/100 {
		return trimmed
	}
	return rest
}
