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
mkdir -p "$app/Contents/Resources"
cp "$project_dir/macos/Resources/AppIcon.icns" "$app/Contents/Resources/"
cp -R "$swift_bin/Trama_Trama.bundle" "$app/Contents/Resources/"
(
    cd "$project_dir/core"
    go build -o "$executables/tramad" ./cmd/tramad
)
printf 'Built app at %s\n' "$app"
