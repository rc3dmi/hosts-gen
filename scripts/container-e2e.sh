#!/usr/bin/env bash
# Render the example and use the result as /etc/hosts in a fedora container.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

bin="${HOSTS_GEN_BIN:-bin/hosts-gen}"
image="${E2E_IMAGE:-docker.io/library/fedora:42}"
example="testdata/golden/example"

if [[ -n "${CONTAINER_ENGINE:-}" ]]; then
	engine="$CONTAINER_ENGINE"
elif command -v podman >/dev/null 2>&1; then
	engine=podman
elif command -v docker >/dev/null 2>&1; then
	engine=docker
else
	echo "error: neither podman nor docker found" >&2
	exit 1
fi

if [[ ! -x "$bin" ]]; then
	echo "error: $bin not found; run 'mise run build' first" >&2
	exit 1
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
hosts="$work/hosts"

"$bin" render --root "$example/root" --data - -o "$hosts" <"$example/data.json"
chmod 0644 "$hosts"

# The container script runs inside the container.
# shellcheck disable=SC2016
inner='
set -u
fail=0
expect() {
	local desc=$1 pattern=$2 out
	shift 2
	out=$("$@" 2>&1) || true
	if grep -Eq "$pattern" <<<"$out"; then
		echo "ok:   $desc"
	else
		echo "FAIL: $desc (got: ${out:-<nothing>})"
		fail=1
	fi
}
expect "chatgpt.com is blocked" "^(0\.0\.0\.0|::) +chatgpt\.com" getent hosts chatgpt.com
expect "chatgpt.com blocked on IPv4" "^0\.0\.0\.0 " getent ahosts chatgpt.com
expect "chatgpt.com blocked on IPv6" "^:: " getent ahosts chatgpt.com
expect "www.chatgpt.com is blocked" "^(0\.0\.0\.0|::) +www\.chatgpt\.com" getent hosts www.chatgpt.com
expect "localhost is loopback" "^(127\.0\.0\.1|::1) +localhost" getent hosts localhost
expect "localhost IPv4" "^127\.0\.0\.1 " getent ahosts localhost
expect "localhost IPv6" "^::1 " getent ahosts localhost
expect "kubernetes.docker.internal is 127.0.0.1" "^127\.0\.0\.1 " getent ahosts kubernetes.docker.internal
exit "$fail"
'

# --network none: names must resolve from /etc/hosts only.
"$engine" run --rm --network none \
	-v "$hosts:/etc/hosts:ro,Z" \
	"$image" bash -c "$inner"
