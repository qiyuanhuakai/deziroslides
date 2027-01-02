#!/usr/bin/env bash
# Package binaries produced by scripts/build.mjs. Run from the repository root.
set -euo pipefail
version=${1:?usage: bash packaging/build.sh VERSION ARCH [windows|linux|both]}
arch=${2:?missing architecture}
platform=${3:-both}
[[ "$platform" =~ ^(windows|linux|both)$ ]]
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]{0,3})?$ && "$arch" =~ ^(amd64|arm64)$ ]]
mkdir -p dist
if [[ "$platform" != linux ]]; then
  bash packaging/thumbnail.sh "$arch"
  node packaging/skill-install.mjs
  # Windows orders the four integer fields lexicographically. A final
  # release sorts after every candidate of the same major.minor.patch.
  version_key="$version.65535"
  if [[ "$version" == *-rc.* ]]; then version_key=${version/-rc./.}; fi
  makensis -WX -V2 -NOCD -DVERSION="$version" -DVERSIONKEY="$version_key" -DARCH="$arch" packaging/windows.nsi
else
  # A Linux-only job has no Windows build to generate the icon set.
  go run ./cmd/resources "$arch" "$version"
fi
if [[ "$platform" == windows ]]; then exit 0; fi
# Collect the standalone player from just one of the four builds.
if [[ "$arch" == amd64 ]]; then
  install -m644 build/player/DeziroSlides.html dist/DeziroSlides.html
fi

root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
app="$root/usr/lib/deziroslides"
doc="$root/usr/share/doc/deziroslides"
install -Dm755 "build/linux-$arch/DeziroSlides" "$app/DeziroSlides"
install -Dm755 "build/linux-$arch/bin/dzs" "$app/bin/dzs"
install -Dm755 packaging/launcher.sh "$root/usr/bin/dzs"
install -Dm644 packaging/skill-files.txt "$app/skill-files.txt"
while read -r file; do
  install -Dm644 "$file" "$app/bin/resources/$file"
done < packaging/skill-files.txt
install -Dm644 LICENSE "$app/DeziroSlides-LICENSE.txt"
install -Dm644 THIRD_PARTY_NOTICES.txt "$app/DeziroSlides-NOTICES.txt"
printf '%s\n' "$version" > "$app/version"
install -Dm755 packaging/launcher.sh "$root/usr/bin/deziroslides"
for size in 16 20 24 32 40 48 64 96 128 256; do
  install -Dm644 "build/icon-$size.png" "$root/usr/share/icons/hicolor/${size}x${size}/apps/deziroslides.png"
done
install -Dm644 packaging/deziroslides.xml "$root/usr/share/mime/packages/deziroslides.xml"
install -Dm644 packaging/deziroslides.thumbnailer "$root/usr/share/thumbnailers/deziroslides.thumbnailer"
for entry in "dzs:deziroslides" "dzst:deziroslides-template" "dzss:deziroslides-scene"; do
  install -Dm644 "build/${entry%:*}.png" "$root/usr/share/icons/hicolor/256x256/mimetypes/application-x-${entry#*:}.png"
done
install -Dm644 build/icon-256.png "$root/usr/share/icons/hicolor/256x256/mimetypes/application-x-deziroslides-package.png"
desktop-file-validate packaging/deziroslides.desktop
install -Dm644 packaging/deziroslides.desktop "$root/usr/share/applications/deziroslides.desktop"
mkdir -p "$doc" "$root/DEBIAN"
cat LICENSE THIRD_PARTY_NOTICES.txt > "$doc/copyright"
cat > "$root/DEBIAN/control" <<EOF
Package: deziroslides
Version: ${version/-rc./~rc.}
Architecture: $arch
Maintainer: qiyuanhuakai <qiyuanhuakai@users.noreply.github.com>
Section: graphics
Priority: optional
Homepage: https://github.com/qiyuanhuakai/deziroslides
Installed-Size: $(du -sk "$root/usr" | cut -f1)
Depends: libgtk-4-1, libvulkan1, util-linux, shared-mime-info
Recommends: mesa-vulkan-drivers, fonts-noto-cjk, libpulse0, gstreamer1.0-plugins-base, gstreamer1.0-plugins-good, gstreamer1.0-libav
Suggests: ffmpeg
Description: Desktop editor for step-by-step presentations
 Create animated slides with a visual timeline, speaker notes and offline
 HTML export. Present with separate audience and speaker windows.
EOF
chmod 755 "$root"
dpkg-deb --root-owner-group -Zxz -z6 --build "$root" "dist/DeziroSlides-$version-linux-$arch.deb"
