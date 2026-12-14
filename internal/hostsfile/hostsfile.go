// Package hostsfile validates and normalizes Linux hosts(5) files.
package hostsfile

import (
	"bytes"
	"fmt"
	"net/netip"
	"strings"
)

const (
	maxLabelLen = 63
	maxNameLen  = 253
)

// ValidHostname reports whether name is a valid RFC 1123 hostname.
// A trailing dot is not accepted.
func ValidHostname(name string) error {
	if name == "" {
		return fmt.Errorf("empty hostname")
	}
	if len(name) > maxNameLen {
		return fmt.Errorf("hostname %q is longer than %d characters", name, maxNameLen)
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			return fmt.Errorf("hostname %q has an empty label", name)
		}
		if len(label) > maxLabelLen {
			return fmt.Errorf("hostname %q has a label longer than %d characters", name, maxLabelLen)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("hostname %q has a label that starts or ends with a hyphen", name)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
			if !ok {
				return fmt.Errorf("hostname %q has invalid character %q", name, c)
			}
		}
	}
	return nil
}

// ParseAddr parses an IP address and rejects IPv6 zones.
func ParseAddr(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("invalid IP address %q", s)
	}
	if a.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("IP address %q must not have a zone", s)
	}
	return a, nil
}

// Entry is one parsed hosts line.
type Entry struct {
	Line  int
	Addr  netip.Addr
	Names []string
}

// StripComment removes a trailing "#" comment from a line.
func StripComment(line string) string {
	if i := strings.IndexByte(line, '#'); i >= 0 {
		return line[:i]
	}
	return line
}

// Result is the outcome of validating a hosts file.
type Result struct {
	Entries  []Entry
	Warnings []string
}

// Validate checks data as a hosts file. Errors have the form "name:line: message".
// Duplicate names in one address family give warnings, not errors.
func Validate(name string, data []byte) (Result, error) {
	var res Result
	for i, raw := range strings.Split(string(data), "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(StripComment(raw))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		addr, err := ParseAddr(fields[0])
		if err != nil {
			return res, fmt.Errorf("%s:%d: %w", name, lineNo, err)
		}
		if len(fields) < 2 {
			return res, fmt.Errorf("%s:%d: line has an address but no hostname", name, lineNo)
		}
		for _, n := range fields[1:] {
			if err := ValidHostname(n); err != nil {
				return res, fmt.Errorf("%s:%d: %w", name, lineNo, err)
			}
		}
		res.Entries = append(res.Entries, Entry{Line: lineNo, Addr: addr, Names: fields[1:]})
	}
	if err := checkLocalhost(name, res.Entries); err != nil {
		return res, err
	}
	res.Warnings = duplicates(name, res.Entries)
	return res, nil
}

func checkLocalhost(name string, entries []Entry) error {
	var v4, v6 bool
	for _, e := range entries {
		if !hasName(e.Names, "localhost") {
			continue
		}
		switch {
		case e.Addr == netip.MustParseAddr("127.0.0.1"):
			v4 = true
		case e.Addr == netip.IPv6Loopback():
			v6 = true
		}
	}
	switch {
	case !v4 && !v6:
		return fmt.Errorf("%s: localhost must map to 127.0.0.1 and ::1", name)
	case !v4:
		return fmt.Errorf("%s: localhost must map to 127.0.0.1", name)
	case !v6:
		return fmt.Errorf("%s: localhost must map to ::1", name)
	}
	return nil
}

func hasName(names []string, want string) bool {
	for _, n := range names {
		if strings.EqualFold(n, want) {
			return true
		}
	}
	return false
}

func duplicates(file string, entries []Entry) []string {
	type key struct {
		name string
		v6   bool
	}
	first := map[key]int{}
	reported := map[key]bool{}
	var warns []string
	for _, e := range entries {
		seen := map[string]bool{}
		for _, n := range e.Names {
			n = strings.ToLower(n)
			if seen[n] {
				continue
			}
			seen[n] = true
			k := key{n, e.Addr.Is6() && !e.Addr.Is4In6()}
			prev, ok := first[k]
			if !ok {
				first[k] = e.Line
				continue
			}
			if reported[k] {
				continue
			}
			reported[k] = true
			fam := "IPv4"
			if k.v6 {
				fam = "IPv6"
			}
			warns = append(warns, fmt.Sprintf("%s:%d: warning: %s name %q is already used on line %d", file, e.Line, fam, n, prev))
		}
	}
	return warns
}

// Normalize makes data end with exactly one newline.
// Trailing blank lines are removed. Empty input stays empty.
func Normalize(data []byte) []byte {
	data = bytes.TrimRight(data, " \t\r\n")
	if len(data) == 0 {
		return data
	}
	return append(data, '\n')
}
