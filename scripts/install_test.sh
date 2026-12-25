#!/usr/bin/env bash
set -euo pipefail

ROOT=$(unset CDPATH; cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
TEST_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/openrouter-install-test.XXXXXX")
trap 'rm -rf "$TEST_ROOT"' EXIT
PREFIX="$TEST_ROOT/prefix with spaces"
BINDIR="$PREFIX/custom bin"
OUTSIDE="$TEST_ROOT/outside"
COMPLETIONDIR="$PREFIX/share/bash-completion/completions"
VERSION=9.9.9
INSTALLER="$ROOT/scripts/install.sh"
BUILD_ARTIFACT="$ROOT/bin/openrouter"
GO_BIN=${GO:-go}

sha256() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1"; else sha256sum "$1"; fi
}

if test -e "$BUILD_ARTIFACT"; then
  artifact_before=$(sha256 "$BUILD_ARTIFACT")
  artifact_existed=yes
else
  artifact_before=
  artifact_existed=no
fi

test_failure() {
  expected_status=$1
  shift
  set +e
  "$@"
  status=$?
  set -e
  test "$status" -eq "$expected_status" || { printf 'unexpected exit status: got %s, expected %s\n' "$status" "$expected_status" >&2; exit 1; }
}

wait_for_path() {
  path=$1
  for attempt in $(seq 1 500); do
    test -e "$path" && return 0
    test -L "$path" && return 0
    kill -0 "$2" 2>/dev/null || return 1
    read -r -t 0.01 _ </dev/null || true
  done
  printf '%s\n' "timed out waiting for $path" >&2
  return 1
}

make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION" TARGET=./cmd/openrouter
test -x "$BINDIR/openrouter"
test -L "$BINDIR/omt"
CANONICAL_BINDIR=$(cd -P "$BINDIR" && pwd -P)
CANONICAL_COMPLETIONDIR=$(cd -P "$COMPLETIONDIR" && pwd -P)
test "$(readlink "$BINDIR/omt")" = "$CANONICAL_BINDIR/openrouter"
test "$(stat -c '%a' "$BINDIR/openrouter" 2>/dev/null || stat -f '%Lp' "$BINDIR/openrouter")" = 755
test "$("$BINDIR/openrouter" --version)" = "openrouter version $VERSION"
MARKER="$CANONICAL_BINDIR/openrouter.openrouter-owner"
test -f "$MARKER"
test "$(stat -c '%a' "$MARKER" 2>/dev/null || stat -f '%Lp' "$MARKER")" = 600
test "$(sed -n '1p' "$MARKER")" = openrouter-installer-marker-v1
test "$(sed -n '2p' "$MARKER")" = identifier=openrouter-model-tracker
test "$(sed -n '3p' "$MARKER")" = "destination=$CANONICAL_BINDIR/openrouter"
test "$(sed -n '4p' "$MARKER")" = "version=$VERSION"
COMPLETION="$COMPLETIONDIR/openrouter"
test -s "$COMPLETION"
VERIFY_PREFIX="$TEST_ROOT/verify-prefix"
VERIFY_BINDIR="$VERIFY_PREFIX/bin/"
VERIFY_COMPLETIONDIR="$VERIFY_PREFIX/share/bash-completion/completions/"
make -C "$ROOT" verify-install GO="$GO_BIN" PREFIX="$VERIFY_PREFIX" BINDIR="$VERIFY_BINDIR" COMPLETIONDIR="$VERIFY_COMPLETIONDIR" VERSION="$VERSION"
for completion_name in omt openrouter-model-tracker; do
  test -L "$COMPLETIONDIR/$completion_name"
  test "$(readlink "$COMPLETIONDIR/$completion_name")" = openrouter
  test -f "$COMPLETIONDIR/$completion_name.openrouter-owner"
done
grep -Eq 'complete( -o default)? -F __start_openrouter openrouter$' "$COMPLETION"
grep -Eq 'complete( -o default)? -F __start_openrouter omt$' "$COMPLETION"
grep -Eq 'complete( -o default)? -F __start_openrouter openrouter-model-tracker$' "$COMPLETION"
completion_before=$(sha256 "$COMPLETION")
cp "$COMPLETION" "$TEST_ROOT/completion-original"
COMPLETION_ONLY_ROOT="$TEST_ROOT/completion-only"
mkdir -p "$COMPLETION_ONLY_ROOT/bin" "$COMPLETION_ONLY_ROOT/completions"
"$INSTALLER" install "$BINDIR/openrouter" "$COMPLETION_ONLY_ROOT/bin/openrouter" "$VERSION" '' "$COMPLETION" "$COMPLETION_ONLY_ROOT/completions/openrouter"
rm -f "$COMPLETION_ONLY_ROOT/bin/openrouter" "$COMPLETION_ONLY_ROOT/bin/openrouter.openrouter-owner"
"$INSTALLER" uninstall "$COMPLETION_ONLY_ROOT/bin/openrouter" '' "$COMPLETION_ONLY_ROOT/completions/openrouter"
test ! -e "$COMPLETION_ONLY_ROOT/completions/openrouter"
test ! -e "$COMPLETION_ONLY_ROOT/completions/omt"
test ! -e "$COMPLETION_ONLY_ROOT/completions/openrouter-model-tracker"
HOMEBREW_CELLAR_BIN="$PREFIX/Cellar/openrouter/1.14.49/bin"
mkdir -p "$HOMEBREW_CELLAR_BIN"
cp "$BINDIR/openrouter" "$HOMEBREW_CELLAR_BIN/omt"
chmod 0755 "$HOMEBREW_CELLAR_BIN/omt"
rm -f "$BINDIR/omt"
ln -s ../Cellar/openrouter/1.14.49/bin/omt "$BINDIR/omt"
make -C "$ROOT" upgrade GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test -L "$BINDIR/omt"
test "$(readlink "$BINDIR/omt")" = "$CANONICAL_BINDIR/openrouter"
test "$("$BINDIR/omt" --version)" = "openrouter version $VERSION"
ABSOLUTE_PREFIX="$TEST_ROOT/absolute-homebrew"
ABSOLUTE_BINDIR="$ABSOLUTE_PREFIX/bin"
make -C "$ROOT" install GO="$GO_BIN" PREFIX="$ABSOLUTE_PREFIX" BINDIR="$ABSOLUTE_BINDIR" VERSION="$VERSION"
ABSOLUTE_CELLAR_BIN="$ABSOLUTE_PREFIX/Cellar/openrouter/1.14.49/bin"
mkdir -p "$ABSOLUTE_CELLAR_BIN"
cp "$ABSOLUTE_BINDIR/openrouter" "$ABSOLUTE_CELLAR_BIN/omt"
chmod 0755 "$ABSOLUTE_CELLAR_BIN/omt"
rm -f "$ABSOLUTE_BINDIR/omt"
ln -s "$ABSOLUTE_CELLAR_BIN/omt" "$ABSOLUTE_BINDIR/omt"
make -C "$ROOT" upgrade GO="$GO_BIN" PREFIX="$ABSOLUTE_PREFIX" BINDIR="$ABSOLUTE_BINDIR" VERSION="$VERSION"
test -L "$ABSOLUTE_BINDIR/omt"
CANONICAL_ABSOLUTE_BINDIR=$(cd -P "$ABSOLUTE_BINDIR" && pwd -P)
test "$(readlink "$ABSOLUTE_BINDIR/omt")" = "$CANONICAL_ABSOLUTE_BINDIR/openrouter"
test "$("$ABSOLUTE_BINDIR/omt" --version)" = "openrouter version $VERSION"
printf '%s\n' unmanaged > "$BINDIR/omt-unmanaged"
mv "$BINDIR/omt-unmanaged" "$BINDIR/omt"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test "$(cat "$BINDIR/omt")" = unmanaged
rm -f "$BINDIR/omt"
ln -s "$BINDIR/openrouter" "$BINDIR/omt"

test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" relative/openrouter "$VERSION"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "" "$VERSION"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX=relative-prefix BINDIR="$BINDIR" VERSION="$VERSION"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX= BINDIR="$BINDIR" VERSION="$VERSION"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR=relative-bin VERSION="$VERSION"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR= VERSION="$VERSION"

OVERLAP_COMPLETIONDIR="$BINDIR"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" COMPLETIONDIR="$OVERLAP_COMPLETIONDIR" VERSION="$VERSION"

LOCK_INIT_TARGET="$TEST_ROOT/lock-init-target"
mkdir -p "$LOCK_INIT_TARGET"
test_failure 1 env OPENROUTER_INSTALL_FAIL_STEP=lock-init "$INSTALLER" install "$BINDIR/openrouter" "$LOCK_INIT_TARGET/openrouter" "$VERSION"
test ! -e "$LOCK_INIT_TARGET/.openrouter-install.lock"

SIGNAL_TARGET="$TEST_ROOT/signal-target"
SIGNAL_COMPLETIONDIR="$TEST_ROOT/signal-completions"
mkdir -p "$SIGNAL_TARGET" "$SIGNAL_COMPLETIONDIR"
OPENROUTER_INSTALL_FAIL_STEP=pause-before-stage "$INSTALLER" install "$BINDIR/openrouter" "$SIGNAL_TARGET/openrouter" "$VERSION" "$SIGNAL_TARGET/omt" "$COMPLETION" "$SIGNAL_COMPLETIONDIR/openrouter" &
signal_pid=$!
wait_for_path "$SIGNAL_TARGET/.openrouter-install.lock/owner" "$signal_pid"
kill -TERM "$signal_pid"
wait "$signal_pid" || signal_status=$?
test "${signal_status:-0}" -eq 143
test ! -e "$SIGNAL_TARGET/openrouter"
test ! -e "$SIGNAL_TARGET/openrouter.openrouter-owner"
test ! -e "$SIGNAL_COMPLETIONDIR/openrouter"
test ! -e "$SIGNAL_COMPLETIONDIR/openrouter.openrouter-owner"

for default_shape in usr/local opt/homebrew; do
  default_root="$TEST_ROOT/$default_shape"
  mkdir -p "$default_root/bin"
  "$INSTALLER" install "$BINDIR/openrouter" "$default_root/bin/openrouter" "$VERSION" "$default_root/bin/omt"
  test -x "$default_root/bin/openrouter"
  test -L "$default_root/bin/omt"
  "$INSTALLER" uninstall "$default_root/bin/openrouter" "$default_root/bin/omt"
  test ! -e "$default_root/bin/openrouter"
done

MISSING_UNINSTALL_PARENT="$TEST_ROOT/missing-uninstall-parent/bin"
test_failure 0 "$INSTALLER" uninstall "$MISSING_UNINSTALL_PARENT/openrouter"
test ! -e "$TEST_ROOT/missing-uninstall-parent"

MOVE_SIGNAL_TARGET="$TEST_ROOT/move-signal-target"
mkdir -p "$MOVE_SIGNAL_TARGET"
OPENROUTER_INSTALL_PAUSE_AFTER_MOVE=install-destination "$INSTALLER" install "$BINDIR/openrouter" "$MOVE_SIGNAL_TARGET/openrouter" "$VERSION" "$MOVE_SIGNAL_TARGET/omt" &
move_signal_pid=$!
wait_for_path "$MOVE_SIGNAL_TARGET/openrouter" "$move_signal_pid"
kill -TERM "$move_signal_pid"
wait "$move_signal_pid" || move_signal_status=$?
test "${move_signal_status:-0}" -eq 143
test ! -e "$MOVE_SIGNAL_TARGET/openrouter"
test ! -e "$MOVE_SIGNAL_TARGET/openrouter.openrouter-owner"

STAGE_SIGNAL_TARGET="$TEST_ROOT/stage-signal-target"
mkdir -p "$STAGE_SIGNAL_TARGET"
"$INSTALLER" install "$BINDIR/openrouter" "$STAGE_SIGNAL_TARGET/openrouter" "$VERSION" "$STAGE_SIGNAL_TARGET/omt"
stage_before=$(sha256 "$STAGE_SIGNAL_TARGET/openrouter")
OPENROUTER_INSTALL_PAUSE_AFTER_MOVE=install-stage-binary "$INSTALLER" install "$BINDIR/openrouter" "$STAGE_SIGNAL_TARGET/openrouter" "$VERSION" "$STAGE_SIGNAL_TARGET/omt" &
stage_signal_pid=$!
wait_for_path "$STAGE_SIGNAL_TARGET/.openrouter-install.lock/owner" "$stage_signal_pid"
kill -TERM "$stage_signal_pid"
wait "$stage_signal_pid" || stage_signal_status=$?
test "${stage_signal_status:-0}" -eq 143
test "$(sha256 "$STAGE_SIGNAL_TARGET/openrouter")" = "$stage_before"

FINAL_REMOVE_SIGNAL_TARGET="$TEST_ROOT/final-remove-signal-target"
mkdir -p "$FINAL_REMOVE_SIGNAL_TARGET"
"$INSTALLER" install "$BINDIR/openrouter" "$FINAL_REMOVE_SIGNAL_TARGET/openrouter" "$VERSION" "$FINAL_REMOVE_SIGNAL_TARGET/omt"
final_before=$(sha256 "$FINAL_REMOVE_SIGNAL_TARGET/openrouter")
OPENROUTER_INSTALL_FAIL_STEP=uninstall-before-final-remove "$INSTALLER" uninstall "$FINAL_REMOVE_SIGNAL_TARGET/openrouter" "$FINAL_REMOVE_SIGNAL_TARGET/omt" &
final_signal_pid=$!
wait_for_path "$FINAL_REMOVE_SIGNAL_TARGET/.openrouter-install.lock/owner" "$final_signal_pid"
kill -TERM "$final_signal_pid"
wait "$final_signal_pid" || final_signal_status=$?
test "${final_signal_status:-0}" -eq 143
test "$(sha256 "$FINAL_REMOVE_SIGNAL_TARGET/openrouter")" = "$final_before"
test -f "$FINAL_REMOVE_SIGNAL_TARGET/openrouter.openrouter-owner"

DANGLING_DIR="$TEST_ROOT/dangling-marker"
mkdir -p "$DANGLING_DIR"
ln -s missing-target "$DANGLING_DIR/openrouter.openrouter-owner"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "$DANGLING_DIR/openrouter" "$VERSION"
test -L "$DANGLING_DIR/openrouter.openrouter-owner"
test ! -e "$DANGLING_DIR/openrouter"
test "$("$BINDIR/openrouter" version)" = "openrouter $VERSION"
"$BINDIR/openrouter" --help >/dev/null

make -C "$ROOT" upgrade GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
make -C "$ROOT" reinstall GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test "$("$BINDIR/openrouter" --version)" = "openrouter version $VERSION"
test -f "$MARKER"
test "$("$BINDIR/omt" --version)" = "openrouter version $VERSION"
test "$("$BINDIR/omt" version)" = "openrouter $VERSION"
"$BINDIR/omt" --help >/dev/null

binary_before_transaction=$(sha256 "$BINDIR/openrouter")
completion_before_transaction=$(sha256 "$COMPLETION")
test_failure 1 env OPENROUTER_INSTALL_FAIL_STEP=install-after-staging "$INSTALLER" install "$BINDIR/openrouter" "$BINDIR/openrouter" "$VERSION" "$BINDIR/omt" "$TEST_ROOT/completion-original" "$COMPLETION"
test "$(sha256 "$BINDIR/openrouter")" = "$binary_before_transaction"
test "$(sha256 "$COMPLETION")" = "$completion_before_transaction"
test -L "$BINDIR/omt" && test "$(readlink "$BINDIR/omt")" = "$CANONICAL_BINDIR/openrouter"
test -L "$COMPLETIONDIR/omt" && test "$(readlink "$COMPLETIONDIR/omt")" = openrouter
test_failure 1 env OPENROUTER_INSTALL_FAIL_STEP=uninstall-after-staging "$INSTALLER" uninstall "$BINDIR/openrouter" "$BINDIR/omt" "$COMPLETION"
test "$(sha256 "$BINDIR/openrouter")" = "$binary_before_transaction"
test "$(sha256 "$COMPLETION")" = "$completion_before_transaction"
test -L "$BINDIR/omt" && test -L "$COMPLETIONDIR/omt"

printf '%s\n' modified > "$COMPLETION"
test_failure 2 make -C "$ROOT" upgrade GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test "$(cat "$COMPLETION")" = modified
cp "$TEST_ROOT/completion-original" "$COMPLETION"

UNMANAGED_COMPLETIONDIR="$TEST_ROOT/unmanaged-completions"
mkdir -p "$UNMANAGED_COMPLETIONDIR"
printf '%s\n' unmanaged > "$UNMANAGED_COMPLETIONDIR/openrouter"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" COMPLETIONDIR="$UNMANAGED_COMPLETIONDIR" VERSION="$VERSION"
test "$(cat "$UNMANAGED_COMPLETIONDIR/openrouter")" = unmanaged

canonical_before_mismatched_alias=$(sha256 "$BINDIR/openrouter")
marker_before_mismatched_alias=$(sha256 "$MARKER")
mkdir -p "$OUTSIDE"
printf '%s\n' outside-preserved > "$OUTSIDE/mismatched-alias-sentinel"
ln -sf "$OUTSIDE/stale-openrouter" "$BINDIR/omt"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test -L "$BINDIR/omt"
test "$(readlink "$BINDIR/omt")" = "$OUTSIDE/stale-openrouter"
test "$(sha256 "$BINDIR/openrouter")" = "$canonical_before_mismatched_alias"
test "$(sha256 "$MARKER")" = "$marker_before_mismatched_alias"
test "$(cat "$OUTSIDE/mismatched-alias-sentinel")" = outside-preserved
test ! -e "$OUTSIDE/stale-openrouter"
rm -f "$BINDIR/omt"
ln -s "$BINDIR/openrouter" "$BINDIR/omt"
rm -f "$BINDIR/omt"
ln -s missing-target "$BINDIR/omt"
test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR" VERSION="$VERSION"
test ! -e "$BINDIR/omt" || test -L "$BINDIR/omt"
rm -f "$BINDIR/omt"
ln -s "$BINDIR/openrouter" "$BINDIR/omt"

printf '%s\n' unmarked > "$BINDIR/unmarked"
test_failure 0 "$INSTALLER" uninstall "$BINDIR/unmarked"
test -f "$BINDIR/unmarked"
cp "$MARKER" "$TEST_ROOT/marker-before-mismatch"
printf '%s\n' openrouter-installer-marker-v1 identifier=openrouter-model-tracker "destination=$BINDIR/other" "version=$VERSION" > "$MARKER"
chmod 600 "$MARKER"
cp "$MARKER" "$TEST_ROOT/marker-mismatch"
test_failure 1 "$INSTALLER" uninstall "$BINDIR/openrouter"
cmp -s "$TEST_ROOT/marker-mismatch" "$MARKER"
cp "$TEST_ROOT/marker-before-mismatch" "$MARKER"

binary_before_marker_version=$(sha256 "$BINDIR/openrouter")
printf '%s\n' openrouter-installer-marker-v1 identifier=openrouter-model-tracker "destination=$BINDIR/openrouter" 'version=1.0.0' > "$MARKER"
chmod 600 "$MARKER"
test_failure 1 "$INSTALLER" uninstall "$BINDIR/openrouter"
test "$(sha256 "$BINDIR/openrouter")" = "$binary_before_marker_version"
test -f "$MARKER"
cp "$TEST_ROOT/marker-before-mismatch" "$MARKER"

printf '%s\n' openrouter-installer-marker-v1 identifier=openrouter-model-tracker "destination=$BINDIR/openrouter" > "$MARKER"
chmod 600 "$MARKER"
test_failure 1 "$INSTALLER" uninstall "$BINDIR/openrouter"
test "$(sha256 "$BINDIR/openrouter")" = "$binary_before_marker_version"
test -f "$MARKER"
cp "$TEST_ROOT/marker-before-mismatch" "$MARKER"

binary_before=$(sha256 "$BINDIR/openrouter")
marker_before=$(sha256 "$MARKER")
test_failure 1 "$INSTALLER" install "$TEST_ROOT/missing" "$BINDIR/openrouter" "$VERSION"
test "$(sha256 "$BINDIR/openrouter")" = "$binary_before"
test "$(sha256 "$MARKER")" = "$marker_before"

mkdir -p "$OUTSIDE"
printf '%s\n' outside > "$OUTSIDE/marker"
ln -s "$OUTSIDE" "$PREFIX/escape"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "$PREFIX/escape/openrouter" "$VERSION"
test -f "$OUTSIDE/marker"
test ! -e "$OUTSIDE/openrouter"

ln -s "$BINDIR/openrouter" "$BINDIR/install-link"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "$BINDIR/install-link" "$VERSION"
test_failure 1 "$INSTALLER" uninstall "$BINDIR/install-link"
test -L "$BINDIR/install-link"

printf '%s\n' '#!/bin/sh' 'printf "%s\\n" "openrouter version 1.0.0"' > "$TEST_ROOT/wrong"
chmod 0755 "$TEST_ROOT/wrong"
printf '%s\n' existing > "$BINDIR/wrong"
test_failure 1 "$INSTALLER" install "$TEST_ROOT/wrong" "$BINDIR/wrong" "$VERSION"
test "$(cat "$BINDIR/wrong")" = existing
test ! -e "$BINDIR/wrong.tmp"

cat > "$TEST_ROOT/invalid-source-preserve" <<'EOF'
#!/bin/sh
case "$1" in
  --version) printf '%s\n' 'openrouter version 1.0.0' ;;
  version) printf '%s\n' 'openrouter 1.0.0' ;;
  --help) exit 0 ;;
  *) exit 0 ;;
esac
EOF
chmod 0755 "$TEST_ROOT/invalid-source-preserve"
printf '%s\n' preserved > "$BINDIR/invalid-source-preserve"
test_failure 1 "$INSTALLER" install "$TEST_ROOT/invalid-source-preserve" "$BINDIR/invalid-source-preserve" "$VERSION"
test "$(cat "$BINDIR/invalid-source-preserve")" = preserved

printf '%s\n' '#!/bin/sh' > "$TEST_ROOT/non-executable"
test_failure 1 "$INSTALLER" install "$TEST_ROOT/non-executable" "$BINDIR/non-executable" "$VERSION"
test_failure 1 "$INSTALLER" install "$TEST_ROOT/missing" "$BINDIR/missing" "$VERSION"
mkdir -p "$BINDIR/directory"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "$BINDIR/directory" "$VERSION"
test_failure 2 "$INSTALLER" install "$BINDIR/openrouter" "$BINDIR/invalid"

PERMISSION_TARGET="$TEST_ROOT/no-write"
mkdir -p "$PERMISSION_TARGET"
chmod 0555 "$PERMISSION_TARGET"
test_failure 1 "$INSTALLER" install "$BINDIR/openrouter" "$PERMISSION_TARGET/openrouter" "$VERSION"
chmod 0755 "$PERMISSION_TARGET"
test ! -e "$PERMISSION_TARGET/openrouter"

UNINSTALL_PARENT="$TEST_ROOT/uninstall-parent"
mkdir -p "$OUTSIDE/uninstall"
printf '%s\n' protected > "$OUTSIDE/uninstall/marker"
ln -s "$OUTSIDE/uninstall" "$UNINSTALL_PARENT"
test_failure 1 "$INSTALLER" uninstall "$UNINSTALL_PARENT/openrouter"
test -f "$OUTSIDE/uninstall/marker"
test ! -e "$OUTSIDE/uninstall/openrouter"

PREFIX_ONLY="$TEST_ROOT/prefix-only"
EXPLICIT_BINDIR="$TEST_ROOT/explicit bin"
make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX_ONLY" BINDIR="$EXPLICIT_BINDIR" VERSION="$VERSION"
test -x "$EXPLICIT_BINDIR/openrouter"
test ! -e "$PREFIX_ONLY/bin/openrouter"

MISMATCH_PREFIX="$TEST_ROOT/mismatch-prefix"
MISMATCH_BINDIR="$MISMATCH_PREFIX/bin"
make -C "$ROOT" install GO="$GO_BIN" PREFIX="$MISMATCH_PREFIX" BINDIR="$MISMATCH_BINDIR" VERSION="$VERSION"
ln -sf "$TEST_ROOT/foreign-openrouter" "$MISMATCH_BINDIR/omt"
make -C "$ROOT" uninstall GO="$GO_BIN" PREFIX="$MISMATCH_PREFIX" BINDIR="$MISMATCH_BINDIR"
test ! -e "$MISMATCH_BINDIR/openrouter"
test "$(readlink "$MISMATCH_BINDIR/omt")" = "$TEST_ROOT/foreign-openrouter"

CONCURRENT_TARGET="$TEST_ROOT/concurrent-target"
mkdir -p "$CONCURRENT_TARGET"
BASE_BINARY="$BINDIR/openrouter"
BASE_BINARY_QUOTED=$(printf '%q' "$BASE_BINARY")
mkdir "$CONCURRENT_TARGET/.openrouter-install.lock"
test_failure 1 env OPENROUTER_INSTALL_LOCK_TIMEOUT_SECONDS=0 "$INSTALLER" install "$BASE_BINARY" "$CONCURRENT_TARGET/openrouter" "$VERSION"
rmdir "$CONCURRENT_TARGET/.openrouter-install.lock"
pids=()
for i in $(seq 1 48); do
  concurrent_version="9.9.$i"
  concurrent_source="$TEST_ROOT/source-$i"
  # The generated wrapper intentionally contains an expanded test version.
  # shellcheck disable=SC2016
  printf '%s\n' '#!/usr/bin/env bash' 'case "${1:-}" in' "  --version) printf '%s\\n' \"openrouter version $concurrent_version\" ;;" "  version) printf '%s\\n' \"openrouter $concurrent_version\" ;;" '  --help) exit 0 ;;' "  *) exec $BASE_BINARY_QUOTED \"\$@\" ;;" 'esac' > "$concurrent_source"
  chmod 0755 "$concurrent_source"
  "$INSTALLER" install "$concurrent_source" "$CONCURRENT_TARGET/openrouter" "$concurrent_version" "$CONCURRENT_TARGET/omt" &
  pids+=("$!")
done
for pid in "${pids[@]}"; do
  wait "$pid"
done
test -x "$CONCURRENT_TARGET/openrouter"
final_concurrent_version=$("$CONCURRENT_TARGET/openrouter" --version)
case "$final_concurrent_version" in
  'openrouter version 9.9.'[1-9]|'openrouter version 9.9.'[1-4][0-9]) ;;
  *) printf '%s\n' "unexpected concurrent final version: $final_concurrent_version" >&2; exit 1 ;;
esac
final_short_version=$("$CONCURRENT_TARGET/openrouter" version)
case "$final_short_version" in
  'openrouter 9.9.'[1-9]|'openrouter 9.9.'[1-4][0-9]) ;;
  *) printf '%s\n' "unexpected concurrent short version: $final_short_version" >&2; exit 1 ;;
esac
"$CONCURRENT_TARGET/openrouter" --help >/dev/null
test -f "$CONCURRENT_TARGET/openrouter.openrouter-owner"
test -L "$CONCURRENT_TARGET/omt"
CANONICAL_CONCURRENT_TARGET=$(cd -P "$CONCURRENT_TARGET" && pwd -P)
test "$(readlink "$CONCURRENT_TARGET/omt")" = "$CANONICAL_CONCURRENT_TARGET/openrouter"
test "$("$CONCURRENT_TARGET/omt" --version)" = "$final_concurrent_version"
test "$("$CONCURRENT_TARGET/omt" version)" = "$final_short_version"

LOCK_TARGET="$TEST_ROOT/lock-replacement"
mkdir -p "$LOCK_TARGET"
mkdir "$LOCK_TARGET/.openrouter-install.lock"
printf '%s\n' foreign-owner > "$LOCK_TARGET/.openrouter-install.lock/owner"
test_failure 1 env OPENROUTER_INSTALL_LOCK_TIMEOUT_SECONDS=0 "$INSTALLER" install "$BINDIR/openrouter" "$LOCK_TARGET/openrouter" "$VERSION"
test "$(cat "$LOCK_TARGET/.openrouter-install.lock/owner")" = foreign-owner
rm -rf "$LOCK_TARGET/.openrouter-install.lock"

test_failure 2 make -C "$ROOT" install GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$PREFIX/escape/bin" VERSION="$VERSION"
test -f "$OUTSIDE/marker"
test ! -e "$OUTSIDE/bin/openrouter"

rm -f "$COMPLETIONDIR/omt"
ln -s missing-completion "$COMPLETIONDIR/omt"
test_failure 2 make -C "$ROOT" uninstall GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR"
test ! -e "$COMPLETIONDIR/omt" || test -L "$COMPLETIONDIR/omt"
rm -f "$COMPLETIONDIR/omt"
ln -s openrouter "$COMPLETIONDIR/omt"

make -C "$ROOT" uninstall GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR"
test ! -e "$BINDIR/openrouter"
test ! -e "$BINDIR/omt"
test ! -e "$COMPLETIONDIR/openrouter"
test ! -e "$COMPLETIONDIR/omt"
test ! -e "$COMPLETIONDIR/openrouter-model-tracker"
make -C "$ROOT" uninstall GO="$GO_BIN" PREFIX="$PREFIX" BINDIR="$BINDIR"
test ! -e "$BINDIR/openrouter"

if test "$artifact_existed" = yes; then
  test "$(sha256 "$BUILD_ARTIFACT")" = "$artifact_before"
else
  test ! -e "$BUILD_ARTIFACT"
fi
printf '%s\n' 'install smoke: Makefile install/upgrade/reinstall, symlink rejection, validation, precedence, spaces, TARGET, preservation, and idempotent uninstall passed'
