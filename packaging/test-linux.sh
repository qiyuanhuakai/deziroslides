#!/usr/bin/env bash
# Run in a clean hosted runner, as its normal (non-root) user.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "$(id -u)" != 0 ]]
arch=$(dpkg --print-architecture)
version=$(node -p 'require("./frontend/package.json").version')
deb="./dist/DeziroSlides-$version-linux-$arch.deb"
[[ "$(dpkg-deb -f "$deb" Architecture)" == "$arch" ]]
[[ "$(dpkg-deb -f "$deb" Version)" == "$version" ]]
node packaging/baseline.mjs "linux-$arch.deb"
sudo apt-get update -qq
sudo apt-get install -y --no-install-recommends "./.tmp/upgrade/DeziroSlides-0.0.2-linux-$arch.deb" desktop-file-utils xvfb xauth dbus-x11 libvulkan1 mesa-vulkan-drivers fonts-noto-cjk
export XDG_DATA_HOME="$RUNNER_TEMP/用户 数据"
runtime="$XDG_DATA_HOME/deziroslides/runtime"
test "$(deziroslides --version)" = "DeziroSlides v0.0.2"
cp examples/traversal.deziro.json "$runtime/user.deziro.json"
deziroslides validate "$runtime/user.deziro.json"
# Same embedded test document as the desktop smoke test, in an isolated
# profile on each hosted runner. Never enable this for an external file.
timeout 150s xvfb-run -a dbus-run-session -- env GTK_A11Y=none WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 node packaging/test-update-start.mjs "build/linux-$arch/DeziroSlides" "$runtime/DeziroSlides"
sudo dpkg -i "$deb"
desktop-file-validate /usr/share/applications/deziroslides.desktop
test -f /usr/share/icons/hicolor/256x256/apps/deziroslides.png
test "$(deziroslides --version)" = "DeziroSlides v$version"
cmp "$runtime/DeziroSlides" "build/linux-$arch/DeziroSlides"
cmp "$runtime/DeziroSlides-NOTICES.txt" THIRD_PARTY_NOTICES.txt
deziroslides migrate "$runtime/user.deziro.json" "$runtime/user-v2.deziro.json"
node -e 'if (require(process.argv[1]).schemaVersion !== "2.0.0") process.exit(1)' "$runtime/user-v2.deziro.json"
deziroslides validate "$runtime/user-v2.deziro.json"
sha256sum "$runtime/user-v2.deziro.json" > "$RUNNER_TEMP/copy.sha256"
deziroslides export "$runtime/user-v2.deziro.json" "$RUNNER_TEMP/installed demo.html"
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
sha256sum -c "$RUNNER_TEMP/copy.sha256"
sudo dpkg -i "$deb"
test "$(XDG_DATA_HOME="$RUNNER_TEMP/fresh" deziroslides --version)" = "DeziroSlides v$version"
sudo dpkg --purge deziroslides
test ! -e /usr/bin/deziroslides
echo "Linux $arch setup, v0.0.2 upgrade, migration, export and removal passed"
