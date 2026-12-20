# Grotz

Grotz is a Linux interpreter for classic Infocom adventures and other Z-machine interactive fiction, with a GNOME desktop app and a terminal interface.

<img src="docs/media/grotz-desktop-preview.png" alt="Grotz desktop playing an original sample story" width="680">

## Install

If you have the `Grotz.flatpak` bundle, install and launch it with Flatpak:

```sh
flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
flatpak install --user Grotz.flatpak
flatpak run org.grotz.Grotz
```

To build from source, see the [developer guide](docs/DEVELOPMENT.md#export-a-flatpak).

## Play

- Open or drag in your own story file. Versions 3, 4, 5, 6 and 8 are supported, including Blorb bundles (`.zblorb`). Version 6 graphics are experimental.
- Type commands such as `look`, `inventory`, `save` and `restore`. Use **Recent Stories** to return to a game.
- Keep companion artwork beside the story. With Flatpak, use the `Grotz` folder within Documents for automatic discovery.
- Customize the reading font, colors and command cursor in **Preferences**. Press F11 for fullscreen and Ctrl+F to search the transcript.
- Open **Story Information** (Ctrl+Shift+I) for game details. The desktop uses story identifiers to look up titles and publication information through IFDB and caches the results locally.

Story files are supplied by the player. Saves and recent story paths are stored locally.

For classic terminal play with a native build, run `./grotz -classic story.z3`.

[Developer guide](docs/DEVELOPMENT.md) · [Changelog](CHANGELOG.md)
