package server

import (
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// blueChatAgentKey is the case-analysis agent. It belongs to the blue team but
// runs only through the case-analysis direct-LLM path, never through chat.
const blueChatAgentKey = "blue_analyst"

// The blue team chat is a copy of the red team chat: the same agent runtime
// (tools, MCP, skills, approvals, uploads, mentions, side questions), served
// under /api/blue/conversations. Isolation comes from agent ownership: every
// conversation inherits the team of its agent, and each route prefix accepts
// only its own team's agents and conversations (see requestTeam / agentTeam).
func (s *Server) registerBlueChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/blue/agents", s.blueListChatAgents)
	mux.HandleFunc("POST /api/blue/agents", s.pgCreateAgent) // Custom blue team chat agent.
	mux.HandleFunc("GET /api/blue/conversations", s.pgListConversations)
	mux.HandleFunc("POST /api/blue/conversations", s.pgCreateConversation)
	mux.HandleFunc("POST /api/blue/conversations/delete/batch", s.pgDeleteConversationsBatch)
	mux.HandleFunc("PATCH /api/blue/conversations/{id}", s.pgRenameConversation)
	mux.HandleFunc("PATCH /api/blue/conversations/{id}/profile", s.pgUpdateConversation)
	mux.HandleFunc("DELETE /api/blue/conversations/{id}", s.pgDeleteConversation)
	mux.HandleFunc("GET /api/blue/conversations/{id}/messages", s.pgConversationMessages)
	mux.HandleFunc("POST /api/blue/conversations/{id}/messages", s.pgSendConversationMessage)
	mux.HandleFunc("POST /api/blue/conversations/{id}/stop", s.pgStopConversation)
	mux.HandleFunc("GET /api/blue/conversations/{id}/messages/{seq}", s.pgConversationMsgDetail)
}

// requestTeam reports which team's chat an HTTP request addresses.
func requestTeam(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/blue/") {
		return db.TeamBlue
	}
	return db.TeamRed
}

// agentTeam returns the team that owns agentKey. A conversation whose agent was
// deleted stays with the red team, where conversations always lived before.
func agentTeam(a *db.Agent, agentKey string) string {
	if a != nil && a.Team != "" {
		return a.Team
	}
	if agentKey == blueChatAgentKey {
		return db.TeamBlue
	}
	return db.TeamRed
}

// conversationTeams maps every agent key to its team for list filtering.
func conversationTeams(pg *db.DB) (map[string]string, error) {
	agents, err := pg.ListAgents()
	if err != nil {
		return nil, err
	}
	teams := make(map[string]string, len(agents))
	for _, a := range agents {
		teams[a.Key] = agentTeam(a, a.Key)
	}
	return teams, nil
}

func teamOfKey(teams map[string]string, agentKey string) string {
	if team, ok := teams[agentKey]; ok {
		return team
	}
	return agentTeam(nil, agentKey)
}

// conversationInTeam reports whether conversation c belongs to team.
func conversationInTeam(pg *db.DB, c *db.Conversation, team string) (bool, error) {
	a, err := pg.GetAgentByKey(c.AgentKey)
	if err != nil {
		return false, err
	}
	return agentTeam(a, c.AgentKey) == team, nil
}

// blueListChatAgents lists the agents the blue team chat can start: blue team
// conversational agents. The case-analysis agent is excluded.
func (s *Server) blueListChatAgents(w http.ResponseWriter, _ *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	all, err := pg.ListAgents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	agents := make([]*db.Agent, 0)
	for _, a := range all {
		if agentTeam(a, a.Key) == db.TeamBlue && !blueAnalysisOnlyAgent(a, a.Key) {
			agents = append(agents, a)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agentDTOs(agents)})
}
