#!/bin/bash
# Exercise the same Viva views used by both desktop packages.
set -euo pipefail
cd "$(dirname "$0")/.."
go test -count=1 -run 'Test(Workspace|Workbench|TaskCategory|CategorySidebar|SettingsBack|PaintTaskViews|BallAppearance|BallAnimation)' ./cmd/todox
