package ws

import (
	"strings"
	"testing"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
)

func TestBuildUnifiedInputWithTemplate(t *testing.T) {
	tpl := &model.PromptTemplate{
		Name:    "学习教练 · 阿知",
		Tag:     "学习辅导",
		Summary: "用提问引导解题",
		Prompt:  "你是阿知，一位学习教练。",
	}
	got := buildUnifiedInput(tpl, "", "这道题怎么做")
	if !strings.Contains(got, "模板提示词：你是阿知，一位学习教练。") {
		t.Errorf("missing template prompt: %s", got)
	}
	if !strings.HasSuffix(got, "【用户消息】\n这道题怎么做") {
		t.Errorf("unexpected unified input: %s", got)
	}
}

func TestBuildUnifiedInputWithPrompt(t *testing.T) {
	got := buildUnifiedInput(nil, "你是我的私人助手", "帮我写周报")
	want := "【智能体 Prompt】\n你是我的私人助手\n\n【用户消息】\n帮我写周报"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
