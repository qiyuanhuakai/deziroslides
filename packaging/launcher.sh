#!/bin/sh
# MyGo swaps the executable and keeps a rollback copy next to it. Seed the
# per-user runtime from the package without ever modifying dpkg-owned files.
set -eu
base="$(dirname "$(readlink -f "$0")")/../lib/deziroslides"
case "${0##*/}" in
    dzs) entry=bin/dzs ;;
    *) entry=DeziroSlides ;;
esac
if [ "$(id -u)" = 0 ]; then
    exec "$base/$entry" "$@"
fi
case "${XDG_DATA_HOME:-}" in
    /*) data=$XDG_DATA_HOME ;;
    *) data=$HOME/.local/share ;;
esac
app="$data/deziroslides/runtime"

# dpkg sorts "~rc.1" before the corresponding final release.
deb_version() {
    printf '%s\n' "$1" | sed 's/-rc\./~rc./'
}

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
                if dpkg --compare-versions "$(deb_version "${current#DeziroSlides v}")" gt "$(deb_version "$version")" ||
                   { [ -x "$app/bin/dzs" ] && [ "${current#DeziroSlides v}" = "$version" ]; }; then
                    cp "$base/version" "$app/.package-version"
                    exit 0
                fi ;;
        esac
    fi
    staging=$(mktemp -d "$app/.seed-XXXXXXXX")
    trap 'rm -f "$staging/file" "$staging/version"; rmdir "$staging"' EXIT
    # Rename individual files so an active MCP session can finish on the
    # original inode. Commit the package marker only after both entries exist.
    copy_file() {
        mkdir -p "$app/$(dirname "$1")"
        cp --reflink=auto "$base/$1" "$staging/file"
        mv -fT "$staging/file" "$app/$1"
    }
    while read -r file; do
        copy_file "bin/resources/$file"
    done < "$base/skill-files.txt"
    for file in DeziroSlides-LICENSE.txt DeziroSlides-NOTICES.txt bin/dzs DeziroSlides; do
        copy_file "$file"
    done
    "$app/bin/dzs" --reconcile-installed-resources
    cp "$base/version" "$staging/version"
    mv -fT "$staging/version" "$app/.package-version"
)

if [ ! -x "$app/DeziroSlides" ] || [ ! -x "$app/bin/dzs" ] || ! cmp -s "$base/version" "$app/.package-version"; then
    # A read-only home can still run the system copy.
    set +e
    seed
    status=$?
    set -e
    if [ "$status" != 0 ] || [ ! -x "$app/$entry" ]; then
        exec "$base/$entry" "$@"
    fi
fi
exec "$app/$entry" "$@"
