package domains

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    []string
		wantErr string
	}{
		{"plain", "a.com\nb.com\n", []string{"a.com", "b.com"}, ""},
		{"comments", "# full\na.com # trailing\n\n   \nb.com\n", []string{"a.com", "b.com"}, ""},
		{"case and dot", "A.COM.\n", []string{"a.com"}, ""},
		{"hosts format", "0.0.0.0 a.com b.com\n:: c.com\n", []string{"a.com", "b.com", "c.com"}, ""},
		{"crlf", "a.com\r\nb.com\r\n", []string{"a.com", "b.com"}, ""},
		{"no final newline", "a.com", []string{"a.com"}, ""},
		{"empty", "", nil, ""},
		{"invalid", "a.com\n\nbad_name.com\n", nil, "list.txt:3: "},
		{"two names no ip", "a.com b.com\n", nil, "list.txt:1: expected one domain"},
		{"ip only", "0.0.0.0\n", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse("list.txt", strings.NewReader(tc.in))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseLongLine(t *testing.T) {
	_, err := Parse("x", strings.NewReader(strings.Repeat("a", 5*1024*1024)))
	if err == nil {
		t.Fatal("expected error for oversized line")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "b.com\na.com\n")
	write("b.txt", "a.com\nc.com\n")
	write("bad.txt", "bad_.com\n")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	got, err := Load(root, "a.txt", "b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.com", "b.com", "c.com"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, tc := range []struct {
		name  string
		paths []string
	}{
		{"none", nil},
		{"missing", []string{"nope.txt"}},
		{"escape", []string{"../a.txt"}},
		{"absolute", []string{filepath.Join(dir, "a.txt")}},
		{"invalid content", []string{"bad.txt"}},
	} {
		if _, err := Load(root, tc.paths...); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestLoadSymlinkEscape(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.txt"), []byte("a.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("symlinks not supported")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if _, err := Load(root, "link/x.txt"); err == nil {
		t.Fatal("expected symlink escape error")
	}
}

func TestWithWWW(t *testing.T) {
	tests := []struct{ in, want []string }{
		{[]string{"b.com", "a.com"}, []string{"a.com", "b.com", "www.a.com", "www.b.com"}},
		{[]string{"www.a.com"}, []string{"www.a.com"}},
		{[]string{"a.com", "www.a.com"}, []string{"a.com", "www.a.com"}},
		{nil, []string{}},
	}
	for _, tc := range tests {
		got := WithWWW(tc.in)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("WithWWW(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestEntries(t *testing.T) {
	tests := []struct {
		name    string
		list    []string
		addrs   []string
		want    string
		wantErr bool
	}{
		{"two addrs", []string{"b.com", "a.com"}, []string{"0.0.0.0", "::"}, "0.0.0.0 a.com\n:: a.com\n0.0.0.0 b.com\n:: b.com", false},
		{"order kept", []string{"a.com"}, []string{"::", "0.0.0.0"}, ":: a.com\n0.0.0.0 a.com", false},
		{"dedup", []string{"a.com", "a.com"}, []string{"0.0.0.0"}, "0.0.0.0 a.com", false},
		{"empty list", nil, []string{"0.0.0.0"}, "", false},
		{"no addr", []string{"a.com"}, nil, "", true},
		{"bad addr", []string{"a.com"}, []string{"nope"}, "", true},
		{"zone", []string{"a.com"}, []string{"fe80::1%eth0"}, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Entries(tc.list, tc.addrs...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
