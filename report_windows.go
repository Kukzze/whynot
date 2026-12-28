package main

// What report.go needs from Windows: lines to copy that work in PowerShell and
// in cmd.

import (
	"os"
	"regexp"
	"strings"

	"golang.org/x/sys/windows"
)

var (
	// Neither shell reads anything special in these.
	windowsWord = regexp.MustCompile(`^[\w+=:./\\-]+$`)
	// PowerShell takes a curly quote for a straight one.
	singleQuote = regexp.MustCompile(`['‘’‚‛]`)
)

// shellQuote writes a text for both shells. They only agree on double quotes,
// and on what is in them if there is nothing that one of the two replaces.
func shellQuote(s string) string {
	switch {
	case windowsWord.MatchString(s):
		return s
	case !strings.ContainsAny(s, "\"“”„$`%"):
		return `"` + s + `"`
	}
	return powerShellQuote(s)
}

// powerShellQuote is for a text that PowerShell has to take as it is.
func powerShellQuote(s string) string {
	return "'" + singleQuote.ReplaceAllString(s, "$0$0") + "'"
}

// readsEscapes says if a terminal understands color codes. A console does so
// only after a program asks for it.
func readsEscapes(f *os.File) bool {
	var mode uint32
	console := windows.Handle(f.Fd())
	return windows.GetConsoleMode(console, &mode) == nil &&
		windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
