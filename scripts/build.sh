#!/usr/bin/env bash
set -euo pipefail

# Build packages.
# Usage: build.sh <package_list>
#    e.g. build.sh "$(go list ./...)"

PACKAGE_LIST="${1:?missing package list}"
# shellcheck disable=SC2086
go build ${PACKAGE_LIST}
