package internal

import "strings"

// EscapeLike escapes the LIKE wildcard characters in s so a user-supplied
// keyword matches literally. Queries must pair it with ESCAPE '!'.
func EscapeLike(s string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s)
}
