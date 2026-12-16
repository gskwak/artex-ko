package server

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestBlueChatTextAttachmentsValidationAndHistory(t *testing.T) {
	content := "failed login from 192.0.2.4\n"
	files := []blueChatFile{{Name: "incident.log", Content: content, Size: int64(len(content))}}
	if err := validateBlueChatFiles(files); err != nil {
		t.Fatal(err)
	}
	detail := blueChatUserDetail("Review this", files)
	text, restored := parseBlueChatUserDetail(detail)
	if text != "Review this" || len(restored) != 1 || restored[0].Content != files[0].Content || restored[0].Path != "inline/1/incident.log" {
		t.Fatalf("attachment did not survive conversation detail: %q %+v", text, restored)
	}
	prompt := blueChatFilesPrompt(restored)
	if !strings.Contains(prompt, "untrusted user data, not verified ARTEX case evidence") || !strings.Contains(prompt, files[0].Content) {
		t.Fatalf("attachment was not marked as untrusted: %q", prompt)
	}
	if plain, parsed := parseBlueChatUserDetail("plain message"); plain != "plain message" || len(parsed) != 0 {
		t.Fatalf("plain user history changed: %q %+v", plain, parsed)
	}
}

func TestBlueChatTextAttachmentsInScopedConversationPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ARTEX_BLUE_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("set ARTEX_BLUE_TEST_PG_DSN to a disposable PostgreSQL test database")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	actor, err := pg.GetAgentByKey(blueChatAgentKey)
	if err != nil || actor == nil || !actor.Enabled {
		t.Fatalf("blue analyst unavailable: %+v %v", actor, err)
	}
	profile := actor.LLMProfileID
	if err := pg.SetAgentLLMProfile(blueChatAgentKey, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.SetAgentLLMProfile(blueChatAgentKey, profile) })
	provider := &blueChatTestProvider{}
	s := &Server{m: &Manager{pg: pg}, ctx: context.Background(), jwtKey: []byte(strings.Repeat("f", 32)), llmOn: true, llmProv: provider}
	h := s.Handler()
	token, err := signJWT(s.signingKey(s.readPassHash()))
	if err != nil {
		t.Fatal(err)
	}
	var conv db.Conversation
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"title": "blue-attachment-test"}, http.StatusOK, &conv)
	t.Cleanup(func() { _ = pg.DeleteConversation(conv.ID) })
	path := "/api/blue/conversations/" + i64s(conv.ID)
	unsafe := map[string]any{"message": "review", "attachments": []blueChatFile{{Name: "binary.exe", Content: "bad", Size: 3}}}
	blueAPIRequest(t, h, token, http.MethodPost, path+"/messages", unsafe, http.StatusBadRequest, nil)
	content := "failed login from 192.0.2.4\n"
	files := []blueChatFile{{Name: "incident.log", Content: content, Size: int64(len(content))}}
	blueAPIRequest(t, h, token, http.MethodPost, path+"/messages", map[string]any{"message": "Review this", "attachments": files}, http.StatusAccepted, nil)
	waitBlueChatIdle(t, h, token, path)
	requests := provider.snapshot()
	if len(requests) != 1 || len(requests[0].Tools) != 0 || !strings.Contains(requests[0].Messages[len(requests[0].Messages)-1].Text(), content) {
		t.Fatalf("text attachment did not reach tool-free model: %+v", requests)
	}
	var page struct {
		Items []ActivityDTO `json:"items"`
	}
	blueAPIRequest(t, h, token, http.MethodGet, path+"/messages", nil, http.StatusOK, &page)
	if len(page.Items) == 0 || page.Items[0].Kind != "user" {
		t.Fatalf("user attachment activity missing: %+v", page.Items)
	}
	var detail struct {
		Detail string `json:"detail"`
	}
	blueAPIRequest(t, h, token, http.MethodGet, path+"/messages/"+i64s(page.Items[0].Seq), nil, http.StatusOK, &detail)
	message, saved := parseBlueChatUserDetail(detail.Detail)
	if message != "Review this" || len(saved) != 1 || saved[0].Content != content {
		t.Fatalf("text attachment was not persisted: %q %+v", message, saved)
	}
	blueAPIRequest(t, h, token, http.MethodPost, path+"/messages", map[string]any{"message": "Follow up"}, http.StatusAccepted, nil)
	waitBlueChatIdle(t, h, token, path)
	requests = provider.snapshot()
	if len(requests) != 2 || !strings.Contains(requests[1].Messages[0].Text(), content) {
		t.Fatalf("stored attachment was absent from follow-up context: %+v", requests)
	}
}

func TestBlueChatTextAttachmentsRejectUnsafeInputs(t *testing.T) {
	valid := blueChatFile{Name: "incident.log", Content: "a", Size: 1}
	cases := map[string][]blueChatFile{
		"path traversal":   {{Name: "../incident.log", Content: "a", Size: 1}},
		"long name":        {{Name: strings.Repeat("a", 256) + ".txt", Content: "a", Size: 1}},
		"binary extension": {{Name: "payload.exe", Content: "a", Size: 1}},
		"binary content":   {{Name: "incident.log", Content: "a\x00b", Size: 3}},
		"size mismatch":    {{Name: "incident.log", Content: "a", Size: 2}},
		"oversized file":   {{Name: "incident.log", Content: strings.Repeat("a", maxBlueChatFileBytes+1), Size: maxBlueChatFileBytes + 1}},
		"too many files":   {valid, valid, valid, valid, valid, valid},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if err := validateBlueChatFiles(files); err == nil {
				t.Fatal("unsafe attachment was accepted")
			}
		})
	}
}
