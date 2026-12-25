#!/usr/bin/env bash
set -euo pipefail

# release_type "auto" follows the version's semver suffix (1.2.0-rc.1 is a pre-release).
is_prerelease() {
  case "$2" in
    prerelease) return 0 ;;
    release)    return 1 ;;
    *)          [[ "$1" == *-* ]] ;;
  esac
}
