package hostsfile

import (
	"strings"
	"testing"
)

func TestValidHostname(t *testing.T) {
	long63 := strings.Repeat("a", 63)
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"simple", "example.com", false},
		{"single label", "localhost", false},
		{"digits", "1.2.example.com", false},
		{"hyphen inside", "a-b.example.com", false},
		{"upper", "EXAMPLE.com", false},
		{"max label", long63 + ".com", false},
		{"empty", "", true},
		{"underscore", "a_b.com", true},
		{"leading hyphen", "-a.com", true},
		{"trailing hyphen", "a-.com", true},
		{"empty label", "a..com", true},
		{"trailing dot", "a.com.", true},
		{"label too long", long63 + "a.com", true},
		{"name too long", strings.Repeat(long63[:50]+".", 6), true},
		{"space", "a b", true},
		{"unicode", "bücher.de", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidHostname(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidHostname(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
		})
	}
}

func TestParseAddr(t *testing.T) {
	for _, in := range []string{"127.0.0.1", "::1", "::", "0.0.0.0", "2001:db8::1"} {
		if _, err := ParseAddr(in); err != nil {
			t.Errorf("ParseAddr(%q) = %v", in, err)
		}
	}
	for _, in := range []string{"", "nope", "1.2.3", "fe80::1%eth0", "1.2.3.4.5"} {
		if _, err := ParseAddr(in); err == nil {
			t.Errorf("ParseAddr(%q) succeeded, want error", in)
		}
	}
}

const loopback = "127.0.0.1 localhost\n::1 localhost\n"

func TestValidate(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantErr  string
		wantWarn int
	}{
		{"minimal", loopback, "", 0},
		{"comments and blanks", "# c\n\n" + loopback + "10.0.0.1 a.example.org b # tail\n", "", 0},
		{"tabs", "127.0.0.1\tlocalhost\n::1\tlocalhost\n", "", 0},
		{"no trailing newline", "127.0.0.1 localhost\n::1 localhost", "", 0},
		{"bad ip", loopback + "999.1.1.1 a.com\n", ":3: invalid IP", 0},
		{"zone", loopback + "fe80::1%eth0 a.com\n", ":3: IP address", 0},
		{"no name", loopback + "10.0.0.1\n", ":3: line has an address", 0},
		{"bad name", loopback + "10.0.0.1 a_b.com\n", ":3: hostname", 0},
		{"missing localhost", "10.0.0.1 a.com\n", "localhost must map to 127.0.0.1 and ::1", 0},
		{"missing v4", "::1 localhost\n", "localhost must map to 127.0.0.1", 0},
		{"missing v6", "127.0.0.1 localhost\n", "localhost must map to ::1", 0},
		{"dup same family", loopback + "10.0.0.1 a.com\n10.0.0.2 A.com\n", "", 1},
		{"dup different family", loopback + "0.0.0.0 a.com\n:: a.com\n", "", 0},
		{"dup within line", loopback + "10.0.0.1 a.com a.com\n", "", 0},
		{"dup reported once", loopback + "10.0.0.1 a.com\n10.0.0.2 a.com\n10.0.0.3 a.com\n", "", 1},
		{"dup v6", loopback + "fd00::1 a.com\nfd00::2 a.com\n", "", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Validate("f", []byte(tc.in))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
			if err == nil && len(res.Warnings) != tc.wantWarn {
				t.Fatalf("warnings = %v, want %d", res.Warnings, tc.wantWarn)
			}
		})
	}
}

func TestValidateErrorHasFileAndLine(t *testing.T) {
	_, err := Validate("hosts.txt", []byte(loopback+"bad\n"))
	if err == nil || !strings.HasPrefix(err.Error(), "hosts.txt:3:") {
		t.Fatalf("error = %v", err)
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct{ in, want string }{
		{"a\n", "a\n"},
		{"a", "a\n"},
		{"a\n\n\n", "a\n"},
		{"a\n \t\n\n", "a\n"},
		{"", ""},
		{"\n\n", ""},
		{"a\n\nb\n", "a\n\nb\n"},
	}
	for _, tc := range tests {
		if got := string(Normalize([]byte(tc.in))); got != tc.want {
			t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
