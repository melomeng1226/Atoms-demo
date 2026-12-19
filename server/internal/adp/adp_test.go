package adp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestChatSSE(t *testing.T) {
	var got ChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: request_ack\ndata: {\"Type\":\"request_ack\"}\n\n"+
			"event: text.delta\ndata: {\"Type\":\"text.delta\",\"Text\":\"你好\"}\n\n"+
			"event: done\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	client := &Client{AppKey: "app-key", ChatURL: srv.URL, StreamHTTP: srv.Client()}
	var events []map[string]any
	err := client.ChatSSE(context.Background(), ChatRequest{
		ConversationID: "362b3aac-b7eb-4d2a-a154-204f288a4727",
		UserID:         "user-1",
		Contents:       []ChatContent{TextChatContent("你好")},
	}, func(ev map[string]any) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatalf("ChatSSE error: %v", err)
	}
	if got.AppKey != "app-key" {
		t.Errorf("AppKey = %q", got.AppKey)
	}
	if got.Stream != "enable" {
		t.Errorf("Stream = %q", got.Stream)
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{32,64}$`).MatchString(got.RequestID) {
		t.Errorf("RequestId = %q not valid", got.RequestID)
	}
	if len(got.Contents) != 1 || got.Contents[0]["Text"] != "你好" {
		t.Errorf("Contents = %+v", got.Contents)
	}
	if len(events) != 2 || events[0]["Type"] != "request_ack" || events[1]["Text"] != "你好" {
		t.Errorf("events = %+v", events)
	}
}
