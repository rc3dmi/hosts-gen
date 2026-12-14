package render

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update golden files")

const goldenDir = "../../testdata/golden"

func loadData(t *testing.T, dir string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGolden(t *testing.T) {
	cases, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if !c.IsDir() {
			continue
		}
		dir := filepath.Join(goldenDir, c.Name())
		t.Run(c.Name(), func(t *testing.T) {
			res, err := Render(filepath.Join(dir, "root"), "base.hosts.tmpl", loadData(t, dir))
			if wantErr, rerr := os.ReadFile(filepath.Join(dir, "want.err")); rerr == nil {
				if err == nil {
					t.Fatal("expected error")
				}
				if want := strings.TrimSpace(string(wantErr)); !strings.Contains(err.Error(), want) {
					t.Fatalf("error = %v, want containing %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantFile := filepath.Join(dir, "want.hosts")
			if *update {
				if err := os.WriteFile(wantFile, res.Output, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(wantFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Output) != string(want) {
				t.Fatalf("output differs from %s\n--- got ---\n%s\n--- want ---\n%s", wantFile, res.Output, want)
			}
		})
	}
}

func TestDeterministic(t *testing.T) {
	dir := filepath.Join(goldenDir, "example")
	data := loadData(t, dir)
	first, err := Render(filepath.Join(dir, "root"), "base.hosts.tmpl", data)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		again, err := Render(filepath.Join(dir, "root"), "base.hosts.tmpl", data)
		if err != nil {
			t.Fatal(err)
		}
		if string(again.Output) != string(first.Output) {
			t.Fatal("output differs between runs")
		}
	}
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const lo = "127.0.0.1 localhost\n::1 localhost\n"

func TestRender(t *testing.T) {
	deep := map[string]string{"base.tmpl": lo + `{{ include "d1.tmpl" }}`}
	for i := 1; i <= 20; i++ {
		deep["d"+itoa(i)+".tmpl"] = `{{ include "d` + itoa(i+1) + `.tmpl" }}`
	}
	deep["d21.tmpl"] = "10.0.0.1 deep.example.org\n"

	tests := []struct {
		name    string
		files   map[string]string
		data    map[string]any
		want    string
		wantErr string
	}{
		{
			name:  "plain with trailing blanks",
			files: map[string]string{"base.tmpl": lo + "\n\n\n"},
			want:  lo,
		},
		{
			name:  "data and raw keep tabs",
			files: map[string]string{"base.tmpl": lo + `{{ .ip }}{{ raw "f.txt" }}`, "f.txt": "\thost.example.org\n"},
			data:  map[string]any{"ip": "10.0.0.1"},
			want:  lo + "10.0.0.1\thost.example.org\n",
		},
		{
			name:    "include depth",
			files:   deep,
			wantErr: "include depth exceeds 16",
		},
		{
			name:    "self include",
			files:   map[string]string{"base.tmpl": `{{ include "./base.tmpl" }}`},
			wantErr: "include cycle",
		},
		{
			name:    "absolute path",
			files:   map[string]string{"base.tmpl": `{{ raw "/etc/passwd" }}`},
			wantErr: "escapes",
		},
		{
			name:    "parent path",
			files:   map[string]string{"base.tmpl": `{{ include "../x" }}`},
			wantErr: "escapes",
		},
		{
			name:    "syntax error has line",
			files:   map[string]string{"base.tmpl": "a\nb\n{{ if }}\n"},
			wantErr: "base.tmpl:3",
		},
		{
			name:    "missing file",
			files:   map[string]string{"base.tmpl": `{{ raw "nope" }}`},
			wantErr: "nope",
		},
		{
			name:    "missing key",
			files:   map[string]string{"base.tmpl": lo + "{{ .x }}"},
			wantErr: `no entry for key "x"`,
		},
		{
			name:    "invalid output",
			files:   map[string]string{"base.tmpl": lo + "bad line\n"},
			wantErr: "output:3:",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTree(t, tc.files)
			res, err := Render(dir, "base.tmpl", tc.data)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Output) != tc.want {
				t.Fatalf("got %q, want %q", res.Output, tc.want)
			}
		})
	}
}

func TestRenderWarnings(t *testing.T) {
	dir := writeTree(t, map[string]string{"base.tmpl": lo + "10.0.0.1 a.com\n10.0.0.2 a.com\n"})
	res, err := Render(dir, "base.tmpl", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestRenderBadRoot(t *testing.T) {
	if _, err := Render(filepath.Join(t.TempDir(), "missing"), "base.tmpl", nil); err == nil {
		t.Fatal("expected error")
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}
