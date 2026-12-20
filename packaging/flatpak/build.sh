#!/bin/sh
set -eu

if ! command -v flatpak-builder >/dev/null || ! command -v flatpak >/dev/null; then
    printf '%s\n' 'Install flatpak and flatpak-builder to build Grotz.' >&2
    exit 1
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
out=build/flatpak
mkdir -p "$out"

# Export a distributable bundle. Only the output app directory is cleaned;
# Flatpak Builder's shared state and build cache remain available.
flatpak-builder --user --install-deps-from=flathub --default-branch=stable --force-clean \
    --state-dir="$out/state" --repo="$out/repo" "$out/release-app" \
    org.grotz.Grotz.yml
flatpak build-bundle --runtime-repo=https://dl.flathub.org/repo/flathub.flatpakrepo \
    "$out/repo" "$out/Grotz.flatpak" org.grotz.Grotz stable
printf 'Bundle written to %s/%s/Grotz.flatpak\n' "$root" "$out"
