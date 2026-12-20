#!/bin/sh
# MyGo swaps the executable and keeps a rollback copy next to it. Seed the
# per-user runtime from the package without ever modifying dpkg-owned files.
set -eu
base="$(dirname "$(readlink -f "$0")")/../lib/deziroslides"
if [ "$(id -u)" = 0 ]; then
    exec "$base/DeziroSlides" "$@"
fi
case "${XDG_DATA_HOME:-}" in
    /*) data=$XDG_DATA_HOME ;;
    *) data=$HOME/.local/share ;;
esac
app="$data/deziroslides/runtime"

seed() (
    set -e
    umask 077
    mkdir -p "$app"
    exec 9>"$app/.install.lock"
    flock -x 9
    version=$(cat "$base/version")
    if [ -x "$app/DeziroSlides" ]; then
        # Check only when the system package changes. Never downgrade a
        # user who has already installed a newer, signed in-app update.
        current=$("$app/DeziroSlides" --version 2>/dev/null || true)
        case "$current" in
            "DeziroSlides v"*)
                if dpkg --compare-versions "${current#DeziroSlides v}" ge "$version"; then
                    cp "$base/version" "$app/.package-version"
                    exit 0
                fi ;;
        esac
    fi
    staging=$(mktemp -d "$app/.seed-XXXXXXXX")
    trap 'rm -f "$staging"/DeziroSlides* "$staging/version"; rmdir "$staging"' EXIT
    for file in DeziroSlides-LICENSE.txt DeziroSlides-NOTICES.txt DeziroSlides; do
        cp --reflink=auto "$base/$file" "$staging/$file"
        mv -fT "$staging/$file" "$app/$file"
    done
    cp "$base/version" "$staging/version"
    mv -fT "$staging/version" "$app/.package-version"
)

if [ ! -x "$app/DeziroSlides" ] || ! cmp -s "$base/version" "$app/.package-version"; then
    # A read-only home can still run the system copy.
    set +e
    seed
    status=$?
    set -e
    if [ "$status" != 0 ]; then
        exec "$base/DeziroSlides" "$@"
    fi
fi
exec "$app/DeziroSlides" "$@"
