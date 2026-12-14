// Package domains reads domain list files.
package domains

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/rc3dmi/hosts-gen/internal/hostsfile"
)

// Parse reads one list. Each line is a domain, or a hosts-format line
// ("0.0.0.0 a.com b.com"). "#" starts a comment. The result is not sorted.
func Parse(name string, r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		fields := strings.Fields(hostsfile.StripComment(sc.Text()))
		if len(fields) == 0 {
			continue
		}
		if _, err := hostsfile.ParseAddr(fields[0]); err == nil {
			fields = fields[1:]
		} else if len(fields) > 1 {
			return nil, fmt.Errorf("%s:%d: expected one domain or a hosts-format line, got %q", name, lineNo, strings.Join(fields, " "))
		}
		for _, f := range fields {
			d := strings.TrimSuffix(strings.ToLower(f), ".")
			if err := hostsfile.ValidHostname(d); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", name, lineNo, err)
			}
			out = append(out, d)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// Load reads the files under root and returns a sorted, deduplicated list.
func Load(root *os.Root, paths ...string) ([]string, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("domains: at least one file is required")
	}
	var all []string
	for _, p := range paths {
		f, err := root.Open(p)
		if err != nil {
			return nil, err
		}
		list, err := Parse(p, f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		all = append(all, list...)
	}
	return SortUnique(all), nil
}

// SortUnique returns a sorted copy of list without duplicates.
func SortUnique(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

// WithWWW adds "www." + name for each name that does not start with "www.".
func WithWWW(list []string) []string {
	out := make([]string, 0, len(list)*2)
	for _, n := range list {
		out = append(out, n)
		if !strings.HasPrefix(n, "www.") {
			out = append(out, "www."+n)
		}
	}
	return SortUnique(out)
}

// Entries returns one "addr name" line per name and address, joined by "\n".
// Lines are ordered by name, then by the given address order.
func Entries(list []string, addrs ...string) (string, error) {
	if len(addrs) == 0 {
		return "", fmt.Errorf("entries: at least one address is required")
	}
	parsed := make([]string, len(addrs))
	for i, a := range addrs {
		ip, err := hostsfile.ParseAddr(a)
		if err != nil {
			return "", fmt.Errorf("entries: %w", err)
		}
		parsed[i] = ip.String()
	}
	var b strings.Builder
	for _, n := range SortUnique(list) {
		for _, a := range parsed {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(a)
			b.WriteByte(' ')
			b.WriteString(n)
		}
	}
	return b.String(), nil
}
