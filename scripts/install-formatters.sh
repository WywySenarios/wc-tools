#!/bin/sh
set -eu

DEST="${1:?usage: install-formatters.sh <dest>}"
case "$DEST" in
/*) ;;
*) DEST="$(pwd)/$DEST" ;;
esac

fmt="$DEST/formatters"
bin="$fmt/bin"
roots="$fmt/roots"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT INT TERM

fail() {
	echo "install-formatters.sh: $*" >&2
	exit 1
}

# The build stage has no curl by default.
apk add --no-cache curl

mkdir -p "$bin" "$roots"

fetch() {
	url="$1"
	sha="$2"
	out="$3"
	curl -fsSL -o "$out" "$url"
	printf '%s  %s\n' "$sha" "$out" | sha256sum -c -
}

extract_tarball() {
	archive="$1"
	dir="$2"
	mkdir -p "$dir"
	tar -xzf "$archive" -C "$dir" --strip-components=1
}

# gofmt ships with the build stage's Go toolchain.
goroot="$(go env GOROOT)"
[ -x "$goroot/bin/gofmt" ] || fail "gofmt not found under $goroot"
cp "$goroot/bin/gofmt" "$bin/gofmt"
chmod +x "$bin/gofmt"

# shfmt
fetch \
	"https://github.com/mvdan/sh/releases/download/v3.8.0/shfmt_v3.8.0_linux_amd64" \
	"27b3c6f9d9592fc5b4856c341d1ff2c88856709b9e76469313642a1d7b558fe0" \
	"$bin/shfmt"
chmod +x "$bin/shfmt"

# ruff
ruff_archive="$workdir/ruff.tar.gz"
fetch \
	"https://github.com/astral-sh/ruff/releases/download/0.15.21/ruff-x86_64-unknown-linux-musl.tar.gz" \
	"7e157ff9a2e13676118c587e6db0ec02d040e415b21014346d230e64789c0e78" \
	"$ruff_archive"
ruff_dir="$workdir/ruff"
extract_tarball "$ruff_archive" "$ruff_dir"
install -m 0755 "$ruff_dir/ruff" "$bin/ruff"

# prettier
prettier_archive="$workdir/prettier.tgz"
fetch \
	"https://registry.npmjs.org/prettier/-/prettier-3.9.10.tgz" \
	"9dc72045591793dff972432fb78722f7ab91aaa90a7fa8c1261ede55969246b7" \
	"$prettier_archive"
prettier_dir="$roots/node/usr/lib/node_modules/prettier"
extract_tarball "$prettier_archive" "$prettier_dir"

# Alpine roots for node, rustfmt, and clang-format.
alpine_321="https://dl-cdn.alpinelinux.org/alpine/v3.21"
install_root() {
	name="$1"
	pkg="$2"
	apk add \
		--root "$roots/$name" \
		--initdb \
		--no-scripts \
		--no-cache \
		--keys-dir /etc/apk/keys \
		--repository "$alpine_321/main" \
		--repository "$alpine_321/community" \
		"$pkg"
}
install_root node nodejs=22.23.5-r0
install_root rustfmt rustfmt=1.83.0-r1
install_root clang19-extra-tools clang19-extra-tools=19.1.4-r0

# Build air with the pinned Rust toolchain (air requires Rust >= 1.94).
apk add \
	--no-cache \
	--repository https://dl-cdn.alpinelinux.org/alpine/v3.25/main \
	rust=1.100.1-r0 \
	cargo=1.100.1-r0

air_archive="$workdir/air-source.tar.gz"
fetch \
	"https://github.com/posit-dev/air/releases/download/0.13.0/source.tar.gz" \
	"009dc2e77497cf6d99f28e970138192186a56b8d0318d37379ff49035edf69c3" \
	"$air_archive"
air_src="$workdir/air"
extract_tarball "$air_archive" "$air_src"
(
	cd "$air_src"
	cargo build --release --locked -p air
)
[ -x "$air_src/target/release/air" ] || fail "air build did not produce target/release/air"
install -m 0755 "$air_src/target/release/air" "$bin/air"

# Relocatable wrappers resolve their root relative to their own location.
write_wrapper() {
	name="$1"
	root_name="$2"
	shift 2
	{
		printf '%s\n' '#!/bin/sh' 'set -eu'
		printf '%s\n' 'bin_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"'
		printf 'root="$(dirname -- "$bin_dir")/roots/%s"\n' "$root_name"
		printf '%s\n' 'LD_LIBRARY_PATH="$root/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"'
		printf '%s\n' 'export LD_LIBRARY_PATH'
		printf 'exec'
		for rel in "$@"; do
			printf ' "$root/%s"' "$rel"
		done
		printf ' "$@"\n'
	} >"$bin/$name"
	chmod +x "$bin/$name"
}

write_wrapper prettier node \
	usr/bin/node usr/lib/node_modules/prettier/bin/prettier.cjs
write_wrapper rustfmt rustfmt usr/bin/rustfmt
write_wrapper clang-format clang19-extra-tools usr/bin/clang-format
