#!/bin/bash
set -euo pipefail

project_dir=$(cd "$(dirname "$0")/.." && pwd)
app="$project_dir/build/Trama.app"
executables="$app/Contents/MacOS"

swift build --package-path "$project_dir/macos"
swift_bin=$(swift build --package-path "$project_dir/macos" --show-bin-path)
mkdir -p "$executables"
cp "$project_dir/macos/Info.plist" "$app/Contents/Info.plist"
cp "$swift_bin/Trama" "$executables/Trama"
(
    cd "$project_dir/core"
    go build -o "$executables/tramad" ./cmd/tramad
)
printf 'App creata in %s\n' "$app"
