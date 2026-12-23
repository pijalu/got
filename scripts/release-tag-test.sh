#!/bin/sh
set -eu

root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
workflow="$root/.github/workflows/release.yml"
helper="$root/scripts/next-release-tag.sh"

# Keep the workflow wiring under test as well as the version calculation: a
# correct helper that no release job calls would not close the original gap.
if ! grep -Eq '^[[:space:]]+branches: \[main\][[:space:]]*$' "$workflow"; then
	echo 'FAIL: release workflow does not trigger on main' >&2
	exit 1
fi
if ! grep -Fq "scripts/next-release-tag.sh \"\$GITHUB_SHA\"" "$workflow"; then
	echo 'FAIL: release workflow does not call the automatic tag allocator' >&2
	exit 1
fi

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

# Extract a YAML block starting at exact header line $1 whose key sits at column
# indent $2, reading stdin. Stops at the next non-comment line of indent <= $2.
section_lines() {
	awk -v header="$1" -v indent="$2" '
		$0 == header { inside = 1; next }
		inside {
			line = $0
			if (line ~ /^[[:space:]]*$/ || line ~ /^[[:space:]]*#/) { next }
			n = match(line, /[^ ]/) - 1
			if (n <= indent) { exit }
			print
		}
	'
}

assert_provenance_permissions() {
	if ! printf '%s\n' "$1" | grep -Eq '^[[:space:]]+contents: write[[:space:]]*$'; then
		fail 'publish job must keep contents: write to upload the release assets'
	fi
	if ! printf '%s\n' "$1" | grep -Eq '^[[:space:]]+id-token: write[[:space:]]*$'; then
		fail 'publish job permissions missing id-token: write for keyless Sigstore OIDC'
	fi
	if ! printf '%s\n' "$1" | grep -Eq '^[[:space:]]+attestations: write[[:space:]]*$'; then
		fail 'publish job permissions missing attestations: write'
	fi
}

assert_provenance_workflow() {
	# Top-level permissions stay read-only: OIDC/attestation grants belong only to publish.
	top_perms=$(section_lines 'permissions:' 0 < "$workflow")
	printf '%s\n' "$top_perms" | grep -Eq '^[[:space:]]+contents: read[[:space:]]*$' ||
		fail 'top-level permissions must remain contents: read'
	if printf '%s\n' "$top_perms" | grep -Eq '^[[:space:]]+(id-token|attestations):'; then
		fail 'id-token or attestations permission granted workflow-wide'
	fi
	[ "$(grep -Ec '^[[:space:]]+id-token: write[[:space:]]*$' "$workflow")" -eq 1 ] ||
		fail 'id-token: write must be granted exactly once (publish job only)'
	[ "$(grep -Ec '^[[:space:]]+attestations: write[[:space:]]*$' "$workflow")" -eq 1 ] ||
		fail 'attestations: write must be granted exactly once (publish job only)'

	publish_block=$(section_lines '  publish:' 2 < "$workflow")
	assert_provenance_permissions "$(printf '%s\n' "$publish_block" | section_lines '    permissions:' 4)"

	attest_uses=$(printf '%s\n' "$publish_block" | grep -E 'uses:[[:space:]]*actions/attest-build-provenance@' || true)
	[ -n "$attest_uses" ] || fail 'publish job does not use actions/attest-build-provenance'
	[ "$(printf '%s\n' "$attest_uses" | wc -l | tr -d ' ')" -eq 1 ] ||
		fail 'expected exactly one actions/attest-build-provenance step'
	printf '%s\n' "$attest_uses" | grep -Eq 'uses:[[:space:]]*actions/attest-build-provenance@[0-9a-f]{40}([[:space:]]+#.*)?[[:space:]]*$' ||
		fail 'actions/attest-build-provenance is not pinned to a full 40-char commit SHA'

	printf '%s\n' "$publish_block" | awk '
		function die(msg) { print "FAIL: " msg > "/dev/stderr"; exit 1 }
		/^[[:space:]]*- name: Aggregate checksums[[:space:]]*$/ { checksums = NR }
		/^[[:space:]]*- name: Attest build provenance[[:space:]]*$/ { attest = NR; in_attest = 1; next }
		/^[[:space:]]*- name: Publish the GitHub release[[:space:]]*$/ { publish = NR; in_attest = 0 }
		in_attest {
			if ($0 ~ /subject-path:/ || $0 ~ /subject-digest:/) die("attestation must not mix subject-checksums with subject-path/subject-digest")
			if ($0 ~ /subject-checksums:[[:space:]]*dist\/SHA256SUMS[[:space:]]*$/) sum_input = 1
		}
		attest > 0 && NR > attest && $0 ~ />[[:space:]]*[^[:space:]]*SHA256SUMS/ { die("SHA256SUMS modified after attestation") }
		/gh release create/ { in_publish = 1 }
		in_publish && /dist\/\*\.tar\.gz dist\/\*\.zip dist\/SHA256SUMS/ { uploaded = 1 }
		END {
			if (!checksums || !attest || !publish) die("missing checksum/attestation/publish step")
			if (!(checksums < attest && attest < publish)) die("step order must be Aggregate checksums -> Attest build provenance -> Publish the GitHub release")
			if (!sum_input) die("attestation must pass subject-checksums: dist/SHA256SUMS")
			if (!uploaded) die("release upload does not upload dist/*.tar.gz dist/*.zip dist/SHA256SUMS")
		}
	' || exit 1
}

assert_provenance_workflow

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

git init -q "$work/repo"
cd "$work/repo"
git config user.name 'Release Test'
git config user.email 'release-test@example.invalid'

assert_tag() {
	expected=$1
	shift
	actual=$(sh "$helper" "$@")
	if [ "$actual" != "$expected" ]; then
		echo "FAIL: release tag $actual, want $expected" >&2
		exit 1
	fi
}

printf 'initial\n' >tracked.txt
git add tracked.txt
git commit -qm initial
first=$(git rev-parse HEAD)
assert_tag v0.0.1 "$first"

# An existing stable tag on the triggering commit is reused, making a rerun
# idempotent instead of manufacturing another release for the same commit.
git tag -a v0.1.3 -m 'v0.1.3'
assert_tag v0.1.3 "$first"

# Non-semver and prerelease tags are not stable releases. A stable tag on an
# unrelated commit must not affect main's version sequence either.
git tag v99.0.0-rc1
git tag vnot-a-release
unrelated=$(printf 'unrelated\n' | git commit-tree "HEAD^{tree}")
git tag v9.0.0 "$unrelated"
printf 'second\n' >>tracked.txt
git commit -qam second
second=$(git rev-parse HEAD)
assert_tag v0.1.4 "$second"

# Version ordering, not lexical or tag-date ordering, selects the baseline.
git tag -a v0.9.9 -m 'v0.9.9' "$second"
git tag -a v0.10.0 -m 'v0.10.0' "$second"
printf 'third\n' >>tracked.txt
git commit -qam third
third=$(git rev-parse HEAD)
assert_tag v0.10.1 "$third"
git tag -a v0.10.1 -m 'v0.10.1' "$third"

# Two workflow runs can allocate before either tag is published. Commit distance
# gives each main commit a distinct, ordered version even when publication
# finishes in reverse order; no shared concurrency queue can discard a push.
printf 'older\n' >>tracked.txt
git commit -qam older
older=$(git rev-parse HEAD)
printf 'newer\n' >>tracked.txt
git commit -qam newer
newer=$(git rev-parse HEAD)
assert_tag v0.10.2 "$older"
assert_tag v0.10.3 "$newer"
git tag -a v0.10.3 -m 'v0.10.3' "$newer"
assert_tag v0.10.2 "$older"
git tag -a v0.10.2 -m 'v0.10.2' "$older"
assert_tag v0.10.2 "$older"
assert_tag v0.10.3 "$newer"

printf 'next\n' >>tracked.txt
git commit -qam next
assert_tag v0.10.4 HEAD

echo 'PASS: main release trigger and deterministic concurrent patch tags'
