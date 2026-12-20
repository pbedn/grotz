#!/bin/sh
set -eu

if ! command -v flatpak-builder >/dev/null || ! command -v flatpak >/dev/null; then
    printf '%s\n' 'Install flatpak and flatpak-builder to update Grotz.' >&2
    exit 1
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
out=build/flatpak
mkdir -p "$out"

# Clean the output app directory but preserve the state/cache shared with build.sh.
flatpak-builder --user --install --install-deps-from=flathub --default-branch=stable --force-clean \
    --state-dir="$out/state" "$out/update-app" org.grotz.Grotz.yml
printf '%s\n' 'Grotz updated in the user Flatpak installation.'
printf '%s\n' 'Run it with: flatpak run org.grotz.Grotz'
