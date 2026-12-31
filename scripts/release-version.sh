#!/usr/bin/env bash
set -euo pipefail

version=${1#v}
tag="v$version"
notes=$2

fail() {
	echo "$1" >&2
	exit 1
}

versions() {
	git -c versionsort.suffix=- tag -l 'v[0-9]*' --sort=version:refname
}

number='(0|[1-9][0-9]*)'
[[ "$version" =~ ^$number\.$number\.$number(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?$ ]] ||
	fail "$version is not a version such as 0.2.0 or 0.2.0-rc.1."
git merge-base --is-ancestor HEAD origin/main || fail "The commit of $tag is not on main."

if [ "$GITHUB_EVENT_NAME" != push ]; then
	[ "$GITHUB_REF" = refs/heads/main ] || fail "Run this workflow from main."
	[ -z "$(git tag -l "$tag")" ] || fail "The tag $tag already exists."
	git tag "$tag"
fi

newest=$(versions | tail -n 1)
[ "$newest" = "$tag" ] || fail "$tag is not newer than $newest."

if [[ "$version" == *-* ]]; then
	prerelease=true
	previous=$(versions | sed "/^$tag\$/d" | tail -n 1)
else
	prerelease=false
	previous=$(versions | sed "/^$tag\$/d; /-/d" | tail -n 1)
fi

echo "Image: \`ghcr.io/pitaya-md/sync:$version\`" >"$notes"
migrates=false
if [ -z "$previous" ]; then
	migrates=true
	printf '\nFirst version. The first start prepares the database.\n' >>"$notes"
else
	migrations=$(git diff --name-only --diff-filter=A "$previous" HEAD -- 'migrations/*.up.sql')
	if [ -n "$migrations" ]; then
		migrates=true
		{
			printf '\n> [!WARNING]\n'
			echo "> This version changes the database. Back it up before the update: earlier versions do not start on the changed database."
			echo ">"
			while read -r file; do
				echo "> - \`$(basename "$file" .up.sql)\`"
			done <<<"$migrations"
		} >>"$notes"
	fi
fi

echo "tag=$tag"
echo "version=$version"
echo "previous=$previous"
echo "prerelease=$prerelease"
echo "migrates=$migrates"
