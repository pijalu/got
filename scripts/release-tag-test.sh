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
