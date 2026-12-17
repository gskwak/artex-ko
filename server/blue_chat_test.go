package server

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestBlueChatRequiresJWT(t *testing.T) {
	s := &Server{m: &Manager{}, jwtKey: []byte(strings.Repeat("j", 32))}
	h := s.Handler()
	blueAPIRequest(t, h, "", http.MethodGet, "/api/blue/agents", nil, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodGet, "/api/blue/conversations", nil, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/conversations", map[string]any{}, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/conversations/1/messages", map[string]any{"message": "hi"}, http.StatusUnauthorized, nil)
}

func TestRequestTeam(t *testing.T) {
	for path, want := range map[string]string{
		"/api/conversations":              db.TeamRed,
		"/api/conversations/3/messages":   db.TeamRed,
		"/api/blue/conversations":         db.TeamBlue,
		"/api/blue/conversations/3/stop":  db.TeamBlue,
		"/api/blueprint/conversations/3/": db.TeamRed,
	} {
		r, _ := http.NewRequest(http.MethodGet, path, nil)
		if got := requestTeam(r); got != want {
			t.Errorf("requestTeam(%q) = %q, want %q", path, got, want)
		}
	}
	if got := agentTeam(nil, "deleted_custom"); got != db.TeamRed {
		t.Errorf("deleted agent team = %q, want red", got)
	}
	if got := agentTeam(nil, blueChatAgentKey); got != db.TeamBlue {
		t.Errorf("blue analyst team = %q, want blue", got)
	}
}

// TestBlueChatIsSeparatedFromRedChatPG checks that the blue and red chats share
// the runtime but never each other's agents or conversations.
func TestBlueChatIsSeparatedFromRedChatPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ARTEX_BLUE_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("set ARTEX_BLUE_TEST_PG_DSN to a disposable PostgreSQL test database")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })

	for key := range db.BlueChatAgentMirrors {
		a, err := pg.GetAgentByKey(key)
		if err != nil || a == nil || a.Team != db.TeamBlue || a.Role != "assistant" || !a.Builtin {
			t.Fatalf("blue chat agent %s not seeded as a blue assistant: %+v err=%v", key, a, err)
		}
		if prompt, err := pg.CurrentPrompt(a.ID); err != nil || prompt != "" {
			t.Fatalf("blue chat agent %s should start without a prompt, got %q err=%v", key, prompt, err)
		}
	}
	if a, _ := pg.GetAgentByKey("auto"); a == nil || a.Team != db.TeamRed {
		t.Fatalf("auto must stay a red agent: %+v", a)
	}

	// Bindings are copied from the mirrored red agent.
	for dst, src := range db.BlueChatAgentMirrors {
		if err := pg.CopyAgentBindings(src, dst); err != nil {
			t.Fatal(err)
		}
	}
	tools, err := pg.ListTools()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		for dst, src := range db.BlueChatAgentMirrors {
			if slices.Contains(tool.Agents, src) && !slices.Contains(tool.Agents, dst) {
				t.Fatalf("tool %s bound to %s but not to %s", tool.Key, src, dst)
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := &Server{m: &Manager{pg: pg}, ctx: ctx, jwtKey: []byte(strings.Repeat("c", 32))}
	s.initSideQuestions()
	h := s.Handler()
	token, err := signJWT(s.signingKey(s.readPassHash()))
	if err != nil {
		t.Fatal(err)
	}

	var agents struct {
		Agents []AgentDTO `json:"agents"`
	}
	blueAgentKeys := func() []string {
		agents.Agents = nil
		blueAPIRequest(t, h, token, http.MethodGet, "/api/blue/agents", nil, http.StatusOK, &agents)
		keys := make([]string, 0, len(agents.Agents))
		for _, a := range agents.Agents {
			keys = append(keys, a.Key)
		}
		slices.Sort(keys)
		return keys
	}
	if keys := blueAgentKeys(); !slices.Equal(keys, []string{db.BlueAutoAgentKey, db.BlueDefenseAgentKey}) {
		t.Fatalf("blue chat agents = %v", keys)
	}
	defer func() {
		want := []string{db.BlueAutoAgentKey, "blue_custom_body_test", db.BlueDefenseAgentKey, "blue_custom_test"}
		slices.Sort(want)
		if keys := blueAgentKeys(); !slices.Equal(keys, want) {
			t.Errorf("blue chat agents with custom = %v, want %v", keys, want)
		}
	}()

	// Custom agents: the blue route always makes a blue agent, and the generic
	// route makes one only when asked; both stay out of the red chat.
	var customBlue, customBody, customRed AgentDTO
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/agents", map[string]any{"key": "blue_custom_test", "name": "Blue custom", "team": "red"}, http.StatusOK, &customBlue)
	t.Cleanup(func() { _ = pg.DeleteAgent("blue_custom_test") })
	blueAPIRequest(t, h, token, http.MethodPost, "/api/agents", map[string]any{"key": "blue_custom_body_test", "name": "Blue custom body", "team": "blue"}, http.StatusOK, &customBody)
	t.Cleanup(func() { _ = pg.DeleteAgent("blue_custom_body_test") })
	blueAPIRequest(t, h, token, http.MethodPost, "/api/agents", map[string]any{"key": "red_custom_test", "name": "Red custom"}, http.StatusOK, &customRed)
	t.Cleanup(func() { _ = pg.DeleteAgent("red_custom_test") })
	if customBlue.Team != db.TeamBlue || customBody.Team != db.TeamBlue || customRed.Team != db.TeamRed {
		t.Fatalf("custom agent teams = %q, %q, %q", customBlue.Team, customBody.Team, customRed.Team)
	}
	blueAPIRequest(t, h, token, http.MethodPost, "/api/conversations", map[string]any{"agent_key": "blue_custom_test"}, http.StatusNotFound, nil)
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"agent_key": "red_custom_test"}, http.StatusNotFound, nil)
	var customConv db.Conversation
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"agent_key": "blue_custom_test"}, http.StatusOK, &customConv)
	t.Cleanup(func() { _ = pg.DeleteConversation(customConv.ID) })

	// Each chat can start conversations only with its own team's agents.
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"agent_key": "auto"}, http.StatusNotFound, nil)
	blueAPIRequest(t, h, token, http.MethodPost, "/api/conversations", map[string]any{"agent_key": db.BlueAutoAgentKey}, http.StatusNotFound, nil)
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"agent_key": blueChatAgentKey}, http.StatusForbidden, nil)

	var blue, red db.Conversation
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations", map[string]any{"agent_key": db.BlueAutoAgentKey, "title": "blue-chat-test"}, http.StatusOK, &blue)
	t.Cleanup(func() { _ = pg.DeleteConversation(blue.ID) })
	blueAPIRequest(t, h, token, http.MethodPost, "/api/conversations", map[string]any{"agent_key": "auto", "title": "red-chat-test"}, http.StatusOK, &red)
	t.Cleanup(func() { _ = pg.DeleteConversation(red.ID) })

	listIDs := func(path string) []int64 {
		var listed struct {
			Conversations []db.Conversation `json:"conversations"`
		}
		blueAPIRequest(t, h, token, http.MethodGet, path, nil, http.StatusOK, &listed)
		ids := make([]int64, 0, len(listed.Conversations))
		for _, c := range listed.Conversations {
			ids = append(ids, c.ID)
		}
		return ids
	}
	if ids := listIDs("/api/blue/conversations"); !slices.Contains(ids, blue.ID) || slices.Contains(ids, red.ID) {
		t.Fatalf("blue list = %v (blue %d, red %d)", ids, blue.ID, red.ID)
	}
	if ids := listIDs("/api/conversations"); !slices.Contains(ids, red.ID) || slices.Contains(ids, blue.ID) {
		t.Fatalf("red list = %v (blue %d, red %d)", ids, blue.ID, red.ID)
	}

	for _, tc := range []struct {
		prefix string
		id     int64
	}{{"/api/conversations/", blue.ID}, {"/api/blue/conversations/", red.ID}} {
		id := i64s(tc.id)
		for _, req := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, tc.prefix + id + "/messages", nil},
			{http.MethodPost, tc.prefix + id + "/messages", map[string]any{"message": "cross-team"}},
			{http.MethodPatch, tc.prefix + id, map[string]any{"title": "cross-team rename"}},
			{http.MethodPatch, tc.prefix + id + "/profile", map[string]any{"llm_profile_id": nil}},
			{http.MethodPost, tc.prefix + id + "/stop", nil},
			{http.MethodGet, tc.prefix + id + "/side-questions", nil},
			{http.MethodDelete, tc.prefix + id, nil},
		} {
			blueAPIRequest(t, h, token, req.method, req.path, req.body, http.StatusNotFound, nil)
		}
	}
	blueAPIRequest(t, h, token, http.MethodPost, "/api/conversations/delete/batch", map[string]any{"ids": []int64{red.ID, blue.ID}}, http.StatusNotFound, nil)
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations/delete/batch", map[string]any{"ids": []int64{red.ID, blue.ID}}, http.StatusNotFound, nil)
	for _, id := range []int64{red.ID, blue.ID} {
		if c, err := pg.GetConversation(id); err != nil || c == nil {
			t.Fatalf("cross-team request removed conversation %d: %+v %v", id, c, err)
		}
	}

	// Same-team operations work on the blue routes.
	var renamed db.Conversation
	blueAPIRequest(t, h, token, http.MethodPatch, "/api/blue/conversations/"+i64s(blue.ID), map[string]any{"pinned": true}, http.StatusOK, &renamed)
	if !renamed.Pinned {
		t.Fatalf("blue pin failed: %+v", renamed)
	}
	blueAPIRequest(t, h, token, http.MethodGet, "/api/blue/conversations/"+i64s(blue.ID)+"/messages", nil, http.StatusOK, nil)
	blueAPIRequest(t, h, token, http.MethodGet, "/api/blue/conversations/"+i64s(blue.ID)+"/side-questions", nil, http.StatusOK, nil)
	blueAPIRequest(t, h, token, http.MethodPost, "/api/blue/conversations/delete/batch", map[string]any{"ids": []int64{blue.ID}}, http.StatusOK, nil)
	if c, _ := pg.GetConversation(blue.ID); c != nil {
		t.Fatal("blue batch delete left the conversation")
	}
}
