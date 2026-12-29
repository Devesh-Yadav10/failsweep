#!/bin/sh
# Runs failsweep on the sample shops and compares the findings with the
# expected ones. Needs a built ./failsweep and DATABASE_URL.
set -eu
cd "$(dirname "$0")"
tool=${FAILSWEEP:-$PWD/../failsweep}

# The kind of failure, the finding and the statement, one line each.
findings='
const r = JSON.parse(require("fs").readFileSync(".failsweep/last.json", "utf8"));
if (r.stopped) { console.log("stopped: " + r.stopped); }
for (const f of r.findings) console.log(`${f.step.fault} ${f.verdict} ${f.step.site.replace(/^commit after /, "commit ").slice(0, 60)}`.trimEnd());
'

check() {
	name=$1
	shift
	echo "== $name"
	(
		cd "$name"
		"$tool" --fail-on never "$@"
		node -e "$findings" | LC_ALL=C sort >.failsweep/got.txt
		diff expected.txt .failsweep/got.txt
	)
	echo "== $name is as expected"
}

if [ "${1:-go}" = go ]; then
	# Built once, so that every try takes a second and not a build.
	(cd go-shop && go test -c -o shop.test.exe .)
	check go-shop --hangs 0 -- ./shop.test.exe -test.run "^{test}\$"
fi
if [ "${1:-node}" = node ]; then check node-shop --hangs 0 -- npm test; fi
