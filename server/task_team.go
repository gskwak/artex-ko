package server

import (
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// requestTaskTeam reports which team's task workspace a request addresses.
// Blue routes (/api/blue/...) and ?team=blue address the blue team; every
// other request keeps the red team behavior that predates team ownership.
func requestTaskTeam(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/blue/") {
		return "blue"
	}
	return db.NormalizeTeam(r.URL.Query().Get("team"))
}

// taskInTeam reports whether task t belongs to team.
func taskInTeam(t *Task, team string) bool {
	return t != nil && db.NormalizeTeam(t.Team) == db.NormalizeTeam(team)
}
