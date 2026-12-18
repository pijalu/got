#!/usr/bin/env bash
# Copyright (C) 2026 Pierre Poissinger
# SPDX-License-Identifier: GPL-3.0-or-later

set -euo pipefail

fail() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

command -v curl >/dev/null 2>&1 || fail 'curl is required'
command -v tar >/dev/null 2>&1 || fail 'tar is required'
command -v install >/dev/null 2>&1 || fail 'install is required'

case "$(uname -s)" in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "unsupported operating system: $(uname -s)" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "unsupported CPU architecture: $(uname -m)" ;;
esac

release_base=${GOT_RELEASE_BASE_URL:-https://github.com/pijalu/got/releases}
release_base=${release_base%/}
version=${GOT_VERSION:-}
install_dir=${GOT_INSTALL_DIR:-"${HOME}/.local/bin"}
data_dir=${GOT_DATA_DIR:-"${HOME}/.local/share/got"}

if [[ -z "$version" ]]; then
	case "$release_base/latest" in
	https://*)
		latest=$(curl -fsSL --proto '=https' --tlsv1.2 -o /dev/null -w '%{url_effective}' "$release_base/latest")
		;;
	*)
		latest=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$release_base/latest")
		;;
	esac
	latest=${latest%/}
	version=${latest##*/}
fi
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]] ||
	fail "invalid release version: $version"

bundle="got-${version}-${os}-${arch}"
archive_name="${bundle}.tar.gz"
download_dir=$(mktemp -d "${TMPDIR:-/tmp}/got-install.XXXXXXXX")
trap 'rm -rf "$download_dir"' EXIT INT TERM

download() {
	case "$1" in
	https://*)
		curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
		;;
	*)
		curl -fsSL -o "$2" "$1"
		;;
	esac
}

archive_path="$download_dir/$archive_name"
checksums_path="$download_dir/SHA256SUMS"
download "$release_base/download/$version/$archive_name" "$archive_path"
download "$release_base/download/$version/SHA256SUMS" "$checksums_path"

expected=$(awk -v name="$archive_name" '$2 == name || $2 == ("*" name) {print $1}' "$checksums_path")
[[ "$expected" =~ ^[[:xdigit:]]{64}$ ]] ||
	fail "SHA256SUMS has no single valid entry for $archive_name"
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$archive_path")
else
	command -v shasum >/dev/null 2>&1 || fail 'sha256sum or shasum is required'
	actual=$(shasum -a 256 "$archive_path")
fi
actual=${actual%% *}
expected=$(printf '%s' "$expected" | tr 'A-F' 'a-f')
actual=$(printf '%s' "$actual" | tr 'A-F' 'a-f')
[[ "$actual" == "$expected" ]] || fail "checksum mismatch for $archive_name"

mkdir "$download_dir/extract"
tar -xzf "$archive_path" -C "$download_dir/extract"
bundle_dir="$download_dir/extract/$bundle"
for program in got git-remote-got got-relay; do
	[[ -f "$bundle_dir/$program" && ! -L "$bundle_dir/$program" ]] ||
		fail "release archive is missing $program"
done
for path in LICENSE README.md third_party; do
	[[ -e "$bundle_dir/$path" ]] || fail "release archive is missing $path"
done

mkdir -p "$install_dir" "$data_dir"
install_dir=$(cd "$install_dir" && pwd)
data_dir=$(cd "$data_dir" && pwd)
for program in got git-remote-got got-relay; do
	install -m 0755 "$bundle_dir/$program" "$install_dir/$program"
done
cp "$bundle_dir/LICENSE" "$bundle_dir/README.md" "$data_dir/"
cp -R "$bundle_dir/third_party" "$data_dir/"

reported=$("$install_dir/got" version)
[[ "$reported" == "got $version" ]] ||
	fail "installed got reports '$reported', expected 'got $version'"
printf 'got %s installed in %s\n' "$version" "$install_dir"
printf 'license and third-party notices: %s\n' "$data_dir"
case ":$PATH:" in
*":$install_dir:"*) ;;
*)
	# shellcheck disable=SC2016
	printf 'Add got to PATH for future shells:\nexport PATH="%s:$PATH"\n' "$install_dir"
	;;
esac
