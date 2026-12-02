#!/bin/bash
# Run on an unlocked macOS desktop. The preview build isolates hotkeys and skips update checks.
set -euo pipefail
cd "$(dirname "$0")/.."
testdir=$(mktemp -d "${TMPDIR:-/tmp}/todox-ui-test.XXXXXXXX")
trap 'rm -rf "$testdir"' EXIT
mkdir "$testdir/data"
go build -tags todox_ui_test -ldflags '-X main.buildChannel=preview' -o "$testdir/test-app" ./cmd/todox
export TODOX_UI_TEST_DIR="$testdir/data"
# A regression that opens a modal error dialog must also fail unattended.
LC_ALL=C perl -e 'alarm 120; exec @ARGV or die "$!"' "$testdir/test-app" -data-dir "$TODOX_UI_TEST_DIR"
db="$testdir/data/todox.db"
tasks=$(sqlite3 -readonly "$db" "SELECT count(DISTINCT title) FROM tasks WHERE title GLOB 'ui-smoke-*' AND urgent=1")
sorting=$(sqlite3 -readonly "$db" "SELECT json_extract(value, '$.sort_by_due') FROM settings WHERE key='app'")
if [[ "$tasks" != 20 || "$sorting" != 1 ]]; then
    echo "Expected 20 saved urgent tasks and enabled due-date sorting, got tasks=$tasks sorting=$sorting" >&2
    exit 1
fi
echo "macOS UI regression passed (20 create/save/settings/close cycles)"
