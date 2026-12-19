package chatapi

import (
	"fmt"
	"strconv"
	"time"
)

// applyEvent 把 ADP 流式事件合并进完整 Record（对齐旧后端 merge.py 与前端 applySseEventToRecord）。
func applyEvent(ev map[string]any, rec map[string]any) map[string]any {
	if ev == nil {
		return rec
	}
	t, _ := ev["Type"].(string)
	switch t {
	case "request_ack":
		incoming, _ := ev["RequestAck"].(map[string]any)
		return mergeRecord(rec, incoming, true)
	case "response.created", "response.processing", "response.completed":
		incoming, _ := ev["Response"].(map[string]any)
		return mergeRecord(rec, incoming, t == "response.completed")
	}
	if rec == nil {
		return rec
	}
	switch t {
	case "message.added", "message.processing", "message.done":
		return upsertMessage(rec, ev["Message"])
	case "content.added":
		return setContent(rec, strVal(ev, "MessageId"), intVal(ev["ContentIndex"]), func(old map[string]any) map[string]any {
			content, _ := ev["Content"].(map[string]any)
			if old == nil {
				return content
			}
			out := cloneMap(old)
			for k, v := range content {
				out[k] = v
			}
			return out
		})
	case "text.delta":
		return setContent(rec, strVal(ev, "MessageId"), intVal(ev["ContentIndex"]), func(old map[string]any) map[string]any {
			base := cloneMap(old)
			if base == nil {
				base = map[string]any{"Type": "text", "Text": ""}
			}
			base["Text"] = strVal(base, "Text") + strVal(ev, "Text")
			return base
		})
	case "text.replace":
		return setContent(rec, strVal(ev, "MessageId"), intVal(ev["ContentIndex"]), func(old map[string]any) map[string]any {
			base := cloneMap(old)
			if base == nil {
				base = map[string]any{"Type": "text"}
			}
			base["Text"] = strVal(ev, "Text")
			return base
		})
	case "reference.added":
		ref, _ := ev["Reference"].(map[string]any)
		if ref == nil {
			return rec
		}
		return setContent(rec, strVal(ev, "MessageId"), intVal(ev["ContentIndex"]), func(old map[string]any) map[string]any {
			base := cloneMap(old)
			if base == nil {
				base = map[string]any{"Type": "text", "Text": ""}
			}
			refs := make([]any, 0)
			if list, ok := base["References"].([]any); ok {
				refs = append(refs, list...)
			}
			key := refKey(ref)
			merged := false
			for i, item := range refs {
				if existing, ok := item.(map[string]any); ok && refKey(existing) == key {
					m := cloneMap(existing)
					for k, v := range ref {
						m[k] = v
					}
					refs[i] = m
					merged = true
					break
				}
			}
			if !merged {
				refs = append(refs, ref)
			}
			base["References"] = refs
			return base
		})
	}
	return rec
}

func mergeRecord(current, incoming map[string]any, replaceMessages bool) map[string]any {
	if incoming == nil {
		incoming = map[string]any{}
	}
	merged := map[string]any{}
	if current != nil {
		for k, v := range current {
			merged[k] = v
		}
	} else {
		for k, v := range incoming {
			merged[k] = v
		}
	}
	for k, v := range incoming {
		merged[k] = v
	}
	if current != nil {
		for _, k := range []string{"Messages", "Procedures", "StatInfo", "ExtraInfo"} {
			if incoming[k] == nil && current[k] != nil {
				merged[k] = current[k]
			}
		}
	}
	if replaceMessages {
		if m, ok := incoming["Messages"]; ok && m != nil {
			merged["Messages"] = m
		}
	}
	return merged
}

func upsertMessage(rec map[string]any, incomingAny any) map[string]any {
	incoming, ok := incomingAny.(map[string]any)
	if !ok || incoming == nil {
		return rec
	}
	messageID := strVal(incoming, "MessageId")
	messages := messagesOf(rec)
	for i, item := range messages {
		msg, ok := item.(map[string]any)
		if !ok || strVal(msg, "MessageId") != messageID {
			continue
		}
		merged := cloneMap(msg)
		for k, v := range incoming {
			merged[k] = v
		}
		if incoming["Contents"] == nil && msg["Contents"] != nil {
			merged["Contents"] = msg["Contents"]
		}
		if incExtra, ok := incoming["ExtraInfo"].(map[string]any); ok && len(incExtra) > 0 {
			extra := map[string]any{}
			if oldExtra, ok := msg["ExtraInfo"].(map[string]any); ok {
				for k, v := range oldExtra {
					extra[k] = v
				}
			}
			for k, v := range incExtra {
				extra[k] = v
			}
			merged["ExtraInfo"] = extra
		} else {
			merged["ExtraInfo"] = msg["ExtraInfo"]
		}
		messages[i] = merged
		out := cloneMap(rec)
		out["Messages"] = messages
		return out
	}
	messages = append(messages, incoming)
	out := cloneMap(rec)
	out["Messages"] = messages
	return out
}

func setContent(rec map[string]any, messageID string, index int, fn func(map[string]any) map[string]any) map[string]any {
	if index < 0 {
		index = 0
	}
	messages := messagesOf(rec)
	found := -1
	for i, item := range messages {
		if msg, ok := item.(map[string]any); ok && strVal(msg, "MessageId") == messageID {
			found = i
			break
		}
	}
	var msg map[string]any
	if found < 0 {
		msg = map[string]any{
			"MessageId":  messageID,
			"Type":       "notice",
			"Name":       "",
			"Title":      "",
			"Status":     "processing",
			"StatusDesc": "",
			"Contents":   []any{},
		}
		messages = append(messages, msg)
		found = len(messages) - 1
	} else {
		old, _ := messages[found].(map[string]any)
		msg = cloneMap(old)
	}
	contents := make([]any, 0)
	if list, ok := msg["Contents"].([]any); ok {
		contents = append(contents, list...)
	}
	for len(contents) <= index {
		contents = append(contents, nil)
	}
	oldContent, _ := contents[index].(map[string]any)
	contents[index] = fn(oldContent)
	msg["Contents"] = contents
	messages[found] = msg
	out := cloneMap(rec)
	out["Messages"] = messages
	return out
}

func messagesOf(rec map[string]any) []any {
	if list, ok := rec["Messages"].([]any); ok {
		out := make([]any, len(list))
		copy(out, list)
		return out
	}
	return make([]any, 0)
}

func refKey(ref map[string]any) string {
	doc, _ := ref["DocRefer"].(map[string]any)
	qa, _ := ref["QaRefer"].(map[string]any)
	for _, v := range []string{
		strVal(ref, "Id"), strVal(ref, "ReferBizId"),
		strVal(doc, "ReferenceId"), strVal(doc, "ReferBizId"),
		strVal(qa, "ReferBizId"), strVal(ref, "Url"), strVal(doc, "Url"),
	} {
		if v != "" {
			return v
		}
	}
	return fmt.Sprintf("%s:%s", strVal(ref, "Index"), strVal(ref, "Name"))
}

// finalize 收尾记录（对齐旧后端 merge.py 的 finalize）。
func finalize(rec map[string]any, status string, startedMs int64) map[string]any {
	if rec == nil {
		return nil
	}
	out := cloneMap(rec)
	if startedMs > 0 {
		extra := map[string]any{}
		if old, ok := out["ExtraInfo"].(map[string]any); ok {
			for k, v := range old {
				extra[k] = v
			}
		}
		if _, ok := extra["StartTime"]; !ok {
			extra["StartTime"] = strconv.FormatInt(startedMs, 10)
		}
		if _, ok := extra["Elapsed"]; !ok {
			extra["Elapsed"] = strconv.FormatInt(time.Now().UnixMilli()-startedMs, 10)
		}
		out["ExtraInfo"] = extra
	}
	if status != "" {
		out["Status"] = status
	} else if strVal(out, "Status") == "processing" {
		out["Status"] = "success"
	}
	if list, ok := out["Messages"].([]any); ok {
		msgs := make([]any, 0, len(list))
		for _, item := range list {
			msg, ok := item.(map[string]any)
			if !ok {
				msgs = append(msgs, item)
				continue
			}
			m := cloneMap(msg)
			if contents, ok := m["Contents"].([]any); ok {
				filtered := make([]any, 0, len(contents))
				for _, c := range contents {
					if c != nil {
						filtered = append(filtered, c)
					}
				}
				m["Contents"] = filtered
			}
			if strVal(m, "Status") == "processing" {
				m["Status"] = "success"
			}
			msgs = append(msgs, m)
		}
		out["Messages"] = msgs
	}
	return out
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func intVal(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case jsonNumber:
		n, _ := strconv.Atoi(x.String())
		return n
	}
	return 0
}

// jsonNumber 避免直接依赖 encoding/json 的 Number 类型（与 strValText 兼容）。
type jsonNumber interface {
	String() string
}
