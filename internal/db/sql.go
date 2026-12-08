package db

import (
	"strings"
)

// Conservative classification: ambiguous SQL stays on the result-producing path.
func isExec(text string) bool {
	body, e := leadingSQL(text)
	if e != nil {
		return false
	}
	words := strings.Fields(body)
	if len(words) == 0 {
		return false
	}
	switch strings.ToUpper(words[0]) {
	case "CREATE", "ALTER", "DROP", "TRUNCATE", "GRANT", "REVOKE", "BEGIN", "COMMIT", "ROLLBACK", "SET", "USE":
		return true
	case "INSERT", "UPDATE", "DELETE", "MERGE":
		u := strings.ToUpper(body)
		return !strings.Contains(u, "RETURNING") && !strings.Contains(u, "OUTPUT")
	}
	return false
}
