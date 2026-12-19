package atoms

import (
	"strings"
	"testing"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
)

func TestBuildAgentWithTemplate(t *testing.T) {
	tpl := &model.PromptTemplate{
		TemplateKey: "study-coach",
		Name:        "学习教练 · 阿知",
		Tag:         "学习辅导",
		Prompt:      "你是学习教练",
		Config: model.TemplateConfig{
			Role:     "学科学习教练",
			Tone:     "耐心鼓励",
			Steps:    []string{"了解题目", "引导思路"},
			Fallback: "超出范围时说明",
			Opening:  "你好",
		},
	}
	agent := buildAgent(generateBody{Prompt: "帮我辅导孩子作业", Skills: []string{"错题复盘"}}, tpl)
	if agent.Name != "学习教练 · 阿知" {
		t.Errorf("name = %q", agent.Name)
	}
	if agent.Source.TemplateID != "study-coach" || agent.Source.TemplateName != "学习教练 · 阿知" {
		t.Errorf("source = %+v", agent.Source)
	}
	if !strings.Contains(agent.SystemPrompt, "【核心任务】帮我辅导孩子作业") {
		t.Errorf("system_prompt = %q", agent.SystemPrompt)
	}
	if agent.Config.Goal == "" || agent.Config.Opening != "你好" {
		t.Errorf("config = %+v", agent.Config)
	}
}

func TestPickScenarioAndGoal(t *testing.T) {
	sk := pickScenario("我要做一个电商售后客服")
	if sk.Tag != "客服售后" || sk.Role != "电商售后客服" {
		t.Errorf("scenario = %+v", sk)
	}
	long := strings.Repeat("测", 70)
	goal := summarizeGoal(long)
	if !strings.HasSuffix(goal, "…") || len([]rune(goal)) != 61 {
		t.Errorf("goal len = %d", len([]rune(goal)))
	}
}
