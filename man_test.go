package main

import (
	"os"
	"strings"
	"testing"
)

func TestManualCoversEverything(t *testing.T) {
	b, err := os.ReadFile("man/whynot.1")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range strings.Fields(commandWords) {
		if !strings.Contains(string(b), "\n.It Cm "+c+"\n") {
			t.Errorf("man/whynot.1 does not describe %q", c)
		}
	}
	for _, o := range strings.Fields(runWords) {
		if !strings.Contains(string(b), "\n.It Fl "+strings.TrimPrefix(o, "-")) {
			t.Errorf("man/whynot.1 does not describe %q", o)
		}
	}
}
