package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A server that the command starts must not hold up record, and must still be
// able to write errors after whynot has exited.
func TestRecordDoesNotWaitForPrograms(t *testing.T) {
	needsUnix(t, "/bin/sh")
	t.Parallel()
	b := newBox(t)
	log, err := os.Create(b.dir + "/log")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(self, "record", "-o", "r.json", "--", "/bin/sh", "-c",
		"(sleep 6; echo late one >&2; echo late two >&2; touch survived) & echo early >&2; exit 3")
	cmd.Dir, cmd.Stdout, cmd.Stderr = b.dir, log, log
	cmd.Env = []string{"WHYNOT_TEST_MAIN=1", "HOME=" + b.dir, "PATH=/usr/bin:/bin"}
	start := time.Now()
	_ = cmd.Run()
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
	if c := cmd.ProcessState.ExitCode(); c != 3 {
		t.Errorf("exit %d", c)
	}
	if s, err := loadFile(b.dir + "/r.json"); err != nil || !strings.Contains(s.Stderr, "early") {
		t.Errorf("recorded %q, %v", s.Stderr, err)
	}
	for i := 0; i < 150 && !exists(b.dir+"/survived"); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	out, _ := os.ReadFile(b.dir + "/log")
	if !strings.Contains(string(out), "late one\nlate two\n") || !exists(b.dir+"/survived") {
		t.Errorf("the program left running lost its errors:\n%s", out)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestClueFromTheRecordedError(t *testing.T) {
	t.Parallel()
	b := newBox(t)
	b.write("job", "#!/bin/sh\n[ -f ready ] && exit 0\necho 'job: faketool: command not found' >&2\nexit 127\n")
	b.whynot(side{env: []string{"MODE=ci"}}, "record", "--", "./job")
	b.write("ready", "")
	b.whynot(side{}, "record", "--", "./job")
	out, code := b.whynot(side{}, "explain", "--yes")
	if code != 3 || !strings.Contains(out, "still passes") || !strings.Contains(out, "A clue, not proven: `faketool`") {
		t.Errorf("exit %d\n%s", code, out)
	}
}
