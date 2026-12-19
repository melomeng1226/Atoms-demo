package ws

import (
	"fmt"
	"strings"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
)

// buildTemplateContext 把模板字段拼成对话上下文（与前端工坊语义一致）。
func buildTemplateContext(t model.PromptTemplate) string {
	var b strings.Builder
	b.WriteString("[Atoms 工坊 · 智能体定制请求]\n【所选模板】\n")
	fmt.Fprintf(&b, "名称：%s\n定位：%s\n简介：%s\n", t.Name, t.Tag, t.Summary)
	if t.Prompt != "" {
		fmt.Fprintf(&b, "模板提示词：%s\n", t.Prompt)
	}
	cfg := t.Config
	if cfg.Role != "" {
		fmt.Fprintf(&b, "角色：%s\n", cfg.Role)
	}
	if cfg.Tone != "" {
		fmt.Fprintf(&b, "风格：%s\n", cfg.Tone)
	}
	if len(cfg.Steps) > 0 {
		fmt.Fprintf(&b, "工作流程：%s\n", strings.Join(cfg.Steps, "；"))
	}
	if len(cfg.Skills) > 0 {
		fmt.Fprintf(&b, "能力：%s\n", strings.Join(cfg.Skills, "；"))
	}
	if len(cfg.Constraints) > 0 {
		fmt.Fprintf(&b, "约束：%s\n", strings.Join(cfg.Constraints, "；"))
	}
	if cfg.Opening != "" {
		fmt.Fprintf(&b, "开场白：%s\n", cfg.Opening)
	}
	if cfg.Fallback != "" {
		fmt.Fprintf(&b, "兜底策略：%s\n", cfg.Fallback)
	}
	return b.String()
}

// buildPromptContext 拼装模板上下文与显式 prompt（两者可同时存在，重复内容只保留一份）。
func buildPromptContext(tpl *model.PromptTemplate, prompt string) string {
	parts := make([]string, 0, 2)
	explicit := strings.TrimSpace(prompt)
	if tpl != nil {
		parts = append(parts, strings.TrimSpace(buildTemplateContext(*tpl)))
		if explicit != "" && explicit != strings.TrimSpace(tpl.Prompt) {
			parts = append(parts, "【智能体 Prompt】\n"+explicit)
		}
	} else if explicit != "" {
		parts = append(parts, "【智能体 Prompt】\n"+explicit)
	}
	return strings.Join(parts, "\n\n")
}

// buildUnifiedInput 把 prompt/模板信息与用户输入统一拼装成提交给 ADP chat 的输入文本。
func buildUnifiedInput(tpl *model.PromptTemplate, prompt, userText string) string {
	ctx := buildPromptContext(tpl, prompt)
	user := strings.TrimSpace(userText)
	if ctx == "" {
		return user
	}
	if user == "" {
		return ctx
	}
	return ctx + "\n\n【用户消息】\n" + user
}
