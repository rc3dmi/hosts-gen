// Package render renders hosts file templates.
package render

import (
	"bytes"
	"fmt"
	"os"
	pathpkg "path"
	"slices"
	"text/template"

	"github.com/rc3dmi/hosts-gen/internal/domains"
	"github.com/rc3dmi/hosts-gen/internal/hostsfile"
)

// MaxDepth is the maximum include nesting depth.
const MaxDepth = 16

// Result is the rendered and validated hosts file.
type Result struct {
	Output   []byte
	Warnings []string
}

// Render renders the template tmpl (relative to rootDir) with data.
// The output is validated and normalized.
func Render(rootDir, tmpl string, data map[string]any) (Result, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = root.Close() }()
	if data == nil {
		data = map[string]any{}
	}
	r := &renderer{root: root, data: data}
	raw, err := r.execute(tmpl)
	if err != nil {
		return Result{}, err
	}
	out := hostsfile.Normalize(raw)
	res, err := hostsfile.Validate("output", out)
	if err != nil {
		return Result{}, err
	}
	return Result{Output: out, Warnings: res.Warnings}, nil
}

type renderer struct {
	root  *os.Root
	data  map[string]any
	stack []string
}

func (r *renderer) funcs() template.FuncMap {
	return template.FuncMap{
		"include": r.include,
		"raw":     r.raw,
		"domains": func(paths ...string) ([]string, error) { return domains.Load(r.root, paths...) },
		"withWWW": domains.WithWWW,
		"entries": domains.Entries,
	}
}

func (r *renderer) execute(name string) ([]byte, error) {
	path := pathpkg.Clean(name)
	if slices.Contains(r.stack, path) {
		return nil, fmt.Errorf("include cycle: %s -> %s", joinStack(r.stack), path)
	}
	if len(r.stack) > MaxDepth {
		return nil, fmt.Errorf("include depth exceeds %d: %s -> %s", MaxDepth, joinStack(r.stack), path)
	}
	src, err := r.root.ReadFile(path)
	if err != nil {
		return nil, err
	}
	t, err := template.New(path).Option("missingkey=error").Funcs(r.funcs()).Parse(string(src))
	if err != nil {
		return nil, err
	}
	r.stack = append(r.stack, path)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	var buf bytes.Buffer
	if err := t.Execute(&buf, r.data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (r *renderer) include(path string) (string, error) {
	out, err := r.execute(path)
	return string(out), err
}

func (r *renderer) raw(path string) (string, error) {
	b, err := r.root.ReadFile(path)
	return string(b), err
}

func joinStack(s []string) string {
	var b bytes.Buffer
	for i, p := range s {
		if i > 0 {
			b.WriteString(" -> ")
		}
		b.WriteString(p)
	}
	return b.String()
}
