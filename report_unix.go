//go:build unix

package main

import (
	"os"
	"strings"
)

func shellQuote(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// readsEscapes says if a terminal understands color codes.
func readsEscapes(*os.File) bool { return true }
