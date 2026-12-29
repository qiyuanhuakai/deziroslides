#!/usr/bin/env bash
# Run in a clean hosted runner, as its normal (non-root) user.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "$(id -u)" != 0 ]]
arch=$(dpkg --print-architecture)
version=$(node -p 'require("./frontend/package.json").version')
deb="./dist/DeziroSlides-$version-linux-$arch.deb"
[[ "$(dpkg-deb -f "$deb" Architecture)" == "$arch" ]]
[[ "$(dpkg-deb -f "$deb" Version)" == "${version/-rc./~rc.}" ]]
prior=$(node packaging/baseline.mjs "linux-$arch.deb")
echo "Checking upgrade from v$prior to v$version"
sudo apt-get update -qq
sudo apt-get install -y --no-install-recommends "./.tmp/upgrade/DeziroSlides-$prior-linux-$arch.deb" desktop-file-utils libglib2.0-bin xvfb xauth dbus-x11 libvulkan1 mesa-vulkan-drivers fonts-noto-cjk
export XDG_DATA_HOME="$RUNNER_TEMP/用户 数据"
runtime="$XDG_DATA_HOME/deziroslides/runtime"
test "$(deziroslides --version)" = "DeziroSlides v$prior"
test "$(dzs --version)" = "DeziroSlides v$prior"
cp examples/traversal.deziro.json "$runtime/user.deziro.json"
dzs validate "$runtime/user.deziro.json"
dzs convert "$runtime/user.deziro.json" "$runtime/prior.dzs" --no-previews
sha256sum "$runtime/prior.dzs" > "$RUNNER_TEMP/prior.sha256"
# Pass the actual installed binary, not the /usr/bin/dzs launcher.
timeout 150s xvfb-run -a dbus-run-session -- env GTK_A11Y=none node packaging/test-update-start.mjs "build/linux-$arch/DeziroSlides" "$runtime/DeziroSlides" "$prior" "$runtime/bin/dzs"
export XDG_CONFIG_HOME="$RUNNER_TEMP/test-configuration"
mkdir -p "$XDG_CONFIG_HOME"
printf '[Default Applications]\napplication/x-deziroslides-template=other.desktop;\n' > "$XDG_CONFIG_HOME/mimeapps.list"
sha256sum "$XDG_CONFIG_HOME/mimeapps.list" > "$RUNNER_TEMP/default.sha256"
sudo dpkg -i "$deb"
desktop-file-validate /usr/share/applications/deziroslides.desktop
for size in 16 20 24 32 40 48 64 96 128 256; do
    test -s "/usr/share/icons/hicolor/${size}x${size}/apps/deziroslides.png"
done
test "$(deziroslides --version)" = "DeziroSlides v$version"
cmp "$runtime/DeziroSlides" "build/linux-$arch/DeziroSlides"
cmp "$runtime/DeziroSlides-NOTICES.txt" THIRD_PARTY_NOTICES.txt
deziroslides validate "$runtime/prior.dzs" --full
sha256sum -c "$RUNNER_TEMP/prior.sha256"
check_types() {
  sha256sum -c "$RUNNER_TEMP/default.sha256"
  for item in dzs:deziroslides dzst:deziroslides-template dzss:deziroslides-scene; do
    ext=${item%:*}
    mime=application/x-${item#*:}
    file="$runtime/我的 演示.$ext"
    if [[ ! -e "$file" ]]; then cp "examples/dzs/minimal.$ext" "$file"; fi
    cmp "$file" "examples/dzs/minimal.$ext"
    test -f "/usr/share/icons/hicolor/256x256/mimetypes/application-x-${item#*:}.png"
    grep -q "$mime;" /usr/share/applications/deziroslides.desktop
    grep -q "$mime;" /usr/share/thumbnailers/deziroslides.thumbnailer
    LC_ALL=C gio info -a standard::content-type "$file" | grep -F "standard::content-type: $mime"
    /usr/lib/deziroslides/DeziroSlides validate "$file" --full
    : > "$file.png"
    /usr/lib/deziroslides/DeziroSlides thumbnail "$file" "$file.png" --size 192
    test -s "$file.png"
  done
}
check_types
grep -Fx 'Exec=deziroslides %f' /usr/share/applications/deziroslides.desktop
timeout 120s xvfb-run -a dbus-run-session -- env GTK_A11Y=none node packaging/test-open.mjs /usr/bin/deziroslides
deziroslides migrate "$runtime/user.deziro.json" "$runtime/user-v2.deziro.json"
node -e 'if (require(process.argv[1]).schemaVersion !== "2.0.0") process.exit(1)' "$runtime/user-v2.deziro.json"
deziroslides validate "$runtime/user-v2.deziro.json"
sha256sum "$runtime/user-v2.deziro.json" > "$RUNNER_TEMP/copy.sha256"
deziroslides export "$runtime/user-v2.deziro.json" "$RUNNER_TEMP/installed demo.html"
test -s "$RUNNER_TEMP/installed demo.html"

# Upgrade a stale user runtime. A newer in-app update must survive package reinstall.
printf '%s\n' "$prior" > "$runtime/.package-version"
printf '#!/bin/sh\necho "DeziroSlides v%s"\n' "$prior" > "$runtime/DeziroSlides"
test "$(deziroslides --version)" = "DeziroSlides v$version"
cmp "$runtime/DeziroSlides" "build/linux-$arch/DeziroSlides"
cmp "$runtime/bin/dzs" "build/linux-$arch/bin/dzs"
test "$(dzs --skill-path)" = "$runtime/bin/resources/skills/deziro-assembly-animator/SKILL.md"
test "$(XDG_DATA_HOME=/proc/read-only dzs --version)" = "DeziroSlides v$version"
printf '%s\n' "$prior" > "$runtime/.package-version"
printf '#!/bin/sh\necho "DeziroSlides v99.0.0"\n' > "$runtime/DeziroSlides"
printf '#!/bin/sh\necho "DeziroSlides v99.0.0"\n' > "$runtime/bin/dzs"
sudo dpkg -i "$deb"
test "$(dzs --version)" = "DeziroSlides v99.0.0"
check_types
test "$(deziroslides --version)" = "DeziroSlides v99.0.0"
test "$(XDG_DATA_HOME=/proc/read-only deziroslides --version)" = "DeziroSlides v$version"
sudo dpkg --purge deziroslides
test ! -e /usr/bin/deziroslides
test ! -e /usr/bin/dzs
test ! -e /usr/lib/deziroslides/DeziroSlides
test ! -e /usr/share/applications/deziroslides.desktop
test ! -e /usr/share/mime/packages/deziroslides.xml
test ! -e /usr/share/thumbnailers/deziroslides.thumbnailer
sha256sum -c "$RUNNER_TEMP/default.sha256"
for ext in dzs dzst dzss; do cmp "examples/dzs/minimal.$ext" "$runtime/我的 演示.$ext"; done
cmp "$runtime/user.deziro.json" examples/traversal.deziro.json
sha256sum -c "$RUNNER_TEMP/copy.sha256"
sudo dpkg -i "$deb"
export XDG_DATA_HOME="$RUNNER_TEMP/fresh"
test "$(dzs --version)" = "DeziroSlides v$version"
test -f "$(dzs --skill-path)"
test "$(deziroslides --version)" = "DeziroSlides v$version"
sudo dpkg --purge deziroslides
test ! -e /usr/bin/deziroslides
test ! -e /usr/bin/dzs
echo "Linux $arch setup, v$prior upgrade, rollback, migration, export and removal passed"
