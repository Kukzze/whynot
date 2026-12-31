//go:build unix

package main

import (
	"os"
	"strings"
)

func shellQuote(s string) string {
	// Zsh expands an initial = as a path, even in an assignment value.
	if plainWord.MatchString(s) && !strings.HasPrefix(s, "=") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// readsEscapes says if a terminal understands color codes.
func readsEscapes(*os.File) bool { return true }
