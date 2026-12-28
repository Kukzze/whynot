package main

// What run.go needs from Windows. What whynot cannot do here yet gives an error, so
// that it never passes for an answer.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

var errNotYet = errors.New("whynot cannot run a command again on Windows yet")

// separators are what a name has when it says which folder the program is in.
const separators = `\/:`

// splitPath splits PATH, or another list of folders. A folder can be in quotes,
// with a ; in its name. Empty parts mean nothing here.
func splitPath(s string) []string {
	var parts []string
	start, quoted := 0, false
	for i := 0; i <= len(s); i++ {
		switch {
		case i < len(s) && s[i] == '"':
			quoted = !quoted
		case i == len(s) || (s[i] == ';' && !quoted):
			if p := s[start:i]; strings.Trim(p, `" `) != "" {
				parts = append(parts, p)
			}
			start = i + 1
		}
	}
	return parts
}

// findProgram looks in PATH and not in the current folder first. cmd does look
// there first, and PowerShell does not. whynot starts the program itself, and
// neither its own command line nor a recording says which of the two it was
// typed in. To guess could mean to test another program than the one that
// failed. .\tool means the same in both, so that is how to call one in the
// current folder, and the error says so.
//
// typed is the full path too, because a batch file cannot be started by a name
// such as ./job.cmd: cmd takes the / for the start of an option.
func findProgram(name string, c Context) (typed, full string, err error) {
	abs := func(p string) string {
		switch {
		case filepath.IsAbs(p):
			return filepath.Clean(p)
		case os.IsPathSeparator(p[0]): // on the same drive
			return filepath.Clean(filepath.VolumeName(c.Cwd) + p)
		}
		return filepath.Join(c.Cwd, p)
	}
	exts := extensions(c.Env)
	if strings.ContainsAny(name, separators) {
		p := fileToRun(abs(name), exts)
		if p == "" {
			if !executable(abs(name)) {
				return "", "", fmt.Errorf("%s: No such file or directory", name)
			}
			p = abs(name)
		}
		return p, p, canStart(name, p)
	}
	if name != "" {
		for _, d := range splitPath(searchPath(c.Env)) {
			if p := fileToRun(abs(strings.ReplaceAll(d, `"`, "")+`\`+name), exts); p != "" {
				return p, p, canStart(name, p)
			}
		}
		if fileToRun(abs(name), exts) != "" {
			return "", "", fmt.Errorf(`%s: command not found. There is one in the folder this runs in, so call it .\%s`, name, name)
		}
	}
	return "", "", fmt.Errorf("%s: command not found", name)
}

// extensions are the ones that a program can have when its name is given
// without one.
func extensions(env map[string]string) []string {
	list := env["PATHEXT"]
	if list == "" {
		list = ".COM;.EXE;.BAT;.CMD"
	}
	var exts []string
	for _, e := range strings.Split(strings.ToLower(list), ";") {
		if e = strings.TrimPrefix(strings.TrimSpace(e), "."); e != "" {
			exts = append(exts, "."+e)
		}
	}
	return exts
}

// fileToRun returns the file that a path stands for, or "" when there is none. A
// name that has an extension works as it is.
func fileToRun(path string, exts []string) string {
	if filepath.Ext(path) != "" && executable(path) {
		return path
	}
	for _, e := range exts {
		if executable(path + e) {
			return path + e
		}
	}
	return ""
}

// canStart gives an error for a file that needs another program to run it. A
// shell knows which one, from PATHEXT and the settings of Windows. whynot does
// not, so it does not guess.
func canStart(name, path string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com", ".bat", ".cmd":
		return nil
	}
	return cannotRun(name, "Windows starts only .exe, .com, .bat and .cmd files by itself. Put the program that runs it in front, as in: powershell -File job.ps1")
}

// cannotRun is the error for something that is there and does not start. The
// type makes startCode return 126, as for a file that may not be run elsewhere.
func cannotRun(name, why string) error {
	return &os.PathError{Op: "cannot run", Path: name, Err: errors.New(why)}
}

// executable says if there is a file. Its name decides if Windows can start it.
func executable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// scriptArgv is how the code given with -c is run. SHELL is normally not set on
// Windows, and then a line of code is for cmd. Git Bash does set it.
func scriptArgv(c Context) []string {
	sh := c.Env["SHELL"]
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(sh)), ".exe") {
	case "powershell", "pwsh":
		return []string{sh, "-NoProfile", "-Command", c.Script}
	case ".": // not set
		if sh = c.Env["COMSPEC"]; sh == "" {
			sh = "cmd.exe"
		}
		fallthrough
	case "cmd":
		return []string{sh, "/d", "/s", "/c", c.Script}
	}
	return []string{sh, "-c", c.Script}
}

// reference is how code names a variable, in cmd, PowerShell and Git Bash.
var reference = regexp.MustCompile(`(?i)"?(%\w+%|\$(env:)?\w+|\$\{(env:)?\w+\})"?`)

func start(cmd *exec.Cmd, c Context) error {
	line, err := commandLine(cmd, c)
	if err != nil {
		return err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = line
	err = cmd.Start()
	if errors.Is(err, windows.ERROR_BAD_EXE_FORMAT) || errors.Is(err, windows.ERROR_EXE_MACHINE_TYPE_MISMATCH) {
		return fmt.Errorf("%s: %w", cmd.Args[0], errBinary)
	}
	return err
}

// commandLine writes the arguments for cmd, which also runs .bat and .cmd files.
// It reads them by rules of its own. For any other program it returns "", and Go
// writes them.
func commandLine(cmd *exec.Cmd, c Context) (string, error) {
	line := `"` + cmd.Path + `"`
	if c.Script != "" && strings.EqualFold(filepath.Base(cmd.Path), "cmd.exe") {
		code := strings.TrimRight(c.Script, "\r\n")
		if strings.ContainsAny(code, "\r\n") {
			return "", cannotRun("this code", "cmd would only run its first line. Put it in a .cmd file")
		}
		return line + ` /d /s /c "` + code + `"`, nil // /s takes off these two quotes, and no others
	}
	if ext := strings.ToLower(filepath.Ext(cmd.Path)); ext != ".bat" && ext != ".cmd" {
		return "", nil
	}
	for _, a := range cmd.Args[1:] {
		if strings.Count(a, "%") > 1 || strings.ContainsAny(a, "\r\n") || (strings.Contains(a, `"`) && strings.ContainsAny(a, "&|<>^")) {
			return "", cannotRun(cmd.Args[0], "cmd runs this file, and it would change the argument "+shellQuote(clean(a, 200)))
		}
		line += " " + batchArg(a)
	}
	return `"` + line + `"`, nil // Windows puts "cmd /c" in front, and cmd takes off these two quotes
}

// batchArg writes an argument the way Go does, and puts quotes around more of
// them: without, cmd would run what comes after an &.
func batchArg(a string) string {
	if strings.ContainsAny(a, "&|<>()^") && !strings.ContainsAny(a, " \t\"") {
		ends := len(a) - len(strings.TrimRight(a, `\`)) // each \ before a quote has to be there twice
		return `"` + a + strings.Repeat(`\`, ends) + `"`
	}
	return syscall.EscapeArg(a)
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
