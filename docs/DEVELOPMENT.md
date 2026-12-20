# Developing Grotz

Grotz is a Linux Z-machine interpreter written in Go. It executes the original story files, including the Infocom Zork trilogy. The VM, classic interface, and modern terminal interface use the Go standard library with no CGo requirement.

The optional desktop frontend uses GTK 4 and Libadwaita. It follows the GNOME Human Interface Guidelines. [Desktop architecture](architecture.md#desktop-interface)

## Play

Use your own story files. The examples below assume local copies in the ignored `testdata/` directory.

```sh
go run ./cmd/grotz testdata/zork1-r88-s840726.z3
go run ./cmd/grotz -classic testdata/zork1-r88-s840726.z3
go run ./cmd/grotz testdata/zork0-r393-s890714.z6
```

Build a native terminal executable with `go build -trimpath -buildvcs=false -o grotz ./cmd/grotz`.

On an interactive Linux terminal, Grotz displays a status area, game output and an editable command line. Use Up and Down for history, Left and Right to move through a command, and Page Up and Page Down to scroll story output. Piped input and output use classic mode automatically. Use `-classic -status` for a plain transcript with status on standard error.

Type `:help` at a terminal story prompt for a spoiler-free guide. It explains how to play and gives example commands. The built-in catalog covers selected releases of Zork I–III, Beyond Zork, Zork Zero, and The Hitchhiker’s Guide to the Galaxy, with general tips for other stories. The guide works offline and takes no turn. Plain `help` is sent to the game. In the modern terminal, press Esc to close the guide and return to the story view.

Use the game's save and restore commands for Quetzal files. Pass `-save path.qzl` to select a fixed file for scripted play. Enter `:undo` for interpreter-managed turn undo. Use `-undo 0` to disable turn history. The `-transcript`, `-record`, and `-replay` options provide host files for the corresponding story-controlled streams.

The desktop and both terminal frontends default to `$XDG_DATA_HOME/grotz/saves/<story>/game.qzl`, with `~/.local/share` as the base when `XDG_DATA_HOME` is unset. Flatpak uses its own app data directory at `~/.var/app/org.grotz.Grotz/data`. The story directory combines the version, release, serial and a digest of the original executable bytes. Renamed files and Blorb-packaged copies of the same executable share a save directory within an installation. Select a different file in the desktop chooser or type its path at the terminal prompt to restore an older save.

## GNOME desktop

On Ubuntu or Debian with GTK 4 and Libadwaita, install the development packages and build Grotz with the `gnome` tag.

```sh
sudo apt install build-essential pkg-config libgtk-4-dev libadwaita-1-dev
CGO_ENABLED=1 go build -trimpath -buildvcs=false -tags gnome -o grotz ./cmd/grotz
./grotz -gui testdata/zork1-r88-s840726.z3
./grotz -classic testdata/zork1-r88-s840726.z3
```

Run `./grotz -gui` to open the desktop window. Use **Open Story** or drop a story file into the window. The desktop opens Version 3, 4, 5, 6, and 8 stories, including Z-code packaged in Blorb. The editor appears inline at the game prompt. It regains focus after clicks in the reading area and when you close a menu or dialog. Transcript search keeps keyboard focus while it is open. Enter `save` or `restore` at the game prompt to use a Quetzal file, or supply `-save path.qzl` to use a fixed path.

Use **Open Story** to choose a game. Grotz automatically loads a matching companion Blorb from the same directory. For Zork Zero graphics, open `zork0-r393-s890714.z6` with `ZorkZero.blb` beside it. The similarly named `ZorkZero.z6` fixture is release 383 and needs a different archive for matching graphics. Grotz reports whether it verified the archive or matched it by filename. If several equally plausible archives remain, the desktop lets you restart with your choice. Use `-resources path.blb` to choose an archive from the command line.

You can open `zork0-r393-s890714-graphics.zblorb` directly. Grotz uses the embedded executable and images, including the adaptive Blorb palettes. These palettes inherit colors from the last applicable indexed picture drawn by the game. [Blorb adaptive palette specification](https://github.com/iftechfoundation/ifarchive-if-specs/blob/main/Blorb-Spec.md#the-adaptive-palette-chunk)

In the scrolling text view, Grotz measures each turn’s wrapped output against the available reading area. Click **More** or press Enter, Space, or Page Down to advance. The prompt takes focus on the last page. Ctrl+End jumps to the latest turn. Timed input requests take priority over the transcript pager so the story’s timer can continue.

In a graphical Version 6 story, the desktop draws prose and artwork together in the game’s own screen layout. Its pager uses the size and line count of the game window. When that pager appears, select **More · Continue Reading** or press Enter. Ctrl+F opens searchable scrollback and Ctrl+End returns to the game screen.

**Show Graphics** in the main menu switches between graphical and text-only play by reloading the story. Grotz remembers the setting. **Reset Game…** and `:restart` open the same confirmation before reloading the story from the beginning with the selected graphics setting. Existing save files stay available.

For Beyond Zork release 57, open `Beyondzo.dat` with `Beyondzo.blb`, `Beyondzo.mg1`, or `Beyondzo.fon` beside it. The desktop displays the title artwork from the Blorb or falls back to the original MCGA `.mg1` file. Select **Start Playing** to leave that title screen and start the story. Grotz uses the supplied Windows `.fon` raster font for in-game character graphics. A desktop `-resources` argument can select a Blorb, an MG1 title image, or a FON font explicitly. Classic mode continues to present plain text. [IF Archive Beyond Zork artwork](https://ifarchive.org/indexes/if-archive/infocom/media/blorb/) · [Z-machine character graphics](https://inform-fiction.ifarchive.org/zmachine/standards/z1point1/sect16.html)

In **Preferences**, choose any installed reading font and browse the **Color Palette** gallery. Each card shows sample text and color swatches, and the reading preview updates when you select one. Presets include Cobalt Neon, Adventure Time, C64, Amber CRT, Solarized, Nord, Dracula, Gruvbox, and Catppuccin. Dual variants follow the system light or dark appearance. Under **Command Cursor**, drag the width slider or change blinking. The preview shows the cursor at a sample prompt. Use the reset button beside the slider to restore the system width. Grotz saves the font, palette, cursor, and graphics settings in `$XDG_CONFIG_HOME/grotz/appearance.ini` (usually `~/.config/grotz/appearance.ini`). Fixed-position game panels use a monospaced font. [Ptyxis palette inspiration](https://sources.debian.org/src/ptyxis/50.1-1/src/palettes/)

The retro presets adapt period display colors for long-form reading. Amiga Workbench, Atari ST, and Windows 95 draw from desktop color schemes. ZX Spectrum, Amstrad CPC, and BBC Micro draw from home-computer color sets. Apple II evokes green phosphor, Classic Macintosh uses grayscale, and MS-DOS and IBM CGA use PC text and graphics colors. [Amiga Workbench 1.3](https://www.pjhutchison.org/emulation/workbench1_3_prefs.html) · [ZX Spectrum color manual](https://worldofspectrum.net/ZXBasicManual/zxmanchap16.html) · [Apple Monitor II](https://collection.powerhouse.com.au/object/457301) · [PC RGBI palettes](https://book.martypc.net/appendices/video/palettes)

Use Ctrl+O to open a story, Ctrl+F to search its transcript, Ctrl+End to return to the latest turn, and Ctrl++ or Ctrl+− to change the reading size. Up and Down recall previous commands. F11 toggles fullscreen and hides the header bar during play. F10 opens the main menu in windowed mode. A story file without `-gui` opens in the terminal, and `-classic` always selects the plain terminal interface.

Use Ctrl+, for Preferences and Ctrl+W to close a story. Confirming the game's own `quit` command also returns to the start screen.

Use **Story Information** (Ctrl+Shift+I or `:help`) to see the loaded file, story version, release, serial number, checksum, and graphics status. Game details from IFDB appear at the bottom, including the title, author, first publication date, genre, and a link to the listing when available.

Story Information retrieves uncached game details in the background using the story identifier. **Recent Stories** looks up uncached titles in the background and shares the IFDB cache. Recent entries take the release from the executable header when available. They use bundled Blorb metadata, a recognized header, or the filename while the IFDB title is unavailable. The open story’s header bar and recent entry update together when its title resolves. The recent list wraps long titles and full paths. Cached game details are available offline in `$XDG_CACHE_HOME/grotz/guides-v1` (usually `~/.cache/grotz/guides-v1`). [IFDB API](https://ifdb.org/api/viewgame)

If a native build produces `gdk_frame_timings_presented()` warnings on Wayland, try launching it with `GDK_BACKEND=x11 ./grotz -gui`.

## Compatibility

| Version | Verification |
| --- | --- |
| 3 | Zork I release 88 completed at 350/350 in 309 moves in Grotz and Frotz. The full story transcripts matched with a shared random sequence and normalized terminal formatting. Opening scripts also matched for Zork II, Zork III, Mini-Zork and Enchanter. Quetzal saves restored in both interpreters. |
| 4 | Routine defaults and address scaling covered by unit tests. Original Trinity, Bureaucracy, A Mind Forever Voyaging and Nord and Bert tested through startup. |
| 5 | Hitchhiker's Guide Solid Gold, The Undiscovered Underground, and Beyond Zork tested through opening gameplay. The Undiscovered Underground Quetzal saves restored in Grotz and Frotz. Unit tests cover the eight-operand call encoding, timed input and native undo. |
| 6 | Zork Zero tested through the opening in text mode. Release 393 also reached the Banquet Hall and rendered graphics in the modern terminal with `ZorkZero.blb`. Graphics use colored terminal cells, with approximate scaling and placement. |
| 8 | One Room started, responded to `look` and quit cleanly. Synthetic tests cover story length and packed-address scaling. |

Version-wide conformance still needs broader test coverage. Sampled audio and native mouse and menu input are unavailable. The V6 feature set remains experimental, particularly graphics scaling and complex window layouts. Version 6 game-controlled pictures use Blorb. See the [engineering plan](architecture.md) for milestones and specification references.

## Test

```sh
go test ./...
CGO_ENABLED=0 go test ./...
go vet ./...
go test ./internal/story -fuzz=FuzzLoad -fuzztime=10s
go test ./internal/zmachine -fuzz=FuzzMemoryWord -fuzztime=10s
```

Unit tests use generated fixtures. Original story files are local inputs and belong in the ignored `testdata/` directory. The optional fixture suite includes desktop startup for all supplied playable stories and representative desktop gameplay in Trinity, Beyond Zork, Zork Zero, and One Room. It also checks Zork Zero companion graphics when the archive is available. The differential tests use `dfrotz` on PATH.

```sh
GROTZ_ZORK1="$PWD/testdata/zork1-r88-s840726.z3" \
GROTZ_STORY_DIR="$PWD/testdata" go test -count=1 -v ./...
```

The Zork I fixture is release 88, serial `840726`. Its observed SHA-256 is `158f1f63b1302591bbce30e1ec23b17909d2a66e39403ed14593a75280b1e7f9`. The loader test compares the header with an independent dump and verifies the story checksum. [Infocom catalog](https://eblong.com/infocom/#zork1) · [Published header dump](https://github.com/icculus/mojozork/blob/main/zork1-infodump.txt)

## Export a Flatpak

Install `flatpak-builder` and configure the Flathub remote. The [manifest](../org.grotz.Grotz.yml) uses GNOME 51 and the Go SDK extension from Freedesktop 26.08. Use the two scripts for different jobs:

```sh
# Create a distributable bundle at build/flatpak/Grotz.flatpak
./packaging/flatpak/build.sh

# Incrementally install/update the app in your user Flatpak installation
./packaging/flatpak/update.sh
flatpak run org.grotz.Grotz
```

Both scripts share `build/flatpak/state`, so cached work is reusable between local updates and bundle builds. `--force-clean` clears only the selected app output directory. `update.sh` installs directly into the user Flatpak installation; `build.sh` exports a bundle for distribution, which can be installed with `flatpak install --user build/flatpak/Grotz.flatpak`. The bundle includes both the GNOME launcher and the `grotz` terminal executable. For classic terminal play, run `flatpak run --command=grotz org.grotz.Grotz -classic "$HOME/Documents/Grotz/story.z3"`. The app can read `Grotz` under the user's XDG Documents directory to discover companion artwork beside a story. The file chooser provides access to files elsewhere. The sandbox grants network access for IFDB game details. The source manifest takes only the Go module, code, and packaging files from the checkout. [Flatpak sandbox permissions](https://docs.flatpak.org/en/latest/sandbox-permissions.html)

For a Flathub submission, replace the local module sources with a publicly accessible, pinned release source. Confirm the application ID matches a project identity you control. Complete the AppStream metadata with the published project URL, project license, release details, and a hosted screenshot captured from a running build. The README screenshot shows the desktop app playing an original sample story. Validate and test the release build before submitting it. [Flathub requirements](https://docs.flathub.org/docs/for-app-authors/requirements) · [Flathub app submission guide](https://docs.flathub.org/docs/for-app-authors/submission)

## Update the release version

Update the version in [appinfo](../internal/appinfo/version.go), add a matching release entry to the [AppStream metadata](../packaging/flatpak/org.grotz.Grotz.metainfo.xml), and add the user-facing project notes to the [global changelog](../CHANGELOG.md). AppStream notes are concise release metadata for Flatpak and software centers; the changelog keeps the project-wide history. Run `go generate -tags gnome ./internal/desktop` to refresh the embedded desktop icon and AppStream release notes. The generator uses `glib-compile-resources`.

For a quick local check, run `./packaging/flatpak/update.sh`, then check **About Grotz**. To distribute the new version, run `./packaging/flatpak/build.sh` to regenerate the bundle. The CLI version command is available from a native build as `./grotz --version`.
