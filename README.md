# hosts-gen

Render a Linux `/etc/hosts` file from a Go `text/template`, with includes and domain block lists.

- No network access at runtime. Output is byte-identical across runs.
- Only the Go standard library is used.
- All file access stays inside the template root (`../x`, absolute paths and symlinks out of the root are refused).
- Output is validated after every render.

Typical use is on an Ansible controller. Render the file, then copy it to the machines:

```sh
echo '{"docker_desktop": true, "blocklists": ["ai"]}' \
  | hosts-gen render --root roles/hosts_file/files --data - -o /tmp/hosts
```

## Install

With [mise](https://mise.jdx.dev):

```sh
mise use -g github:rc3dmi/hosts-gen
```

Or download a `hosts-gen_<version>_linux_<arch>.tar.gz` archive from the GitHub releases page (`checksums.txt` is included).

## CLI

```
hosts-gen render [--root DIR] [--template FILE] [--data FILE|-] [-o FILE]
hosts-gen check FILE
hosts-gen version
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `--root` | `.` | Template root. All paths in templates are relative to it. |
| `--template` | `base.hosts.tmpl` | Main template, relative to the root. |
| `--data` | `{}` | JSON object with template data. `-` reads stdin. |
| `-o` | stdout | Output file. The write is atomic (temp file in the same directory, then rename). Mode is 0644. |

`check FILE` validates an existing hosts file with the same rules as `render`.

Exit codes: `0` success, `1` render or validation error, `2` bad usage.
Errors go to stderr with file and line where possible. Warnings go to stderr too and do not change the exit code.

## Template functions

Data is available as `.`. Templates use `missingkey=error`: a missing key is an error. To read an optional key, use `index . "key"`.

| Function | Meaning |
| --- | --- |
| `include "path"` | Render another template under the root with the same data. Maximum depth is 16. A cycle is an error. |
| `raw "path"` | File content as is (TABs are kept). |
| `domains "path" ...` | Read one or more list files. Result is a sorted, deduplicated list. |
| `withWWW LIST` | Add `www.` + name for each name that does not start with `www.`. |
| `entries LIST "addr" ...` | One line per name and address (`0.0.0.0 chatgpt.com`). Order is by name, then by given address order. No trailing newline. |

List files: one domain per line. `#` starts a comment (full line or trailing). Blank lines are skipped. Hosts-format lines (`0.0.0.0 a.com b.com`) are accepted, and only the names are used. Names are lowercased and a trailing dot is removed. An invalid hostname is an error with `file:line`.

## Output validation

- Each line is blank, a comment, or `IP name [name...] [# comment]`.
- IP addresses must be valid (no IPv6 zone). Names must be valid RFC 1123 hostnames (label up to 63, total up to 253, no underscores).
- `localhost` must map to `127.0.0.1` and `::1`.
- The same name on more than one line in the same address family gives a warning.
- Output ends with exactly one newline.

## Full example

Layout:

```
root/
  base.hosts.tmpl
  fragments/docker-desktop.hosts
  blocklists/ai.txt
```

`base.hosts.tmpl`:

```gotemplate
# Managed by Ansible (hosts_file role, hosts-gen). Local changes are overwritten.
# Loopback entries; do not change.
# For historical reasons, localhost precedes localhost.localdomain:
127.0.0.1   localhost localhost.localdomain localhost4 localhost4.localdomain4
::1         localhost localhost.localdomain localhost6 localhost6.localdomain6
# See hosts(5) for proper format and other examples:
# 192.168.1.10 foo.example.org foo
# 192.168.1.13 bar.example.org bar
{{ if .docker_desktop -}}
{{ raw "fragments/docker-desktop.hosts" }}
{{- end }}
{{- range .blocklists }}
# BEGIN blocklist {{ . }}
{{ entries (domains (printf "blocklists/%s.txt" .) | withWWW) "0.0.0.0" "::" }}
# END blocklist {{ . }}
{{ end -}}
```

`fragments/docker-desktop.hosts` (line 3 has a TAB):

```
# Added by Docker Desktop
# To allow the same kube context to work on the host and the container:
127.0.0.1	kubernetes.docker.internal
# End of section
```

`blocklists/ai.txt`:

```
# AI sites
chatgpt.com
claude.ai  # trailing

OpenAI.com.
0.0.0.0 gemini.google.com www.perplexity.ai
chatgpt.com
```

Run:

```sh
echo '{"docker_desktop": true, "blocklists": ["ai"]}' | hosts-gen render --root root --data -
```

Output:

```
# Managed by Ansible (hosts_file role, hosts-gen). Local changes are overwritten.
# Loopback entries; do not change.
# For historical reasons, localhost precedes localhost.localdomain:
127.0.0.1   localhost localhost.localdomain localhost4 localhost4.localdomain4
::1         localhost localhost.localdomain localhost6 localhost6.localdomain6
# See hosts(5) for proper format and other examples:
# 192.168.1.10 foo.example.org foo
# 192.168.1.13 bar.example.org bar
# Added by Docker Desktop
# To allow the same kube context to work on the host and the container:
127.0.0.1	kubernetes.docker.internal
# End of section

# BEGIN blocklist ai
0.0.0.0 chatgpt.com
:: chatgpt.com
0.0.0.0 claude.ai
:: claude.ai
0.0.0.0 gemini.google.com
:: gemini.google.com
0.0.0.0 openai.com
:: openai.com
0.0.0.0 www.chatgpt.com
:: www.chatgpt.com
0.0.0.0 www.claude.ai
:: www.claude.ai
0.0.0.0 www.gemini.google.com
:: www.gemini.google.com
0.0.0.0 www.openai.com
:: www.openai.com
0.0.0.0 www.perplexity.ai
:: www.perplexity.ai
# END blocklist ai
```

The whitespace trim markers (`-`) in the template keep the output free of stray blank lines.
Each block list section ends with a newline and starts with a blank line.

## Development

All tools are managed by mise.

```sh
mise install
mise run build              # bin/hosts-gen
mise run test               # all tests, race detector
mise run test:unit          # unit tests with coverage
mise run test:e2e           # builds the binary and runs it as a subprocess
mise run test:e2e:container # fedora container check with podman or docker
mise run lint
mise run golden:update      # regenerate testdata/golden/*/want.hosts
mise run release:snapshot
```

## License

See [LICENSE](LICENSE).
