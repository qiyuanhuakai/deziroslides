#!/usr/bin/env bash
# Run in a clean hosted runner, as its normal (non-root) user.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "$(id -u)" != 0 ]]
arch=$(dpkg --print-architecture)
version=$(node -p 'require("./frontend/package.json").version')
deb="./dist/DeziroSlides-$version-linux-$arch.deb"
[[ "$(dpkg-deb -f "$deb" Architecture)" == "$arch" ]]
[[ "$(dpkg-deb -f "$deb" Version)" == "$version" ]]
sudo apt-get update -qq
sudo apt-get install -y --no-install-recommends "$deb" desktop-file-utils
desktop-file-validate /usr/share/applications/deziroslides.desktop
test -f /usr/share/icons/hicolor/256x256/apps/deziroslides.png
export XDG_DATA_HOME="$RUNNER_TEMP/用户 数据"
runtime="$XDG_DATA_HOME/deziroslides/runtime"
test "$(deziroslides --version)" = "DeziroSlides v$version"
cmp "$runtime/DeziroSlides" "build/linux-$arch/DeziroSlides"
cmp "$runtime/DeziroSlides-NOTICES.txt" THIRD_PARTY_NOTICES.txt
cp examples/traversal.deziro.json "$runtime/user.deziro.json"
deziroslides export "$runtime/user.deziro.json" "$RUNNER_TEMP/installed demo.html"
test -s "$RUNNER_TEMP/installed demo.html"

# Upgrade a stale user runtime. A newer in-app update must survive package reinstall.
printf '0.0.1\n' > "$runtime/.package-version"
printf '#!/bin/sh\necho "DeziroSlides v0.0.1"\n' > "$runtime/DeziroSlides"
test "$(deziroslides --version)" = "DeziroSlides v$version"
cmp "$runtime/DeziroSlides" "build/linux-$arch/DeziroSlides"
printf '0.0.1\n' > "$runtime/.package-version"
printf '#!/bin/sh\necho "DeziroSlides v99.0.0"\n' > "$runtime/DeziroSlides"
sudo dpkg -i "$deb"
test "$(deziroslides --version)" = "DeziroSlides v99.0.0"
test "$(XDG_DATA_HOME=/proc/read-only deziroslides --version)" = "DeziroSlides v$version"
sudo dpkg --purge deziroslides
test ! -e /usr/bin/deziroslides
test ! -e /usr/lib/deziroslides/DeziroSlides
test ! -e /usr/share/applications/deziroslides.desktop
cmp "$runtime/user.deziro.json" examples/traversal.deziro.json
echo "Linux $arch setup, upgrade, export and uninstall passed"
