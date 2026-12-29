#!/bin/sh
# Builds the files of a release into dist/. Usage: build-release.sh v0.1.0
set -eu
version=${1:?give a version, such as v0.1.0}
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist/work

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
	os=${target%/*}
	arch=${target#*/}
	name=failsweep_${os}_${arch}
	program=failsweep
	if [ "$os" = windows ]; then program=failsweep.exe; fi
	mkdir "dist/work/$name"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.release=$version" -o "dist/work/$name/$program" .
	cp LICENSE README.md "dist/work/$name/"
	if [ "$os" = windows ]; then
		(cd "dist/work/$name" && zip -q "../../$name.zip" ./*)
	else
		tar -C "dist/work/$name" -czf "dist/$name.tar.gz" .
	fi
	echo "$name"
done
rm -rf dist/work
(cd dist && sha256sum failsweep_* >checksums.txt)
