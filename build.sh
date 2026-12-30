#!/bin/bash
#
#  build.sh build [<goos> <goarch>]     build to build/<goos>.<goarch>/
#  build.sh package <goos> <goarch>     build and create the release archive
#  build.sh install                     build and install in the go bin directory
#  build.sh check                       run the checks and tests
#
set -euo pipefail
cd "$(dirname "$0")"

MODULE="github.com/jvzantvoort/workspace"

# Only a clean checkout of a tag gives a release version, e.g. v1.2.3. Others
# get a suffix, so "workspace upgrade" knows they are development builds.
VERSION="$(git describe --tags --always --dirty 2>/dev/null || true)"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || true)"
BUILDTIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

build() {
    local goos="$1" goarch="$2" dest="build/$1.$2"
    mkdir -p "${dest}"
    CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" go build -trimpath \
        -ldflags "-s -w -X ${MODULE}/version.Version=${VERSION} -X ${MODULE}/version.Commit=${COMMIT} -X ${MODULE}/version.BuildTime=${BUILDTIME}" \
        -o "${dest}/" ./cmd/...
    echo "built ${dest}"
}

# The names are what "workspace upgrade" looks for
package() {
    local name="workspace.${VERSION#v}.$1.$2.tar.gz"
    build "$1" "$2"
    mkdir -p build/release
    tar -czf "build/release/${name}" -C "build/$1.$2" .
    (cd build/release && sha256sum "${name}" >"${name}.sha256")
    echo "created build/release/${name}"
}

goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
case "${1:-}" in
build) build "${2:-${goos}}" "${3:-${goarch}}" ;;
package) package "${2:?goos is missing}" "${3:?goarch is missing}" ;;
install)
    build "${goos}" "${goarch}"
    bindir="$(go env GOBIN)"
    bindir="${bindir:-$(go env GOPATH)/bin}"
    mkdir -p "${bindir}"
    install -m 755 "build/${goos}.${goarch}/workspace" "${bindir}/workspace"
    echo "installed ${bindir}/workspace"
    ;;
check)
    go vet ./...
    golangci-lint run ./...
    go test -race ./...
    ;;
*)
    sed -n '3,6s/^# *//p' "$0"
    exit 2
    ;;
esac
