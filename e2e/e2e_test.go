//go:build e2e

// Package e2e runs the real hosts-gen binary as a subprocess.
package e2e

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "hosts-gen-e2e-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "hosts-gen")
	build := exec.Command("go", "build", "-o", binary, "../cmd/hosts-gen")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		_ = os.RemoveAll(dir)
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	code           int
}

func run(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return result{out.String(), errb.String(), code}
}

const golden = "../testdata/golden"

func goldenCases(t *testing.T) (ok, bad []string) {
	t.Helper()
	entries, err := os.ReadDir(golden)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(golden, e.Name(), "want.err")); err == nil {
			bad = append(bad, e.Name())
		} else {
			ok = append(ok, e.Name())
		}
	}
	return ok, bad
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRenderGolden(t *testing.T) {
	ok, _ := goldenCases(t)
	for _, c := range ok {
		t.Run(c, func(t *testing.T) {
			dir := filepath.Join(golden, c)
			r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json"))
			if r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if want := readFile(t, filepath.Join(dir, "want.hosts")); r.stdout != want {
				t.Fatalf("stdout differs\n--- got ---\n%s\n--- want ---\n%s", r.stdout, want)
			}
		})
	}
}

func TestRenderErrors(t *testing.T) {
	_, bad := goldenCases(t)
	for _, c := range bad {
		t.Run(c, func(t *testing.T) {
			dir := filepath.Join(golden, c)
			r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json"))
			if r.code != 1 {
				t.Fatalf("exit %d, want 1; stderr: %s", r.code, r.stderr)
			}
			if r.stdout != "" {
				t.Fatalf("stdout should be empty, got %q", r.stdout)
			}
			if want := strings.TrimSpace(readFile(t, filepath.Join(dir, "want.err"))); !strings.Contains(r.stderr, want) {
				t.Fatalf("stderr = %q, want containing %q", r.stderr, want)
			}
		})
	}
}

func TestErrorsHaveFileAndLine(t *testing.T) {
	dir := filepath.Join(golden, "err-bad-domain")
	r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json"))
	if !strings.Contains(r.stderr, "blocklists/bad.txt:3:") {
		t.Fatalf("stderr = %q", r.stderr)
	}
}

func TestStdinData(t *testing.T) {
	dir := filepath.Join(golden, "example")
	r := run(t, readFile(t, filepath.Join(dir, "data.json")), "render", "--root", filepath.Join(dir, "root"), "--data", "-")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if want := readFile(t, filepath.Join(dir, "want.hosts")); r.stdout != want {
		t.Fatal("stdin render differs from golden")
	}
}

func TestBadData(t *testing.T) {
	root := filepath.Join(golden, "example", "root")
	for _, in := range []string{"[1,2]", "not json", `{} {}`, ""} {
		r := run(t, in, "render", "--root", root, "--data", "-")
		if r.code != 1 {
			t.Errorf("data %q: exit %d, want 1", in, r.code)
		}
	}
	r := run(t, "", "render", "--root", root, "--data", filepath.Join(t.TempDir(), "missing.json"))
	if r.code != 1 {
		t.Errorf("missing data file: exit %d", r.code)
	}
}

func TestOutputFileAtomic(t *testing.T) {
	dir := filepath.Join(golden, "example")
	out := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json"), "-o", out)
	if r.code != 0 || r.stdout != "" {
		t.Fatalf("exit %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
	if got, want := readFile(t, out), readFile(t, filepath.Join(dir, "want.hosts")); got != want {
		t.Fatal("output file differs from golden")
	}
	st, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want 0644", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(out))
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestFailedRenderKeepsOldOutput(t *testing.T) {
	dir := filepath.Join(golden, "err-cycle")
	out := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "-o", out)
	if r.code != 1 {
		t.Fatalf("exit %d", r.code)
	}
	if readFile(t, out) != "old" {
		t.Fatal("old output was changed")
	}
}

func TestDeterministic(t *testing.T) {
	dir := filepath.Join(golden, "includes")
	args := []string{"render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json")}
	a, b := run(t, "", args...), run(t, "", args...)
	if a.stdout == "" || a.stdout != b.stdout {
		t.Fatal("output differs between runs")
	}
}

func TestWarningOnStderr(t *testing.T) {
	dir := filepath.Join(golden, "includes")
	r := run(t, "", "render", "--root", filepath.Join(dir, "root"), "--data", filepath.Join(dir, "data.json"))
	if r.code != 0 || !strings.Contains(r.stderr, "warning") {
		t.Fatalf("exit %d stderr %q", r.code, r.stderr)
	}
}

func TestPathEscape(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.txt"), []byte("a.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	const lo = "127.0.0.1 localhost\n::1 localhost\n"
	for _, tmpl := range []string{
		`{{ raw "../x.txt" }}`,
		`{{ raw "` + filepath.Join(outside, "x.txt") + `" }}`,
		`{{ raw "link/x.txt" }}`,
		`{{ entries (domains "link/x.txt") "0.0.0.0" }}`,
	} {
		if err := os.WriteFile(filepath.Join(root, "base.hosts.tmpl"), []byte(lo+tmpl), 0o644); err != nil {
			t.Fatal(err)
		}
		r := run(t, "", "render", "--root", root)
		if r.code != 1 || !strings.Contains(r.stderr, "escapes") {
			t.Errorf("%s: exit %d stderr %q", tmpl, r.code, r.stderr)
		}
	}
}

func TestCustomTemplateName(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "my.tmpl"), []byte("127.0.0.1 localhost\n::1 localhost\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, "", "render", "--root", root, "--template", "my.tmpl")
	if r.code != 0 || r.stdout != "127.0.0.1 localhost\n::1 localhost\n" {
		t.Fatalf("exit %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("good", "127.0.0.1 localhost\n::1 localhost\n10.0.0.1 a.example.org\n")
	bad := write("bad", "127.0.0.1 localhost\n::1 localhost\nnonsense a.example.org\n")
	nolo := write("nolo", "10.0.0.1 a.example.org\n")
	dup := write("dup", "127.0.0.1 localhost\n::1 localhost\n10.0.0.1 a.org\n10.0.0.2 a.org\n")

	if r := run(t, "", "check", good); r.code != 0 || r.stderr != "" {
		t.Errorf("good: exit %d stderr %q", r.code, r.stderr)
	}
	if r := run(t, "", "check", bad); r.code != 1 || !strings.Contains(r.stderr, bad+":3:") {
		t.Errorf("bad: exit %d stderr %q", r.code, r.stderr)
	}
	if r := run(t, "", "check", nolo); r.code != 1 || !strings.Contains(r.stderr, "localhost") {
		t.Errorf("nolo: exit %d stderr %q", r.code, r.stderr)
	}
	if r := run(t, "", "check", dup); r.code != 0 || !strings.Contains(r.stderr, "warning") {
		t.Errorf("dup: exit %d stderr %q", r.code, r.stderr)
	}
	if r := run(t, "", "check", filepath.Join(dir, "missing")); r.code != 1 {
		t.Errorf("missing: exit %d", r.code)
	}
	if r := run(t, "", "check", write("blank", "127.0.0.1 localhost\n::1 localhost\n\n")); r.code != 0 || !strings.Contains(r.stderr, "newline") {
		t.Errorf("blank: exit %d stderr %q", r.code, r.stderr)
	}
}

func TestCheckAcceptsRenderOutput(t *testing.T) {
	dir := filepath.Join(golden, "example")
	r := run(t, "", "check", filepath.Join(dir, "want.hosts"))
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := [][]string{
		nil,
		{"bogus"},
		{"render", "--nope"},
		{"render", "extra"},
		{"check"},
		{"check", "a", "b"},
	}
	for _, args := range tests {
		if r := run(t, "", args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"render", "-h"}} {
		if r := run(t, "", args...); r.code != 0 {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
}

func TestVersion(t *testing.T) {
	r := run(t, "", "version")
	if r.code != 0 || !strings.Contains(r.stdout, "hosts-gen dev") {
		t.Fatalf("exit %d stdout %q", r.code, r.stdout)
	}
}
