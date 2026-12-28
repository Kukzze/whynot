//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// The program that these tests run, under the names they give it. Its first
// argument says what it does.
const helperSource = `package main

import (
	"fmt"
	"os"
	"os/exec"
)

func fail(a ...any) {
	fmt.Fprintln(os.Stderr, a...)
	os.Exit(3)
}

func main() {
	args := os.Args[2:]
	switch os.Args[1] {
	case "need":
		if os.Getenv(args[0]) == "" {
			fail(args[0], "is not set")
		}
	case "show":
		fmt.Printf("%q\n", args)
	case "console": // runs a program in the console that this one has
		in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
		if err != nil {
			fail(err)
		}
		out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
		if err != nil {
			fail(err)
		}
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
		if err := cmd.Run(); err != nil {
			fail(err)
		}
	}
}
`

var buildHelper = sync.OnceValues(func() ([]byte, error) {
	var err error
	if built, err = os.MkdirTemp("", "whynot-test"); err != nil {
		return nil, err
	}
	source, program := filepath.Join(built, "helper.go"), filepath.Join(built, "helper.exe")
	if err := os.WriteFile(source, []byte(helperSource), 0o600); err != nil {
		return nil, err
	}
	if out, err := exec.Command("go", "build", "-o", program, source).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%w\n%s", err, out)
	}
	return os.ReadFile(program)
})

// windowsBox has the program in it under these names.
func windowsBox(t *testing.T, names ...string) box {
	t.Helper()
	program, err := buildHelper()
	if err != nil {
		t.Fatal(err)
	}
	b := newBox(t)
	for _, n := range names {
		b.write(n, string(program))
	}
	return b
}

var system32 = os.Getenv("SystemRoot") + `\System32`

// quiet is a value that nothing may show, once it is in a variable with a name
// that asks for it.
const quiet = "quiet-quiet-quiet"

func hush(name string) string { return name + "=" + quiet }

// at puts the folder of the test where an @ is.
func (b box) at(s string) string { return strings.ReplaceAll(s, "@", b.dir) }

// native runs whynot with no other variables than these and the ones in s.
func (b box) native(s side, args ...string) (string, int) {
	b.t.Helper()
	cmd := exec.Command(self)
	for _, a := range args {
		cmd.Args = append(cmd.Args, b.at(a))
	}
	cmd.Dir = filepath.Join(b.dir, s.cwd)
	cmd.Env = []string{"WHYNOT_TEST_MAIN=1", `WHYNOT_DIR=` + b.dir + `\store`, "Path=" + system32, "SystemRoot=" + os.Getenv("SystemRoot")}
	for _, e := range s.env {
		cmd.Env = append(cmd.Env, b.at(e))
	}
	out, _ := cmd.CombinedOutput()
	return string(out), cmd.ProcessState.ExitCode()
}

func TestFindProgramOnWindows(t *testing.T) {
	b := newBox(t)
	for _, n := range []string{`tools\a.exe`, `tools\b.cmd`, `tools\b.vbs`, `tools\c.txt`, `tools\noext`, `tools\v3.12.exe`, `a;b\d.exe`, "here.exe", "script.sh", "tool.py"} {
		b.write(n, "")
	}
	drive := filepath.VolumeName(b.dir)
	for _, c := range []struct{ name, path, ext, want string }{
		{"a", `@\tools`, "", `@\tools\a.exe`},
		{"A.EXE", `@\tools`, "", `@\tools\A.EXE`},
		{"a", `C:\no;"";"@\tools";;`, "", `@\tools\a.exe`},
		{"d", `"@\a;b"`, "", `@\a;b\d.exe`},
		{"b", `@\tools`, "", `@\tools\b.cmd`},
		{"b", `@\tools`, ".VBS;.CMD", "b: cannot run"}, // a shell takes the first one
		{"b", `@\tools`, ".exe", "b: command not found"},
		{"b.cmd", `@\tools`, ".exe", `@\tools\b.cmd`}, // it says which one
		{"c", `@\tools`, "", "c: command not found"},
		{"noext", `@\tools`, "", "noext: command not found"},
		{"v3.12", `@\tools`, "", `@\tools\v3.12.exe`},
		{"here", `@\tools`, "", `here: command not found. There is one in the folder this runs in, so call it .\here`},
		{"here", `@\tools;.`, "", `@\here.exe`},
		{`.\here`, "", "", `@\here.exe`},
		{"./here.exe", "", "", `@\here.exe`},
		{`tools/a`, "", "", `@\tools\a.exe`},
		{`tools\..\here`, "", "", `@\here.exe`},
		{`@\tools\a`, "", "", `@\tools\a.exe`},
		{strings.TrimPrefix(b.dir, drive) + `\here`, "", "", `@\here.exe`},
		{`.\script.sh`, "", "", `.\script.sh: cannot run`},
		{`.\tools\noext`, "", "", `.\tools\noext: cannot run`},
		{`.\tool`, "", ".EXE;.PY", `.\tool: cannot run`},
		{`.\tools`, "", "", `.\tools: No such file or directory`},
		{"", `@\tools`, "", ": command not found"},
	} {
		env := map[string]string{"PATH": b.at(c.path)}
		if c.ext != "" {
			env["PATHEXT"] = c.ext
		}
		got, err := lookPath(b.at(c.name), Context{Cwd: b.dir, Env: env})
		if err != nil {
			got = err.Error()
			var p *os.PathError
			if errors.As(err, &p) {
				got = p.Path + ": " + p.Op
			}
		}
		if got != b.at(c.want) {
			t.Errorf("%q in %q (%s): got %s, want %s", c.name, c.path, c.ext, got, b.at(c.want))
		}
	}
	if got := splitPath(`C:\a;"";"C:\b;c"; ;D:\`); len(got) != 3 || strings.Join(got, ";") != `C:\a;"C:\b;c";D:\` {
		t.Errorf("%q", got)
	}
	if got := searchPath(map[string]string{}); got != "" {
		t.Errorf("without PATH: %s", got)
	}
}

// cmd reads the arguments of a batch file first, and must run nothing in them.
func TestBatchFilesOnWindows(t *testing.T) {
	t.Parallel()
	b := windowsBox(t, "show.exe")
	b.write(`a b & c\job.cmd`, "@\"%~dp0..\\show.exe\" show %*\r\n")
	args := []string{"plain", "two words", "", "a&echo RAN", "x|more", "<in", ">out", "^", "(a)", `say "hi"`, `C:\my dir\`, `a&b\`, `{"a": 1}`, "50%", "a=b", "é日ü"}
	for _, path := range []string{`@\a b & c\job.cmd`, `a b & c/job`} {
		out, code := b.native(side{}, append([]string{"record", "-o", "r.json", "--", path}, args...)...)
		if want := fmt.Sprintf("%q\n", args); code != 0 || !strings.HasPrefix(out, want) {
			t.Errorf("exit %d, got\n%swant\n%s", code, out, want)
		}
	}
	for _, a := range []string{"%PATH%", "one\ntwo", `"&echo RAN`} {
		if out, code := b.native(side{}, "record", "-o", "r.json", "--", `.\a b & c\job`, a); code != 126 || !strings.Contains(out, "would change the argument") || strings.Contains(out, "\nRAN") {
			t.Errorf("%q: exit %d\n%s", a, code, out)
		}
	}
	b.write("seven.bat", "@exit /b 7\r\n")
	if out, code := b.native(side{}, "record", "-o", "r.json", "--", "./seven.bat"); code != 7 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

const powerShell = `\WindowsPowerShell\v1.0\powershell.exe`

func TestCodeOnWindows(t *testing.T) {
	t.Parallel()
	b := newBox(t)
	for _, c := range []struct {
		shell, code string
		exit        int
		want        string
	}{
		{"", `echo "a b" & exit 5`, 5, "\"a b\" \r\n"},
		{"", "echo %SHELL%\r\n", 0, "%SHELL%\r\n"},
		{system32 + `\cmd.exe`, `echo "%SystemRoot%"`, 0, `"` + os.Getenv("SystemRoot") + "\"\r\n"},
		{system32 + powerShell, `$a = "a  b"; "$a '1'"; exit 6`, 6, "a  b '1'\r\n"},
		{"", "echo one\necho two", 126, "cannot run this code: cmd would only run its first line"},
		{`C:\no\bash.exe`, "true", 127, `C:\no\bash.exe: No such file or directory`},
	} {
		s := side{}
		if c.shell != "" {
			s.env = []string{"SHELL=" + c.shell}
		}
		if out, code := b.native(s, "record", "-o", "r.json", "-c", c.code); code != c.exit || !strings.HasPrefix(out, c.want) {
			t.Errorf("%s %q: exit %d, got %q", c.shell, c.code, code, out)
		}
	}
	// To name a secret is not to show one.
	for _, code := range []string{"echo --token %MY_TOKEN%", "echo --token $env:MY_TOKEN", "echo --token ${env:MY_TOKEN}"} {
		if out, _ := b.native(side{}, "record", "-o", "r.json", "-c", code); strings.Contains(out, "careful") {
			t.Errorf("%s:\n%s", code, out)
		}
	}
	if got := scriptArgv(Context{Script: "x", Env: map[string]string{"SHELL": `C:\Program Files\Git\usr\bin\bash.exe`}}); got[1] != "-c" {
		t.Errorf("Git Bash: %q", got)
	}
}

func TestRecordOnWindows(t *testing.T) {
	t.Parallel()
	b := windowsBox(t, "job.exe")
	b.write("damaged.exe", "no program")
	b.write("job.ps1", "exit 0")
	for _, c := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{`.\job.exe`, "show", "a b", `c "d"`}, 0, `["a b" "c \"d\""]` + "\n"},
		{[]string{`.\job.exe`, "need", "NOTHING"}, 3, "NOTHING is not set\n"},
		{[]string{"no-such-program"}, 127, "no-such-program: command not found\n"},
		{[]string{`.\damaged.exe`}, 126, `.\damaged.exe: cannot run this program: it is damaged`},
		{[]string{`.\job.ps1`}, 126, `cannot run .\job.ps1: Windows starts only`},
	} {
		if out, code := b.native(side{}, append([]string{"record", "-o", "r.json", "--"}, c.args...)...); code != c.exit || !strings.HasPrefix(out, c.want) {
			t.Errorf("%q: exit %d\n%s", c.args, code, out)
		}
	}
}

func TestTerminalOnWindows(t *testing.T) {
	t.Parallel()
	b := windowsBox(t, "job.exe")
	for _, inOne := range []bool{false, true} {
		cmd := exec.Command(self)
		if inOne { // a new one, that nobody sees
			cmd = exec.Command(b.dir+`\job.exe`, "console", self)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		}
		cmd.Args = append(cmd.Args, "record", "-o", "r.json", "--", `.\job.exe`, "show")
		cmd.Dir, cmd.Env = b.dir, []string{"WHYNOT_TEST_MAIN=1", "PATH=" + system32}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		s, err := loadFile(b.dir + `\r.json`)
		if want := [3]bool{inOne, inOne, inOne}; err != nil || s.Context.TTY != want || (s.Place == "terminal") != inOne {
			t.Errorf("in a console %v: %v, recorded %v in %q", inOne, err, s.Context.TTY, s.Place)
		}
	}
}

func TestNamesIgnoreCaseOnWindows(t *testing.T) {
	t.Parallel()
	b := windowsBox(t, "job.exe")
	job := []string{"--", `.\job.exe`, "need", "regION"}
	b.native(side{env: []string{"Mode=x", "Region=eu", hush("My_Token"), "ComSpec=c"}}, append([]string{"record", "-o", "good.json"}, job...)...)
	b.native(side{env: []string{"PATH=" + system32, "MODE=x", hush("MY_TOKEN"), "COMSPEC=c"}}, append([]string{"record", "-o", "bad.json"}, job...)...)
	out, code := b.native(side{}, "explain", "--list", "good.json", "bad.json")
	if code != 0 || strings.Contains(strings.ToUpper(out), "MODE") || strings.Contains(out, "PATH") || strings.Contains(out, "COMSPEC") || !strings.Contains(out, "Region") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if got := fmt.Sprint(oneName([]string{"Path=1", `=C:=C:\x`, "Foo=1", "PATH=2", "FOO=3"})); got != `[FOO=3 PATH=2 =C:=C:\x]` {
		t.Error(got)
	}
}

func TestNotOnWindowsYet(t *testing.T) {
	t.Parallel()
	b := windowsBox(t, "job.exe")
	for _, place := range []string{"cron", "ci", "ssh"} {
		if out, code := b.native(side{}, place, "--yes", "--", `.\job.exe`, "show"); code != 2 || !strings.Contains(out, place+" does not work on Windows yet") {
			t.Errorf("%s: exit %d\n%s", place, code, out)
		}
	}
	b.write("job.cmd", "@if not defined FOO exit 3\r\n")
	job := []string{"--", `.\job.cmd`}
	b.native(side{env: []string{"FOO=1"}}, append([]string{"record", "-o", "good.json"}, job...)...)
	b.native(side{}, append([]string{"record", "-o", "bad.json"}, job...)...)
	// It says nothing about how the lines of a batch file end.
	if out, code := b.native(side{}, "explain", "--yes", "good.json", "bad.json"); code != 3 || !strings.HasSuffix(out, "\n  whynot cannot run a command again on Windows yet\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestEnvAndDiffOnWindows(t *testing.T) {
	t.Parallel()
	b := newBox(t)
	b.write(`sub\x`, "")
	there := side{cwd: "sub", env: []string{`Path=C:\both;C:\there only`, hush("API_TOKEN"), "MODE=a"}}
	out, code := b.native(there, "env")
	if code != 0 || !strings.Contains(out, b.at(`folder         @\sub`)) || !strings.Contains(out, "machine        windows/") || !strings.Contains(out, "\nPATH=C:\\both;C:\\there only\n") || strings.Contains(out, quiet) {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, w := range []string{"umask", "open files", "uid", "time zone"} { // Windows has none, or does not say
		if strings.Contains(out, w) {
			t.Errorf("shows %q\n%s", w, out)
		}
	}
	if _, code := b.native(there, "env", "-o", `@\there.json`); code != 0 {
		t.Fatal(code)
	}
	out, _ = b.native(side{env: []string{`PATH=C:\both;C:\here only;`, "MODE=b"}}, "diff", "there.json")
	for _, w := range []string{`only in this shell: C:\here only`, `only in there.json: C:\there only`, "API_TOKEN", "set (hidden)", "MODE", "folder"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q\n%s", w, out)
		}
	}
}

func TestQuotesOnWindows(t *testing.T) {
	for s, want := range map[string]string{`.\job.cmd`: `.\job.cmd`, "a b": `"a b"`, "it's": `"it's"`, "$x": "'$x'", `say "hi"`: `'say "hi"'`, "": `""`, "a,b": `"a,b"`, "it’s $x": "'it’’s $x'"} {
		if got := shellQuote(s); got != want {
			t.Errorf("%q: got %s, want %s", s, got, want)
		}
	}
}
