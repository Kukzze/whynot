package main

import (
	"os"
	"strings"
	"testing"
)

// Windows ignores the case of a name, and has no umask and no open-file limit.
func TestRecordingsFromWindows(t *testing.T) {
	from := func(system string, env map[string]string) Snapshot {
		s := Snapshot{OS: system, Context: Context{Argv: []string{"x"}, Env: env, Umask: 0o022}}
		if system == "linux" {
			s.Context.Umask, s.Context.NoFile = 0o077, 1024
		}
		return s
	}
	for _, c := range []struct{ good, bad, want string }{
		{"windows", "windows", "MODE"},
		{"linux", "linux", "MODE Mode SYSTEMROOT SystemRoot"},
		{"windows", "linux", "MODE Mode SYSTEMROOT SystemRoot"},
		{"linux", "windows", "MODE Mode SYSTEMROOT SystemRoot"},
	} {
		good := from(c.good, map[string]string{"SYSTEMROOT": "x", "MODE": "a"})
		bad := from(c.bad, map[string]string{"SystemRoot": "x", "Mode": "b"})
		var names []string
		_, _, factors, _, _ := compare(good, bad, "", nil, true)
		for _, f := range factors {
			names = append(names, f.Name)
		}
		if got := strings.Join(names, " "); got != c.want {
			t.Errorf("%s and %s: got %q, want %q", c.good, c.bad, got, c.want)
		}
	}

	b := newBox(t)
	host, _ := os.Hostname()
	b.write("good.json", `{"version":1,"host":"`+host+`","os":"linux","context":{"argv":["x"],"cwd":"/","env":{}}}`)
	b.write("bad.json", `{"version":1,"host":"`+host+`","os":"windows","exit_code":1,"context":{"argv":["x"],"cwd":"/","env":{}}}`)
	if out, code := b.whynot(side{}, "explain", "--yes", "good.json", "bad.json"); code != 2 || !strings.Contains(out, "one recording is from Windows and the other is not") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestLostProgram(t *testing.T) {
	needsUnix(t, "programs without an extension")
	b := newBox(t)
	b.write("fake_dump", "#!/bin/sh\nexit 0\n")
	fixed := Context{Env: map[string]string{"PATH": b.dir}}
	for _, output := range []string{
		"zsh: command not found: fake_dump",
		"sh: 1: fake_dump: not found",
		"bash: fake_dump: command not found",
		"env: ‘fake_dump’: No such file or directory",
		"FileNotFoundError: [Errno 2] No such file or directory: 'fake_dump'",
		`exec: "fake_dump": executable file not found in $PATH`,
		"fish: Unknown command: fake_dump",
	} {
		if got := lostProgram(output, fixed); got != "fake_dump" {
			t.Errorf("%q: got %q, want fake_dump", output, got)
		}
	}
	if got := lostProgram("fish: Unknown command: fakemissing", fixed); got != "" {
		t.Errorf("program missing in both setups: got %q", got)
	}
	b.write("faketool", "#!/bin/sh\nexit 0\n")
	if got := lostProgram("Error: spawn faketool ENOENT", fixed); got != "faketool" {
		t.Errorf("Node spawn error: got %q, want faketool", got)
	}
}

func TestNodeSpawnClue(t *testing.T) {
	got := clue("Error: spawn faketool ENOENT", failing{})
	for _, want := range []string{"`faketool`", "working folder", "Node's ENOENT can mean"} {
		if !strings.Contains(got, want) {
			t.Errorf("clue = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "is not installed there") {
		t.Errorf("clue guesses the program is missing: %q", got)
	}

	for _, output := range []string{
		"Error: ENOENT: no such file or directory, open 'x.txt'",
		"Error: spawn /opt/app/run ENOENT",
	} {
		if got := clue(output, failing{code: 1}); got != "" {
			t.Errorf("clue(%q) = %q, want no program clue", output, got)
		}
	}
}

func TestFailedToRunCommandClue(t *testing.T) {
	for _, output := range []string{
		"timeout: failed to run command 'faketool': No such file or directory",
		"nohup: failed to run command ‘faketool’: No such file or directory",
	} {
		if got := clue(output, failing{code: 127}); !strings.Contains(got, "`faketool`") {
			t.Errorf("clue(%q) = %q, want it to contain `faketool`", output, got)
		}
	}
	if got := clue("timeout: failed to run command 'faketool': Permission denied", failing{code: 127}); got != "" {
		t.Errorf("clue = %q, want no clue", got)
	}
}

func TestMakeXargsClue(t *testing.T) {
	for _, output := range []string{
		"make: faketool: No such file or directory",
		"make[1]: faketool: No such file or directory",
		"xargs: faketool: No such file or directory",
	} {
		if got := clue(output, failing{code: 127}); !strings.Contains(got, "`faketool`") {
			t.Errorf("clue(%q) = %q, want it to contain `faketool`", output, got)
		}
	}
	if got := clue("cat: notes.txt: No such file or directory", failing{code: 1}); got != "" {
		t.Errorf("clue = %q, want no clue", got)
	}
}
