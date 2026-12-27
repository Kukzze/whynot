package main

// The simple version of run_unix.go. What whynot cannot do on Windows yet gives
// an error here, so that it never passes for an answer.

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

var errNotYet = errors.New("whynot cannot run a command again on Windows yet")

// executable says if there is a file to run. Which ones Windows can start depends
// on their names and PATHEXT, and whynot does not look at those yet.
func executable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// copyErr fails the way it does without tee. record then leaves the command's
// errors alone, and saves no copy of them.
func copyErr(*tail) (*os.File, func(), error) { return nil, nil, errors.New("there is no tee") }

// passedOn are Ctrl-C and the closing of the console. The console sends those to
// the command as well, so whynot only has to outlive it.
var passedOn = []os.Signal{syscall.SIGINT, syscall.SIGTERM}

// keyboard has nothing to tell apart: the command gets every Ctrl-C that whynot gets.
type keyboard struct{}

func watchKeyboard() *keyboard { return &keyboard{} }

func (*keyboard) sent() bool { return true }

func (*keyboard) stop() {}

func openTerminal() (master, slave *os.File, err error) { return nil, nil, errNotYet }

// ownSession keeps a Ctrl-C for whynot away from a test run.
func ownSession(cmd *exec.Cmd, _ Context) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// endGroup ends only the command itself. Ending what it started too probably
// needs a job object.
func endGroup(cmd *exec.Cmd) { _ = cmd.Process.Kill() }

// setLimits has nothing to set: Windows has no umask and no open-file limit. It
// fails for now, so that no test run starts until endGroup can end all of it.
func setLimits(Context) (func(), error) { return nil, errNotYet }

// canOpen says yes only to 0, which stands for no limit.
func canOpen(limit uint64) bool { return limit == 0 }

func mostFiles() string { return "none, because Windows has no such limit" }
