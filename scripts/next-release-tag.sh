#!/bin/sh
set -eu

# Use the highest stable tag reachable from this commit as the baseline, then
# add the number of commits since that tag to its patch component. Distinct main
# commits therefore get distinct, history-ordered versions even when their CI
# jobs run concurrently. An existing stable tag on the commit itself is reused.
requested=${1:-HEAD}
commit=$(git rev-parse --verify --end-of-options "${requested}^{commit}")
tags=$(git tag --list 'v*' --merged "$commit" --sort=-version:refname)
latest_tag=$(printf '%s\n' "$tags" | grep -E '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | head -n 1 || true)

if [ -n "$latest_tag" ]; then
	distance=$(git rev-list --count "${latest_tag}^{commit}..${commit}")
	if [ "$distance" -eq 0 ]; then
		printf '%s\n' "$latest_tag"
		exit 0
	fi
else
	latest_tag=v0.0.0
	distance=$(git rev-list --count "$commit")
fi

version=${latest_tag#v}
major=${version%%.*}
remainder=${version#*.}
minor=${remainder%%.*}
patch=${remainder#*.}
printf 'v%s.%s.%s\n' "$major" "$minor" "$((patch + distance))"
