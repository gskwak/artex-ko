package db

// NormalizeTeam maps any value other than "blue" to the red team, so callers
// that predate team ownership (tasks, task categories) keep red team behavior.
func NormalizeTeam(team string) string {
	if team == "blue" {
		return "blue"
	}
	return "red"
}
