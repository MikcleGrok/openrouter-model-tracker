#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C
transaction_active=no
transaction_kind=

usage() {
  printf '%s\n' "Usage: $0 install SOURCE DEST VERSION [ALIAS [COMPLETION_SOURCE COMPLETION_DEST]]" "       $0 uninstall DEST [ALIAS [COMPLETION_DEST]]"
}

fail() {
  printf 'ERROR: %s\n' "$1" >&2
  exit "${2:-1}"
}

validate_absolute_path() {
  path=$1
  name=$2
  test -n "$path" || fail "$name must not be empty"
  case "$path" in
    /*) ;;
    *) fail "$name must be an absolute path: $path" ;;
  esac
}

normalize_path() {
  path=$1
  case "$path" in
    /) printf '/\n' ;;
    /*) while test "$path" != /; do case "$path" in */) path=${path%/} ;; *) break ;; esac; done; printf '%s\n' "$path" ;;
    *) fail "path must be absolute: $path" ;;
  esac
}

canonicalize_directory() {
  path=$(normalize_path "$1")
  current=/
  old_ifs=$IFS
  IFS=/
  set -f
  for component in ${path#/}; do
    test -n "$component" || continue
    current="${current%/}/$component"
    if test -L "$current"; then
      link_target=$(cd -P "$current" && pwd -P) || fail "cannot resolve destination parent symlink: $current"
      test "${current##*/}" = "${link_target##*/}" || fail "destination parent symlink is not a trusted parent alias: $current -> $link_target"
    fi
  done
  set +f
  IFS=$old_ifs
  probe=$path
  suffix=
  while ! test -e "$probe" && ! test -L "$probe"; do
    suffix="/${probe##*/}$suffix"
    probe=${probe%/*}
    test -n "$probe" || probe=/
  done
  test -d "$probe" || fail "destination parent is not a directory: $probe"
  resolved=$(cd -P "$probe" && pwd -P) || fail "cannot canonicalize destination parent: $probe"
  printf '%s%s\n' "$resolved" "$suffix"
}

canonicalize_target() {
  target=$1
  case "$target" in
    /*) resolved_target=$target ;;
    *) resolved_target=$(dirname "$2")/$target ;;
  esac
  printf '%s/%s\n' "$(canonicalize_directory "${resolved_target%/*}")" "${resolved_target##*/}"
}

revalidate_paths() {
  current_destination_dir=$(canonicalize_directory "$destination_dir")
  test "$current_destination_dir" = "$destination_dir" || fail "destination parent changed after lock: $destination_dir -> $current_destination_dir"
  test "$(directory_identity "$destination_dir")" = "$destination_dir_identity" || fail "destination parent identity changed after lock: $destination_dir"
  if test -n "${completion_destination:-}"; then
    current_completion_dir=$(canonicalize_directory "$completion_dir")
    test "$current_completion_dir" = "$completion_dir" || fail "completion parent changed after lock: $completion_dir -> $current_completion_dir"
    test "$(directory_identity "$completion_dir")" = "$completion_dir_identity" || fail "completion parent identity changed after lock: $completion_dir"
  fi
  ensure_trusted_directory "$destination_dir"
  test -z "${completion_destination:-}" || ensure_trusted_directory "$completion_dir"
  assert_no_path_collisions
}

paths_overlap() {
  first=$1
  second=$2
  case "$first/" in "$second/"*|"$second") return 0 ;; esac
  case "$second/" in "$first/"*|"$first") return 0 ;; esac
  return 1
}

assert_no_path_collisions() {
  paths=("$destination" "$marker")
  test -z "${alias:-}" || paths+=("$alias" "$(marker_path "$alias")")
  if test -n "${completion_destination:-}"; then
    paths+=("$completion_destination" "$(completion_marker_path "$completion_destination")" "$completion_alias_omt" "$(completion_marker_path "$completion_alias_omt")" "$completion_alias_legacy" "$(completion_marker_path "$completion_alias_legacy")")
    paths_overlap "$destination_dir" "$completion_dir" && fail "BINDIR and COMPLETIONDIR overlap: $destination_dir and $completion_dir"
  fi
  for ((i = 0; i < ${#paths[@]}; i++)); do
    for ((j = i + 1; j < ${#paths[@]}; j++)); do
      test "${paths[i]}" != "${paths[j]}" || fail "installation path collision: ${paths[i]}"
    done
  done
}

check_trusted_symlink() {
  path=$1
  if test -L "$path"; then
    resolved=$(cd -P "$path" && pwd -P) || fail "cannot resolve destination path: $path"
    test -d "$resolved" || fail "destination path symlink target is not a directory: $path -> $resolved"
  fi
}

directory_identity() {
  stat -c '%d:%i' "$1" 2>/dev/null || stat -f '%d:%i' "$1"
}

sha256_file() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d ' ' -f 1
  elif command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d ' ' -f 1
  else
    fail 'neither shasum nor sha256sum is available'
  fi
}

path_exists() {
  test -e "$1" || test -L "$1"
}

pause_after_move() {
  test "${OPENROUTER_INSTALL_PAUSE_AFTER_MOVE:-}" = "$1" || return 0
  sleep 5
}

is_homebrew_openrouter_alias() {
  alias_path=$1
  alias_target=$2
  destination_directory=$3
  homebrew_prefix=${destination_directory%/bin}
  case "$alias_target" in
    /*) resolved_target="$alias_target" ;;
    *) resolved_target=$(dirname "$alias_path")/$alias_target ;;
  esac
  case "$alias_target" in
    ../Cellar/openrouter/*/bin/omt) homebrew_version=${alias_target#../Cellar/openrouter/}; homebrew_version=${homebrew_version%/bin/omt}; case "$homebrew_version" in ''|*[!0-9.]*|.*|*.) return 1 ;; esac; test -x "$resolved_target"; return ;;
  esac
  resolved_target="$(canonicalize_directory "${resolved_target%/*}")/${resolved_target##*/}"
  case "$resolved_target" in
    "$homebrew_prefix"/Cellar/openrouter/*/bin/omt) homebrew_version=${resolved_target#"$homebrew_prefix"/Cellar/openrouter/}; homebrew_version=${homebrew_version%/bin/omt} ;;
    *) return 1 ;;
  esac
  case "$homebrew_version" in
    ''|*[!0-9.]*|.*|*.) return 1 ;;
  esac
  test -x "$resolved_target"
}

command -v stat >/dev/null 2>&1 || fail 'stat is required'

ensure_trusted_directory() {
  directory=$1
  test -n "$directory" || fail 'destination directory must not be empty'
  case "$directory" in
    /*) current=/; components=${directory#/} ;;
    *) fail "destination directory must be absolute: $directory" ;;
  esac
  old_ifs=$IFS
  IFS=/
  set -f
  for component in $components; do
    test -n "$component" || continue
    test "$component" != . && test "$component" != .. || fail "destination contains unsafe path component: $directory"
    if test "$current" = /; then
      current="/$component"
    else
      current="$current/$component"
    fi
    check_trusted_symlink "$current"
    if test -e "$current"; then
      test -d "$current" || fail "destination path component is not a directory: $current"
    else
      mkdir -p "$current"
      test -d "$current" || fail "destination path component is not a directory: $current"
    fi
    check_trusted_symlink "$current"
  done
  set +f
  IFS=$old_ifs
}

acquire_locks() {
  lock_dirs=()
  lock_created_dirs=()
  for directory in "$@"; do
    duplicate=no
    for locked_directory in "${lock_dirs[@]}"; do
      test "$locked_directory" = "$directory" && duplicate=yes
    done
    test "$duplicate" = yes || lock_dirs+=("$directory")
  done
  if test "${#lock_dirs[@]}" -eq 2 && test "${lock_dirs[1]}" '<' "${lock_dirs[0]}"; then
    lock_dirs=("${lock_dirs[1]}" "${lock_dirs[0]}")
  fi
  lock_timeout_seconds=${OPENROUTER_INSTALL_LOCK_TIMEOUT_SECONDS:-60}
  case "$lock_timeout_seconds" in
    ''|*[!0-9]*) fail 'OPENROUTER_INSTALL_LOCK_TIMEOUT_SECONDS must be a non-negative integer' ;;
  esac
  lock_acquired=no
  lock_identities=()
  lock_token=$(printf '%s:%s:%s' "$$" "$RANDOM" "$(date +%s 2>/dev/null || date +%s)")
  trap cleanup EXIT
  trap 'handle_signal 129' HUP
  trap 'handle_signal 130' INT
  trap 'handle_signal 143' TERM
  attempts=0
  for lock_directory in "${lock_dirs[@]}"; do
    test -w "$lock_directory" && test -x "$lock_directory" || fail "destination directory is not writable: $lock_directory"
    lock_dir=$lock_directory/.openrouter-install.lock
    lock_owner_file=$lock_dir/owner
    while ! mkdir "$lock_dir" 2>/dev/null; do
      attempts=$((attempts + 1))
      test "$attempts" -le "$((lock_timeout_seconds * 10))" || fail "timed out waiting ${lock_timeout_seconds} seconds for installation lock: $lock_dir"
      sleep 0.1
    done
    lock_acquired=yes
    lock_created_dirs+=("$lock_directory")
    lock_identities+=("$(stat -c '%d:%i' "$lock_dir" 2>/dev/null || stat -f '%d:%i' "$lock_dir")")
    printf '%s\n' "$lock_token" > "$lock_owner_file" || fail "cannot write installation lock owner: $lock_owner_file"
    chmod 600 "$lock_owner_file" || fail "cannot protect installation lock owner: $lock_owner_file"
    test "$(cat "$lock_owner_file")" = "$lock_token" || fail "installation lock owner verification failed: $lock_owner_file"
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = lock-init; then fail 'injected lock initialization failure'; fi
  done
}

cleanup() {
  status=$?
  if test "${transaction_active:-no}" = yes; then
    if test "$transaction_kind" = install; then rollback_install; else rollback_uninstall; fi
    if test $? -ne 0; then
      status=1
      printf '%s\n' 'ERROR: rollback failed; transaction and recovery evidence retained' >&2
    fi
  fi
  if test "${transaction_active:-no}" != yes; then
    rm -f "${temporary:-}" "${marker_temporary:-}" "${alias_temporary:-}" "${backup_binary:-}" "${backup_marker:-}" "${backup_alias:-}" "${removal_binary:-}" "${removal_marker:-}" "${removal_alias:-}" "${removal_completion:-}" "${removal_completion_marker:-}" "${removal_completion_alias:-}" "${removal_completion_alias_marker:-}" "${removal_completion_legacy:-}" "${removal_completion_legacy_marker:-}" "${completion_temporary:-}" "${completion_marker_temporary:-}" "${completion_alias_temporary:-}" "${completion_alias_marker_temporary:-}" "${completion_alias_legacy_temporary:-}" "${completion_alias_legacy_marker_temporary:-}" "${completion_backup:-}" "${completion_marker_backup:-}" "${completion_alias_backup:-}" "${completion_alias_marker_backup:-}" "${completion_alias_legacy_backup:-}" "${completion_alias_legacy_marker_backup:-}"
  else
    rm -f "${temporary:-}" "${marker_temporary:-}" "${alias_temporary:-}" "${completion_temporary:-}" "${completion_marker_temporary:-}" "${completion_alias_temporary:-}" "${completion_alias_marker_temporary:-}" "${completion_alias_legacy_temporary:-}" "${completion_alias_legacy_marker_temporary:-}"
  fi
  if test "${lock_acquired:-no}" = yes; then
    for lock_index in "${!lock_dirs[@]}"; do
      lock_directory=${lock_dirs[lock_index]}
      lock_dir=$lock_directory/.openrouter-install.lock
      lock_owner_file=$lock_dir/owner
      current_identity=$(stat -c '%d:%i' "$lock_dir" 2>/dev/null || stat -f '%d:%i' "$lock_dir" 2>/dev/null || true)
      if test "$current_identity" = "${lock_identities[lock_index]:-}" && test -f "$lock_owner_file" && test "$(cat "$lock_owner_file" 2>/dev/null)" = "$lock_token"; then
        rm -f "$lock_owner_file"
        rmdir "$lock_dir" 2>/dev/null || true
      fi
    done
  fi
  exit "$status"
}

handle_signal() {
  signal_status=$1
  if test "${transaction_active:-no}" = yes; then
    if test "$transaction_kind" = install; then rollback_install; else rollback_uninstall; fi
    if test $? -ne 0; then printf '%s\n' 'ERROR: rollback failed during signal handling; recovery evidence retained' >&2; fi
  fi
  trap - HUP INT TERM
  exit "$signal_status"
}

rollback_install() {
  rollback_status=0
  rollback_remove() { if path_exists "$1" && ! rm -f "$1"; then printf 'ERROR: rollback could not remove %s; recovery evidence retained\n' "$1" >&2; rollback_status=1; fi; }
  rollback_restore() { if path_exists "$1"; then mv "$1" "$2" || { printf 'ERROR: rollback could not restore %s to %s; recovery evidence retained\n' "$1" "$2" >&2; rollback_status=1; }; elif ! path_exists "$2"; then printf 'ERROR: rollback lost both backup %s and target %s; recovery evidence retained\n' "$1" "$2" >&2; rollback_status=1; fi; }
  test "${installed_destination:-no}" = yes && rollback_remove "$destination"
  test "${installed_marker:-no}" = yes && rollback_remove "$marker"
  test "${installed_alias:-no}" = yes && rollback_remove "$alias"
  test "${installed_completion:-no}" = yes && rollback_remove "$completion_destination"
  test "${installed_completion_marker:-no}" = yes && rollback_remove "$completion_marker"
  test "${installed_completion_alias:-no}" = yes && rollback_remove "$completion_alias_omt"
  test "${installed_completion_alias_marker:-no}" = yes && rollback_remove "$(completion_marker_path "$completion_alias_omt")"
  test "${installed_completion_legacy:-no}" = yes && rollback_remove "$completion_alias_legacy"
  test "${installed_completion_legacy_marker:-no}" = yes && rollback_remove "$(completion_marker_path "$completion_alias_legacy")"
  test "${staged_binary:-no}" = yes && rollback_restore "$backup_binary" "$destination"
  test "${staged_marker:-no}" = yes && rollback_restore "$backup_marker" "$marker"
  test "${staged_alias:-no}" = yes && rollback_restore "$backup_alias" "$alias"
  test "${staged_completion:-no}" = yes && rollback_restore "$completion_backup" "$completion_destination"
  test "${staged_completion_marker:-no}" = yes && rollback_restore "$completion_marker_backup" "$completion_marker"
  test "${staged_completion_alias:-no}" = yes && rollback_restore "$completion_alias_backup" "$completion_alias_omt"
  test "${staged_completion_alias_marker:-no}" = yes && rollback_restore "$completion_alias_marker_backup" "$(completion_marker_path "$completion_alias_omt")"
  test "${staged_completion_legacy:-no}" = yes && rollback_restore "$completion_alias_legacy_backup" "$completion_alias_legacy"
  test "${staged_completion_legacy_marker:-no}" = yes && rollback_restore "$completion_alias_legacy_marker_backup" "$(completion_marker_path "$completion_alias_legacy")"
  if test "$rollback_status" -eq 0; then transaction_active=no; return 0; fi
  return 1
}

rollback_uninstall() {
  rollback_status=0
  rollback_restore() { if path_exists "$1"; then mv "$1" "$2" || rollback_status=1; elif ! path_exists "$2"; then printf 'ERROR: rollback lost both staged removal %s and target %s; recovery evidence retained\n' "$1" "$2" >&2; rollback_status=1; fi; }
  test "${unstaged_binary:-no}" = yes && rollback_restore "$removal_binary" "$destination"
  test "${unstaged_marker:-no}" = yes && rollback_restore "$removal_marker" "$marker"
  test "${unstaged_alias:-no}" = yes && rollback_restore "$removal_alias" "$alias"
  test "${unstaged_completion:-no}" = yes && rollback_restore "$removal_completion" "$completion_destination"
  test "${unstaged_completion_marker:-no}" = yes && rollback_restore "$removal_completion_marker" "$completion_marker"
  test "${unstaged_completion_alias:-no}" = yes && rollback_restore "$removal_completion_alias" "$completion_alias_omt"
  test "${unstaged_completion_alias_marker:-no}" = yes && rollback_restore "$removal_completion_alias_marker" "$(completion_marker_path "$completion_alias_omt")"
  test "${unstaged_completion_legacy:-no}" = yes && rollback_restore "$removal_completion_legacy" "$completion_alias_legacy"
  test "${unstaged_completion_legacy_marker:-no}" = yes && rollback_restore "$removal_completion_legacy_marker" "$(completion_marker_path "$completion_alias_legacy")"
  if test "$rollback_status" -eq 0; then transaction_active=no; return 0; fi
  return 1
}

marker_path() {
  printf '%s.openrouter-owner\n' "$1"
}

write_marker() {
  marker_file=$1
  marker_destination=$2
  marker_version=$3
  printf '%s\n' 'openrouter-installer-marker-v1' "identifier=openrouter-model-tracker" "destination=$marker_destination" "version=$marker_version" > "$marker_file"
  chmod 600 "$marker_file"
}

valid_marker() {
  marker_file=$1
  expected_destination=$2
  expected_binary=$3
  test -f "$marker_file" || return 1
  test "$(stat -c '%a' "$marker_file" 2>/dev/null || stat -f '%Lp' "$marker_file")" = 600 || return 1
  test "$(sed -n '1p' "$marker_file")" = 'openrouter-installer-marker-v1' || return 1
  test "$(sed -n '2p' "$marker_file")" = 'identifier=openrouter-model-tracker' || return 1
  test "$(sed -n '3p' "$marker_file")" = "destination=$expected_destination" || return 1
  marker_version=$(sed -n '4p' "$marker_file")
  case "$marker_version" in version=?) ;; version=??*) ;; *) return 1 ;; esac
  test "$(wc -l < "$marker_file" | tr -d ' ')" = 4 || return 1
  actual_version=$("$expected_binary" --version 2>/dev/null) || return 1
  actual_short_version=$("$expected_binary" version 2>/dev/null) || return 1
  test "$actual_version" = "openrouter version ${marker_version#version=}" || return 1
  test "$actual_short_version" = "openrouter ${marker_version#version=}" || return 1
}

completion_marker_path() {
  printf '%s.openrouter-owner\n' "$1"
}

write_completion_marker() {
  marker_file=$1
  marker_destination=$2
  marker_checksum=$3
  marker_target=$4
  printf '%s\n' 'openrouter-completion-marker-v1' 'identifier=openrouter-model-tracker' "destination=$marker_destination" "checksum=$marker_checksum" "target=$marker_target" > "$marker_file"
  chmod 600 "$marker_file"
}

valid_completion_marker() {
  marker_file=$1
  expected_destination=$2
  expected_target=$3
  expected_file=$4
  test -f "$marker_file" || return 1
  test "$(stat -c '%a' "$marker_file" 2>/dev/null || stat -f '%Lp' "$marker_file")" = 600 || return 1
  test "$(sed -n '1p' "$marker_file")" = 'openrouter-completion-marker-v1' || return 1
  test "$(sed -n '2p' "$marker_file")" = 'identifier=openrouter-model-tracker' || return 1
  test "$(sed -n '3p' "$marker_file")" = "destination=$expected_destination" || return 1
  checksum=$(sed -n '4p' "$marker_file")
  case "$checksum" in checksum=????????????????????????????????????????????????????????????????) ;; *) return 1 ;; esac
  test "$(sha256_file "$expected_file")" = "${checksum#checksum=}" || return 1
  test "$(sed -n '5p' "$marker_file")" = "target=$expected_target" || return 1
  test "$(wc -l < "$marker_file" | tr -d ' ')" = 5 || return 1
}

validate_completion_object() {
  completion_path=$1
  completion_marker=$2
  completion_target=$3
  if test -L "$completion_path"; then
    fail "refusing to replace unmanaged completion symlink: $completion_path"
  fi
  if test -d "$completion_path"; then
    fail "refusing to replace directory: $completion_path"
  fi
  if test -e "$completion_path"; then
    valid_completion_marker "$completion_marker" "$completion_path" "$completion_target" "$completion_path" || fail "refusing to replace unmanaged or modified completion; preserved $completion_path and $completion_marker"
  elif path_exists "$completion_marker"; then
    fail "refusing to replace stale completion ownership marker: $completion_marker"
  fi
}

case "${1:-}" in
  install)
    test "$#" -ge 4 && test "$#" -le 7 || { usage >&2; exit 2; }
    source=$2
    destination=$3
    expected_version=$4
    alias=${5:-}
    completion_source=${6:-}
    completion_destination=${7:-}
    { test -z "$completion_source" && test -z "$completion_destination"; } || { test -n "$completion_source" && test -n "$completion_destination"; } || { usage >&2; exit 2; }
    validate_absolute_path "$destination" destination
    destination_dir=$(canonicalize_directory "${destination%/*}")
    destination="$destination_dir/${destination##*/}"
    validate_absolute_path "$destination_dir" 'destination directory'
    test -f "$source" && test -x "$source" || fail "source executable is missing or not executable: $source"
    test "${destination##*/}" != "$destination" || fail "destination must include a file name"
    test -n "$expected_version" || fail 'expected version must not be empty'
    test ! -d "$destination" || fail "refusing to replace directory: $destination"
    test ! -L "$destination" || fail "refusing to replace symlink: $destination"
    marker=$(marker_path "$destination")
    if path_exists "$marker" && test ! -f "$marker"; then fail "refusing to replace dangling ownership marker: $marker"; fi
    if test -n "$alias"; then
      validate_absolute_path "$alias" alias
      alias_dir=$(canonicalize_directory "${alias%/*}")
      alias="$alias_dir/${alias##*/}"
    fi
    if test -n "$completion_source"; then
      test -f "$completion_source" || fail "completion source is missing: $completion_source"
      validate_absolute_path "$completion_destination" completion_destination
      completion_dir=$(canonicalize_directory "${completion_destination%/*}")
      completion_destination="$completion_dir/${completion_destination##*/}"
      completion_alias_omt="$completion_dir/omt"
      completion_alias_legacy="$completion_dir/openrouter-model-tracker"
    fi
    assert_no_path_collisions
    ensure_trusted_directory "$destination_dir"
    if test -n "${completion_source:-}"; then ensure_trusted_directory "$completion_dir"; acquire_locks "$destination_dir" "$completion_dir"; else acquire_locks "$destination_dir"; fi
    destination_dir_identity=$(directory_identity "$destination_dir")
    test -z "${completion_destination:-}" || completion_dir_identity=$(directory_identity "$completion_dir")
    if test -n "$alias"; then
      validate_absolute_path "$alias" alias
      test "${alias%/*}" = "$destination_dir" || fail "alias must be in the canonical destination directory: $alias"
      test "$alias" != "$destination" || fail 'alias must differ from canonical destination'
      if test -L "$alias"; then
        alias_target=$(readlink "$alias") || fail "cannot read alias symlink: $alias"
        test "$(canonicalize_target "$alias_target" "$alias")" = "$destination" || is_homebrew_openrouter_alias "$alias" "$alias_target" "$destination_dir" || fail "refusing to replace unmanaged alias symlink: $alias -> $alias_target"
      elif test -e "$alias"; then
        fail "refusing to replace unmanaged alias: $alias"
      fi
    fi
    if test -n "$completion_source"; then
      validate_absolute_path "$completion_destination" completion_destination
      validate_absolute_path "$completion_dir" 'completion directory'
      validate_completion_object "$completion_destination" "$(completion_marker_path "$completion_destination")" "$completion_destination"
      for completion_alias in "$completion_alias_omt" "$completion_alias_legacy"; do
        completion_alias_marker=$(completion_marker_path "$completion_alias")
        if test -L "$completion_alias"; then
          test "$(readlink "$completion_alias")" = "$(basename "$completion_destination")" || fail "refusing to replace unmanaged completion alias symlink: $completion_alias"
          valid_completion_marker "$completion_alias_marker" "$completion_alias" "$(basename "$completion_destination")" "$completion_destination" || fail "refusing to replace unmanaged or modified completion alias; preserved $completion_alias"
        elif path_exists "$completion_alias" || path_exists "$completion_alias_marker"; then
          fail "refusing to replace unmanaged completion alias: $completion_alias"
        fi
      done
    fi
    actual_version=$("$source" --version 2>/dev/null) || fail 'source executable rejected --version'
    test "$actual_version" = "openrouter version $expected_version" || fail "source version mismatch: expected openrouter version $expected_version, got $actual_version"
    actual_short_version=$("$source" version 2>/dev/null) || fail 'source executable rejected version'
    test "$actual_short_version" = "openrouter $expected_version" || fail "source version command mismatch: expected openrouter $expected_version, got $actual_short_version"
    "$source" --help >/dev/null 2>&1 || fail 'source executable rejected --help'
    test ! -d "$destination" || fail "refusing to replace directory: $destination"
    test ! -L "$destination" || fail "refusing to replace symlink: $destination"
    mode=$(stat -c '%a' "$source" 2>/dev/null || stat -f '%Lp' "$source")
    temporary=$(mktemp "$destination_dir/.${destination##*/}.tmp.XXXXXX")
    cp "$source" "$temporary"
    chmod "$mode" "$temporary"
    test -x "$temporary" || fail 'temporary artifact is not executable'
    test "$("$temporary" --version)" = "openrouter version $expected_version" || fail 'temporary --version verification failed'
    test "$("$temporary" version)" = "openrouter $expected_version" || fail 'temporary version verification failed'
    "$temporary" --help >/dev/null 2>&1 || fail 'temporary --help verification failed'
    marker=$(marker_path "$destination")
    marker_temporary=$(mktemp "$destination_dir/.${destination##*/}.owner.tmp.XXXXXX")
    write_marker "$marker_temporary" "$destination" "$expected_version"
    valid_marker "$marker_temporary" "$destination" "$temporary" || fail 'temporary ownership marker verification failed'
    backup_binary=$(mktemp "$destination_dir/.${destination##*/}.binary-backup.XXXXXX")
    backup_marker=$(mktemp "$destination_dir/.${destination##*/}.marker-backup.XXXXXX")
    rm -f "$backup_binary" "$backup_marker"
    if test -n "$alias"; then
      alias_temporary=$(mktemp "$destination_dir/.${alias##*/}.tmp.XXXXXX")
      rm -f "$alias_temporary"
      ln -s "$destination" "$alias_temporary"
      backup_alias=$(mktemp "$destination_dir/.${alias##*/}.backup.XXXXXX")
      rm -f "$backup_alias"
    fi
    if test -n "$completion_source"; then
      completion_temporary=$(mktemp "$completion_dir/.${completion_destination##*/}.tmp.XXXXXX")
      cp "$completion_source" "$completion_temporary"
      chmod 644 "$completion_temporary"
      completion_checksum=$(sha256_file "$completion_temporary")
      completion_marker=$(completion_marker_path "$completion_destination")
      completion_marker_temporary=$(mktemp "$completion_dir/.${completion_destination##*/}.owner.tmp.XXXXXX")
      write_completion_marker "$completion_marker_temporary" "$completion_destination" "$completion_checksum" "$completion_destination"
      completion_alias_temporary=$(mktemp "$completion_dir/.omt.tmp.XXXXXX")
      rm -f "$completion_alias_temporary"
      ln -s "$(basename "$completion_destination")" "$completion_alias_temporary"
      completion_alias_marker_temporary=$(mktemp "$completion_dir/.omt.owner.tmp.XXXXXX")
      write_completion_marker "$completion_alias_marker_temporary" "$completion_alias_omt" "$completion_checksum" "$(basename "$completion_destination")"
      completion_alias_legacy_temporary=$(mktemp "$completion_dir/.openrouter-model-tracker.tmp.XXXXXX")
      rm -f "$completion_alias_legacy_temporary"
      ln -s "$(basename "$completion_destination")" "$completion_alias_legacy_temporary"
      completion_alias_legacy_marker_temporary=$(mktemp "$completion_dir/.openrouter-model-tracker.owner.tmp.XXXXXX")
      write_completion_marker "$completion_alias_legacy_marker_temporary" "$completion_alias_legacy" "$completion_checksum" "$(basename "$completion_destination")"
      completion_backup=$(mktemp "$completion_dir/.${completion_destination##*/}.backup.XXXXXX"); rm -f "$completion_backup"
      completion_marker_backup=$(mktemp "$completion_dir/.${completion_destination##*/}.marker-backup.XXXXXX"); rm -f "$completion_marker_backup"
      completion_alias_backup=$(mktemp "$completion_dir/.omt.backup.XXXXXX"); rm -f "$completion_alias_backup"
      completion_alias_marker_backup=$(mktemp "$completion_dir/.omt.marker-backup.XXXXXX"); rm -f "$completion_alias_marker_backup"
      completion_alias_legacy_backup=$(mktemp "$completion_dir/.openrouter-model-tracker.backup.XXXXXX"); rm -f "$completion_alias_legacy_backup"
      completion_alias_legacy_marker_backup=$(mktemp "$completion_dir/.openrouter-model-tracker.marker-backup.XXXXXX"); rm -f "$completion_alias_legacy_marker_backup"
    fi
    staged_binary=no; staged_marker=no; staged_alias=no; staged_completion=no; staged_completion_marker=no; staged_completion_alias=no; staged_completion_alias_marker=no; staged_completion_legacy=no; staged_completion_legacy_marker=no
    installed_destination=no; installed_marker=no; installed_alias=no; installed_completion=no; installed_completion_marker=no; installed_completion_alias=no; installed_completion_alias_marker=no; installed_completion_legacy=no; installed_completion_legacy_marker=no
    transaction_kind=install; transaction_active=yes; revalidate_paths
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = pause-before-stage; then sleep 5; fi
    if path_exists "$destination"; then staged_binary=yes; if ! mv "$destination" "$backup_binary"; then fail 'cannot stage existing binary; preserved installation'; fi; pause_after_move install-stage-binary; fi
    if path_exists "$marker"; then staged_marker=yes; if ! mv "$marker" "$backup_marker"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing ownership marker; previous installation restored'; fi; pause_after_move install-stage-marker; fi
    if test -n "$alias" && path_exists "$alias"; then staged_alias=yes; if ! mv "$alias" "$backup_alias"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing alias; previous installation restored'; fi; pause_after_move install-stage-alias; fi
    if test -n "$completion_source"; then
      if path_exists "$completion_destination"; then staged_completion=yes; if ! mv "$completion_destination" "$completion_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing completion; previous installation restored'; fi; pause_after_move install-stage-completion; fi
      if path_exists "$completion_marker"; then staged_completion_marker=yes; if ! mv "$completion_marker" "$completion_marker_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing completion marker; previous installation restored'; fi; pause_after_move install-stage-completion-marker; fi
      if path_exists "$completion_alias_omt"; then staged_completion_alias=yes; if ! mv "$completion_alias_omt" "$completion_alias_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing completion alias; previous installation restored'; fi; pause_after_move install-stage-completion-alias; fi
      if path_exists "$completion_alias_omt.openrouter-owner"; then staged_completion_alias_marker=yes; if ! mv "$completion_alias_omt.openrouter-owner" "$completion_alias_marker_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing completion alias marker; previous installation restored'; fi; pause_after_move install-stage-completion-alias-marker; fi
      if path_exists "$completion_alias_legacy"; then staged_completion_legacy=yes; if ! mv "$completion_alias_legacy" "$completion_alias_legacy_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing legacy completion alias; previous installation restored'; fi; pause_after_move install-stage-completion-legacy; fi
      if path_exists "$completion_alias_legacy.openrouter-owner"; then staged_completion_legacy_marker=yes; if ! mv "$completion_alias_legacy.openrouter-owner" "$completion_alias_legacy_marker_backup"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage existing legacy completion marker; previous installation restored'; fi; pause_after_move install-stage-completion-legacy-marker; fi
    fi
    revalidate_paths
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = install-after-staging; then rollback_install; fail 'injected install failure; previous installation restored'; fi
    installed_destination=yes; if ! mv "$temporary" "$destination"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'installation replacement failed; previous installation restored'; fi; pause_after_move install-destination
    installed_marker=yes; if ! mv "$marker_temporary" "$marker"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'ownership marker replacement failed; previous installation restored'; fi; pause_after_move install-marker
    if test -n "$alias"; then installed_alias=yes; if ! mv "$alias_temporary" "$alias"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'alias replacement failed; previous installation restored'; fi; pause_after_move install-alias; fi
    if test -n "$completion_source"; then
      installed_completion=yes; if ! mv "$completion_temporary" "$completion_destination"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'completion replacement failed; previous installation restored'; fi; pause_after_move install-completion
      installed_completion_marker=yes; if ! mv "$completion_marker_temporary" "$completion_marker"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'completion marker replacement failed; previous installation restored'; fi; pause_after_move install-completion-marker
      installed_completion_alias=yes; if ! mv "$completion_alias_temporary" "$completion_alias_omt"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'completion alias replacement failed; previous installation restored'; fi; pause_after_move install-completion-alias
      installed_completion_alias_marker=yes; if ! mv "$completion_alias_marker_temporary" "$(completion_marker_path "$completion_alias_omt")"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'completion alias marker replacement failed; previous installation restored'; fi; pause_after_move install-completion-alias-marker
      installed_completion_legacy=yes; if ! mv "$completion_alias_legacy_temporary" "$completion_alias_legacy"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'legacy completion alias replacement failed; previous installation restored'; fi; pause_after_move install-completion-legacy
      installed_completion_legacy_marker=yes; if ! mv "$completion_alias_legacy_marker_temporary" "$(completion_marker_path "$completion_alias_legacy")"; then rollback_install || fail 'rollback failed; recovery evidence retained'; fail 'legacy completion marker replacement failed; previous installation restored'; fi; pause_after_move install-completion-legacy-marker
    fi
    installed_mode=$(stat -c '%a' "$destination" 2>/dev/null || stat -f '%Lp' "$destination")
    if test "$installed_mode" != "$mode"; then rollback_install; fail "installed artifact mode changed: expected $mode, got $installed_mode"; fi
    transaction_active=no
    rm -f "$backup_binary" "$backup_marker" "${backup_alias:-}"
    printf '%s\n' "Installed $destination (version $expected_version)"
    test -z "$alias" || printf '%s\n' "Managed alias $alias -> $destination"
    test -z "$completion_source" || printf '%s\n' "Installed Bash completion $completion_destination (aliases: omt, openrouter-model-tracker)"
    ;;
  uninstall)
    test "$#" -ge 2 && test "$#" -le 4 || { usage >&2; exit 2; }
    destination=$2
    alias=${3:-}
    completion_destination=${4:-}
    completion_managed=no
    validate_absolute_path "$destination" destination
    test "${destination##*/}" != "$destination" || fail "destination must include a file name"
    raw_destination_dir=${destination%/*}
    test -d "$raw_destination_dir" || { printf '%s\n' "PASS: no managed installation at $destination (parent is absent)"; exit 0; }
    destination_dir=$(canonicalize_directory "${destination%/*}")
    destination="$destination_dir/${destination##*/}"
    validate_absolute_path "$destination_dir" 'destination directory'
    if test -n "$alias"; then
      validate_absolute_path "$alias" alias
      alias_dir=$(canonicalize_directory "${alias%/*}")
      alias="$alias_dir/${alias##*/}"
      test "${alias%/*}" = "$destination_dir" || fail "alias must be in the canonical destination directory: $alias"
      test "$alias" != "$destination" || fail 'alias must differ from canonical destination'
    fi
    marker=$(marker_path "$destination")
    if test -n "$completion_destination"; then
      validate_absolute_path "$completion_destination" completion_destination
      completion_dir=$(canonicalize_directory "${completion_destination%/*}")
      completion_destination="$completion_dir/${completion_destination##*/}"
      completion_alias_omt="$completion_dir/omt"
      completion_alias_legacy="$completion_dir/openrouter-model-tracker"
    fi
    if test -z "$completion_destination" && ! path_exists "$destination" && ! path_exists "$marker"; then
      printf '%s\n' "PASS: no managed installation at $destination"
      exit 0
    fi
    if test -n "$completion_destination" && ! path_exists "$destination" && ! path_exists "$marker" && ! path_exists "$completion_destination" && ! path_exists "$(completion_marker_path "$completion_destination")"; then
      printf '%s\n' "PASS: no managed installation at $destination or $completion_destination"
      exit 0
    fi
    assert_no_path_collisions
    ensure_trusted_directory "$destination_dir"
    if test -n "$completion_destination" && { test -e "$completion_dir" || test -L "$completion_dir"; }; then ensure_trusted_directory "$completion_dir"; acquire_locks "$destination_dir" "$completion_dir"; else acquire_locks "$destination_dir"; fi
    destination_dir_identity=$(directory_identity "$destination_dir")
    test -z "${completion_destination:-}" || completion_dir_identity=$(directory_identity "$completion_dir")
    if test -n "$completion_destination"; then
      validate_absolute_path "$completion_destination" completion_destination
      completion_dir=$(normalize_path "$completion_dir")
      completion_destination="$completion_dir/${completion_destination##*/}"
      validate_absolute_path "$completion_dir" 'completion directory'
      completion_alias_omt="$completion_dir/omt"
      completion_alias_legacy="$completion_dir/openrouter-model-tracker"
      completion_marker=$(completion_marker_path "$completion_destination")
      if test -f "$completion_destination"; then
        valid_completion_marker "$completion_marker" "$completion_destination" "$completion_destination" "$completion_destination" || fail "refusing to remove unmanaged or modified completion; preserved $completion_destination and $completion_marker"
        for completion_alias in "$completion_alias_omt" "$completion_alias_legacy"; do
          completion_alias_marker=$(completion_marker_path "$completion_alias")
          test -L "$completion_alias" || fail "refusing to remove unmanaged completion alias: $completion_alias"
          test "$(readlink "$completion_alias")" = "$(basename "$completion_destination")" || fail "refusing to remove mismatched completion alias: $completion_alias"
          valid_completion_marker "$completion_alias_marker" "$completion_alias" "$(basename "$completion_destination")" "$completion_destination" || fail "refusing to remove unmanaged or modified completion alias: $completion_alias"
        done
        completion_managed=yes
      elif path_exists "$completion_marker"; then
        fail "refusing to remove stale completion ownership marker: $completion_marker"
      else
        printf '%s\n' "WARN: no managed Bash completion at $completion_destination; preserving absent or unmanaged completion"
      fi
    fi
    binary_managed=no
    if path_exists "$destination" || path_exists "$marker"; then
      test ! -d "$destination" || fail "refusing to remove directory: $destination"
      test ! -L "$destination" || fail "refusing to remove symlink: $destination"
      if ! path_exists "$marker"; then
        printf 'WARN: no valid ownership marker at %s; preserving unmanaged destination\n' "$destination"
      else
        valid_marker "$marker" "$destination" "$destination" || fail "refusing to remove unmanaged or invalid installation; preserved $destination and $marker"
        binary_managed=yes
      fi
    fi
    if test "$binary_managed" = yes; then
      removal_binary=$(mktemp "$destination_dir/.${destination##*/}.remove.XXXXXX")
      removal_marker=$(mktemp "$destination_dir/.${destination##*/}.remove-marker.XXXXXX")
      rm -f "$removal_binary" "$removal_marker"
    fi
    unstaged_binary=no; unstaged_marker=no; unstaged_alias=no; unstaged_completion=no; unstaged_completion_marker=no; unstaged_completion_alias=no; unstaged_completion_alias_marker=no; unstaged_completion_legacy=no; unstaged_completion_legacy_marker=no
    transaction_kind=uninstall; transaction_active=yes; revalidate_paths
    if test -n "$alias" && test -L "$alias"; then
      alias_target=$(readlink "$alias") || fail "cannot read alias symlink: $alias"
      if test "$(canonicalize_target "$alias_target" "$alias")" = "$destination"; then managed_alias=yes; else managed_alias=no; fi
    else
      managed_alias=no
    fi
    if test "${completion_managed:-no}" = yes; then
      removal_completion=$(mktemp "$completion_dir/.${completion_destination##*/}.remove.XXXXXX"); rm -f "$removal_completion"
      removal_completion_marker=$(mktemp "$completion_dir/.${completion_destination##*/}.remove-marker.XXXXXX"); rm -f "$removal_completion_marker"
      removal_completion_alias=$(mktemp "$completion_dir/.omt.remove.XXXXXX"); rm -f "$removal_completion_alias"
      removal_completion_alias_marker=$(mktemp "$completion_dir/.omt.remove-marker.XXXXXX"); rm -f "$removal_completion_alias_marker"
      removal_completion_legacy=$(mktemp "$completion_dir/.openrouter-model-tracker.remove.XXXXXX"); rm -f "$removal_completion_legacy"
      removal_completion_legacy_marker=$(mktemp "$completion_dir/.openrouter-model-tracker.remove-marker.XXXXXX"); rm -f "$removal_completion_legacy_marker"
    fi
    if test "$managed_alias" = yes; then removal_alias=$(mktemp "$destination_dir/.${alias##*/}.remove.XXXXXX"); rm -f "$removal_alias"; fi
    if test "$binary_managed" = yes; then
      unstaged_binary=yes; if ! mv "$destination" "$removal_binary"; then fail "cannot stage managed binary removal; preserved $destination and $marker"; fi; pause_after_move uninstall-stage-binary
      unstaged_marker=yes; if ! mv "$marker" "$removal_marker"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail "cannot stage ownership marker removal; previous installation restored"; fi; pause_after_move uninstall-stage-marker
    fi
    if test "$managed_alias" = yes && test "$binary_managed" = yes; then unstaged_alias=yes; if ! mv "$alias" "$removal_alias"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage managed alias removal; previous installation restored'; fi; pause_after_move uninstall-stage-alias; fi
    if test "${completion_managed:-no}" = yes; then
      unstaged_completion=yes; if ! mv "$completion_destination" "$removal_completion"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage managed completion removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion
      unstaged_completion_marker=yes; if ! mv "$completion_marker" "$removal_completion_marker"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage completion marker removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion-marker
      unstaged_completion_alias=yes; if ! mv "$completion_alias_omt" "$removal_completion_alias"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage completion alias removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion-alias
      unstaged_completion_alias_marker=yes; if ! mv "$(completion_marker_path "$completion_alias_omt")" "$removal_completion_alias_marker"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage completion alias marker removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion-alias-marker
      unstaged_completion_legacy=yes; if ! mv "$completion_alias_legacy" "$removal_completion_legacy"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage legacy completion alias removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion-legacy
      unstaged_completion_legacy_marker=yes; if ! mv "$(completion_marker_path "$completion_alias_legacy")" "$removal_completion_legacy_marker"; then rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail 'cannot stage legacy completion marker removal; previous installation restored'; fi; pause_after_move uninstall-stage-completion-legacy-marker
    fi
    revalidate_paths
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = uninstall-after-staging; then rollback_uninstall; fail 'injected uninstall failure; previous installation restored'; fi
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = uninstall-before-delete; then rollback_uninstall; fail 'injected staged-delete failure; previous installation restored'; fi
    if test -n "$alias"; then
      if test -L "$alias"; then
        alias_target=$(readlink "$alias") || fail "cannot read alias symlink: $alias"
        case "$alias_target" in
          "$destination"|openrouter) rm -f "$alias" || { rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail "cannot remove managed alias: $alias"; } ;;
          *) is_homebrew_openrouter_alias "$alias" "$alias_target" "$destination_dir" && printf '%s\n' "WARN: preserving Homebrew alias $alias -> $alias_target" || printf '%s\n' "WARN: preserving unmanaged or mismatched alias $alias -> $alias_target" ;;
        esac
      elif test -e "$alias"; then
        printf '%s\n' "WARN: preserving unmanaged alias $alias"
      fi
    fi
    if test "${OPENROUTER_INSTALL_FAIL_STEP:-}" = uninstall-before-final-remove; then sleep 5; fi
    for removal_file in "${removal_binary:-}" "${removal_marker:-}" "${removal_alias:-}" "${removal_completion:-}" "${removal_completion_marker:-}" "${removal_completion_alias:-}" "${removal_completion_alias_marker:-}" "${removal_completion_legacy:-}" "${removal_completion_legacy_marker:-}"; do
      test -z "$removal_file" || { rm -f "$removal_file" || { rollback_uninstall || fail 'rollback failed; recovery evidence retained'; fail "cannot finalize uninstall; preserved recovery evidence at $removal_file"; }; }
    done
    transaction_active=no
    printf '%s\n' "PASS: removed managed installation $destination and ownership marker"
    ;;
  --help|-h)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac
