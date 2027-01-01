#!/usr/bin/env bash

lock_version() {
  local git_dir
  git_dir="$(git rev-parse --git-common-dir)"
  git_dir="$(cd "$git_dir" && pwd -P)"
  VERSION_LOCK="${git_dir}/autotyper-release.lock"
  if ! mkdir "$VERSION_LOCK"; then
    echo "could not acquire release lock: $VERSION_LOCK" >&2
    return 1
  fi
}

unlock_version() {
  if ! rmdir "$VERSION_LOCK"; then
    echo "could not remove release lock: $VERSION_LOCK" >&2
    return 1
  fi
}

load_version() {
  local content pattern
  if [[ ! -f "${PROJDIR}/version" ]]; then
    echo "missing version file: ${PROJDIR}/version" >&2
    return 1
  fi
  content="$(< "${PROJDIR}/version")"
  pattern='^([0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?) (0|[1-9][0-9]{0,8})$'
  if [[ ! "$content" =~ $pattern ]]; then
    echo "invalid version file; expected VERSION BUILD_NUMBER (for example: 1.0.1 0)" >&2
    return 1
  fi
  VERSION="${BASH_REMATCH[1]}"
  BUILD_NUMBER="${BASH_REMATCH[3]}"
}

increment_build() {
  if (( BUILD_NUMBER >= 999999999 )); then
    echo "build number has reached its maximum" >&2
    return 1
  fi
  BUILD_NUMBER=$((BUILD_NUMBER + 1))
  printf '%s %s\n' "$VERSION" "$BUILD_NUMBER" > "${PROJDIR}/version"
}
