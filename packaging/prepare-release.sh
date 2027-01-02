#!/usr/bin/env bash
# Verify all four installation inputs and produce the public examples. This
# step is shared by the read-only rehearsal and the signed release.
set -euo pipefail
VERSION=${1:?missing version}
for arch in amd64 arm64; do
  test -s "dist/DeziroSlides-$VERSION-windows-$arch-setup.exe"
  test -s "dist/DeziroSlides-$VERSION-linux-$arch.deb"
done
test -s dist/DeziroSlides.html
cli=build/linux-amd64/bin/dzs
chmod +x build/linux-amd64/DeziroSlides "$cli"
# Never generate release examples from a driver's own installed packages.
export DZS_PACKAGE_DIR
DZS_PACKAGE_DIR=$(mktemp -d)
trap 'rm -rf -- "$DZS_PACKAGE_DIR"' EXIT
while read -r source slug; do
  "$cli" package pack "examples/extensions/$source" --out "dist/$slug.dzsp"
  "$cli" package install "dist/$slug.dzsp"
done < packaging/packages.txt
go build -o build/package ./cmd/package
for sample in traversal route geometry explore; do
  cp "examples/$sample.deziro.json" dist/
  "$cli" validate "dist/$sample.deziro.json"
done
for sample in traversal.dzs route.dzs geometry.dzs explore.dzs minimal.dzs minimal.dzst minimal.dzss; do
  cp "examples/dzs/$sample" dist/
  "$cli" validate "dist/$sample" --full
done
for lesson in sine waves sort sortCompare linear tangent rearrange contours gridRule spring vortex layers; do
  "$cli" new "dist/$lesson.dzs" --example "$lesson" --language zh
  "$cli" validate "dist/$lesson.dzs" --full
done
"$cli" export dist/sine.dzs dist/DeziroSlides-sine.html
"$cli" export dist/spring.dzs dist/DeziroSlides-spring.html
"$cli" export dist/explore.dzs dist/DeziroSlides-demo.html
"$cli" export dist/geometry.dzs dist/DeziroSlides-report.html
