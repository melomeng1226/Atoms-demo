package chatapi

import (
	"strings"
	"testing"

	"github.com/melomeng1226/atoms-go-backend/internal/adp"
)

func TestCleanContentsAndUnifiedInput(t *testing.T) {
	raw := []adp.ChatContent{
		{"Type": "text", "Text": "帮我总结这篇文章"},
		{"Type": "file", "File": map[string]any{
			"FileName": "a.txt",
			"FileUrl":  "https://example.com/a.txt",
			"FileSize": 12,
			"FileType": "text/plain",
		}},
	}
	contents := cleanContents(raw)
	if len(contents) != 2 {
		t.Fatalf("len(contents) = %d", len(contents))
	}
	if contents[0]["Text"] != "帮我总结这篇文章" {
		t.Errorf("text content = %v", contents[0])
	}
	file, _ := contents[1]["File"].(map[string]any)
	if file["DocId"] != "0" || file["FileSize"] != "12" {
		t.Errorf("file content = %v", file)
	}

	ctx := agentContext{AgentName: "学习教练", SystemPrompt: "你是学习教练", Opening: "你好"}
	merged := applyAgentContext(contents, ctx.prompt())
	text, _ := merged[0]["Text"].(string)
	if !strings.Contains(text, "【当前对话使用的智能体】名称：学习教练") ||
		!strings.Contains(text, "【智能体配置/系统提示词】\n你是学习教练") ||
		!strings.HasSuffix(text, "【用户消息】\n帮我总结这篇文章") {
		t.Errorf("unified text = %q", text)
	}
}

func TestApplyEventAccumulatesText(t *testing.T) {
	var user, bot map[string]any
	user = applyEvent(map[string]any{
		"Type": "request_ack",
		"RequestAck": map[string]any{
			"Role": "user",
			"Messages": []any{
				map[string]any{"MessageId": "q1", "Type": "question", "Contents": []any{map[string]any{"Type": "text", "Text": "hi"}}},
			},
		},
	}, user)
	bot = applyEvent(map[string]any{"Type": "response.created", "Response": map[string]any{"RecordId": "r1", "Messages": []any{}}}, bot)
	bot = applyEvent(map[string]any{"Type": "text.delta", "MessageId": "m1", "ContentIndex": 0, "Text": "你"}, bot)
	bot = applyEvent(map[string]any{"Type": "text.delta", "MessageId": "m1", "ContentIndex": 0, "Text": "好"}, bot)
	bot = finalize(bot, "", 1000)
	msgs, _ := bot["Messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %v", msgs)
	}
	msg, _ := msgs[0].(map[string]any)
	contents, _ := msg["Contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("contents = %v", contents)
	}
	content, _ := contents[0].(map[string]any)
	if content["Text"] != "你好" {
		t.Errorf("text = %v", content["Text"])
	}
	user = finalize(user, "", 1000)
	if user == nil || user["Messages"] == nil || user["ExtraInfo"] == nil {
		t.Errorf("user record not finalized: %v", user)
	}
}
