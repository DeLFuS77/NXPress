<p align="center"><img src="docs/banner.jpg" alt="NXPress and Switch Library Manager Web" width="100%"></p>

# NXPress

[![Support on Ko-fi](https://img.shields.io/badge/Support_on-Ko--fi-ff5e5b?logo=ko-fi&logoColor=white)](https://ko-fi.com/delfus77)
[![Discord](https://img.shields.io/badge/Discord-join_the_server-5865F2?logo=discord&logoColor=white)](https://discord.gg/R33zgrfTHW)
[![Release](https://img.shields.io/github/v/release/DeLFuS77/NXPress?sort=semver)](https://github.com/DeLFuS77/NXPress/releases)
[![Downloads](https://img.shields.io/github/downloads/DeLFuS77/NXPress/total?logo=github)](https://github.com/DeLFuS77/NXPress/releases)
[![Build](https://github.com/DeLFuS77/NXPress/actions/workflows/build.yml/badge.svg)](https://github.com/DeLFuS77/NXPress/actions/workflows/build.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](https://github.com/DeLFuS77/NXPress/blob/main/LICENSE)
![Languages: 11](https://img.shields.io/badge/languages-11-blue)

Compresses and decompresses Nintendo Switch NSP and XCI files to NSZ and XCZ, multi-title files (SuperNSP) included. It writes standard NSZ and XCZ, the same format nsz writes, so installers read them as usual.

💬 Questions, ideas or news of new versions? Join the [Discord server](https://discord.gg/R33zgrfTHW), shared with [Switch Library Manager Web](https://github.com/DeLFuS77/switch-library-manager-web).

<p align="center">
  <a href="https://ko-fi.com/delfus77"><img src="https://ko-fi.com/img/githubbutton_sm.svg" alt="Support me on Ko-fi" height="36"></a>
  <br>
  <sub>❤️ Free and open source, and it will stay free. If it saves you time, a coffee helps keep it going.</sub>
</p>

It is one program with no Python or other dependencies. Opened with no arguments it shows a window: drop files or folders on it, choose what to do and start. With arguments it is a command line that takes the same options as nsz, so it can replace it in scripts and in tools that call nsz.

![NXPress compressing four games: the list with their covers, the bar of each file and the space saved at the end](docs/demo.gif)

## Download

The program for Windows, macOS (Apple chip or Intel) and Linux (PC or ARM) is on the [releases page](https://github.com/DeLFuS77/NXPress/releases/latest). It needs your own `prod.keys`, dumped from your own console; none is included. Tested with DBI.

On Windows the installer (`…-windows-x64-setup.exe`) is the easiest way. It speaks the 11 languages of NXPress, installs it in your user folder without asking for an administrator, and adds, as you choose, its shortcuts in the Start menu and on the desktop, opening Switch files with NXPress, its menu in the Explorer and “Send to”, as its Settings do. NXPress is then in Installed apps, where it is uninstalled (your settings kept, if you want), and the installer of a newer version updates it in its folder. In Program Files instead, Windows asks for an administrator to install it and on each update NXPress installs by itself. `nxpress.exe` on its own is still there too. Windows SmartScreen may warn about a program it does not know yet: More info, Run anyway.

Each release has `SHA256SUMS.txt` and its signature, `SHA256SUMS.txt.minisig`, made with the key of the project. NXPress checks it before it installs a new version by itself.

On macOS open the disk image (`…-macos-apple-silicon.dmg` or `…-macos-intel.dmg`) and drag NXPress to Applications: it runs no script and installs nothing else, and it is uninstalled by moving it to the Trash. If you installed it with the `.pkg` of an earlier version, drag it to the same Applications folder to replace it, or remove that copy with Uninstall NXPress first. The app is not notarized: the first time, open it with right click, Open (or allow it in System Settings, Privacy & Security). With [Homebrew](https://brew.sh): `brew install --cask DeLFuS77/tap/nxpress`. On Linux it needs GTK 3 and WebKitGTK 4.1, which most desktops have; once unpacked, `install.sh` puts NXPress in the menu of applications with its icon. The AppImage (`…-linux-x64.AppImage`) carries them inside and needs nothing installed, for a Steam Deck in Desktop Mode or a system without them: make it executable and open it.

For Windows there is also a portable download (`…-windows-x64-portable.zip`): a folder with the program and its `settings` folder, ready to unpack anywhere. Any copy becomes portable with a folder named `settings` next to the program: NXPress then keeps its settings, its window and the files already checked in it, and nothing in your user folders. With `prod.keys` next to the program as well, the whole folder can go on a USB stick.

## The window

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/compress-dark.png">
  <img src="docs/screenshots/compress-light.png" alt="Compress at work: the list of games with their covers, the bar of each file in its steps, the speed and the time left">
</picture>

Drop files or folders on the window, or on NXPress itself; on Windows it can add itself to "Send to", to the right-click menu, and open Switch files with a double click (Settings › Windows Explorer). Each game shows with its cover, name, title ID and version, in a list or as a grid of covers; the list sorts by name, size or state, and each file has a menu on a right click. The menu on the left groups the sections by what they are for:

- **Space**: compress, decompress, recompress (solid or in blocks, at another level, without the NSP in between, or to the extra compression and back) and trim (the padding of XCI files and the delta fragments of updates)
- **Organize**: combine a game, its updates and DLC into one SuperNSP or into its XCI, or a whole collection into a SuperNSP per game, named by a template; split them back, byte for byte; extract the ExeFS and the RomFS of a game to a folder; FAT32 parts for microSD cards; convert XCI to NSP; rename files by what they hold
- **Check**: verify files by their hashes, by the signature of Nintendo or both, also against a DAT of No-Intro and others, and see the details of a file: its titles, how it is stored and what it works with. NUP files are verified and shown too, made of dump folders and turned back into folders, without keys (see [NUP files](#nup-files))

While it works, each file has its bar split in its steps (the work, then the check of what it wrote), the window tells the speed and the time left, and on Windows the button of the taskbar shows the progress. It can pause, keeps the computer awake, tells with a notice of the system when long work is done and can turn the computer off after. Before it starts it checks that the new files fit on each drive, and at the end a card tells the space saved and what saved the most. The files left unfinished when it was closed are offered when it opens again, and Copy report puts the result of every file on the clipboard, to paste in an issue.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/done-dark.png">
  <img src="docs/screenshots/done-light.png" alt="The card at the end of a work: the space saved and the files that saved the most">
</picture>

| Combine, a SuperNSP per game | Details of a file |
|---|---|
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/combine-dark.png"><img src="docs/screenshots/combine-light.png" alt="Combine: the games to combine, each with its files"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/details-dark.png"><img src="docs/screenshots/details-light.png" alt="Details: each file beside its size as NSP or XCI, and what it works with"></picture> |
| **Rename by what a file holds** | **The list as a grid of covers** |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/rename-dark.png"><img src="docs/screenshots/rename-light.png" alt="Rename: the new name of each file, shown before anything is renamed"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/grid-dark.png"><img src="docs/screenshots/grid-light.png" alt="The list as a grid of covers, filling up with the progress of each file"></picture> |

It follows the light or dark theme of the system, or the one chosen in Settings, and speaks 11 languages: English, Spanish, French, German, Italian, Portuguese, Dutch, Russian, Japanese, Korean and Chinese. Settings is a page of its own, with a sound when the work is done (the one of NXPress or one of your own) and the keyboard shortcuts. The log, under Check, keeps every work done with its files, and a text file of it in the settings folder.

NXPress goes on the internet for two things only, both from the window and each one can be turned off in Settings: it asks GitHub whether a new version is out, and once a day at most it downloads the list of the versions published of each game (versions.json, about 200 KB, the one Switch Library Manager Web uses), to tell the updates that are out and not in the list, and with it the list of the DLC of each game (titles.dlc.json, about 400 KB), to tell the DLC of the games of the list that are not in it, and the names of the Switch 2 games (titles.switch2.json, 13 KB), to name the NUP of a dump folder without control data. When a NUP needs an icon, it also downloads titles.json of the same release, once a week at most, keeps only the address of the icon of each game (titles.icons.json) and then downloads that icon. Nothing of the list is sent. Search image, in the card of a NUP, asks the eShop of Nintendo for the games of the name written and downloads their images, only when a search is started. The command line never goes on the internet: `-i` tells the newest update published, and `--nup` the names, from the copies the window keeps.

## Solid or in blocks

A solid NSZ (the default) is the smallest and every installer takes it (NXDock, DBI, Tinfoil, Awoo, CyberFoil, Sphaira). With `-B`, or "Emulators and installers" in the window, it is written in blocks, which emulators that read NSZ can run as it is, without installing it; every installer but Awoo takes it too. XCZ files are always in blocks, as nsz writes them.

The level goes from 1 to 19, in three bands: Light 1–6, Medium 7–14 and Maximum 15–19. 18, the default of nsz, is also the one of NXPress. "Compare the levels on this computer" tells the size and the time of each level from samples of the files, and "Measure this PC" tries threads and files at once and keeps the fastest.

Every new file is written under a hidden name, saved to the disk, checked, and only then given its name. With `--rm-source` the original is deleted only once its new file passed the check.

## Extra compression (experimental)

`--extra`, or "Extra compression, NXPress only" under Advanced, compresses two things other compressors leave as they are, and gives them back byte for byte:

- **Base games in sparse storage**, released cut down to go with their day-one update. The NCZ format cannot hold them, so nsz and every other compressor leave them as they are. NXPress writes them in an extension of NCZ, NCZSECT2, described in [docs/ncz-sparse.md](docs/ncz-sparse.md).
- **The data Nintendo compressed with LZ4** inside many recent games and updates, which zstd can hardly shrink. NXPress keeps those blocks decompressed and makes them again, byte for byte, with the two LZ4 compressors of Nintendo, when the file is decompressed: NCZSECT3, described in [docs/lz4-archive.md](docs/lz4-archive.md).

Each file gets what it needs, and one that needs neither stays a plain NSZ that every installer reads. NXDock installs both, and Tinwoo installs NCZSECT2; for another installer, decompress such a file with NXPress first. `--sparse` and `--archive` turn on one half each.

## Optimize for install (experimental)

`--optimize`, or "Optimize for install" in Compress, makes each game and its update one NSP (an NSZ with `-C`, and always in the window) that takes the least room once installed: one game of the version of the update, its data compressed with the LZ4 the system reads. One file that holds a game and its update already (optimized before, or merged by another tool) is made again the same way. An NSZ installs as that same game. Install it with NXDock or DBI, with sigpatches, after deleting the update of the game from the console, and do not install official updates over it: optimize the original game again with the newer update. [docs/optimize-install.md](docs/optimize-install.md) tells how it is made and checked.

`--rebuild` writes a package (a game, an update or a DLC) again as a clean NSP (an NSZ with `-C`), for a package another tool left that some installers do not take: its NCA headers made right, standard crypto with no ticket, a new CNMT with the IDs, hashes and sizes of its contents and a new PFS0. Its data stays as it is: no compression, no LZ4. It is checked whole, and it needs sigpatches. [docs/rebuild.md](docs/rebuild.md) tells what it makes right.

## Command line

```
nxpress -C game.nsp                 compress to game.nsz
nxpress -C -l 19 -t 8 -o out games  compress every NSP and XCI of a folder at level 19 into out
nxpress -C --extra game.nsp         compress with the experimental extra compression, NXPress only
nxpress -C --skip-sparse-updates games  leave the update of a game in sparse storage as NSP, like its game
nxpress -C --skip-dlc --move-skipped left games  leave the DLC as NSP, and move what is left as it is into left
nxpress -C --skip-modified games                leave as they are the files a tool changed (NCA that do not match their names)
nxpress -C --par2 3 games           write recovery data (.par2) for 3 % of each new file
nxpress -C --rm-source --trash games  send each original to the recycle bin once its new file is checked
nxpress -D game.nsz                 decompress to game.nsp (an XCZ to an XCI)
nxpress -V game.nsz                 check a file
nxpress -V --verify-level signature games  check only the signature of every NCA, in seconds
nxpress -V --repair games           rebuild damaged files with their .par2, then check them again
nxpress --split super.nsp           split a multi-title file into one file per title
nxpress --pack super.nsp a.nsp b.nsp  merge into one SuperNSP (with an XCI among them: an XCI with everything)
nxpress --pack-one a.nsp b.nsp      the same, next to the files and named by --pack-name
nxpress --pack-games games         a SuperNSP per game of a folder, named by --pack-name
nxpress --optimize -C game update   the game and its update as one NSZ that takes the least room installed
nxpress --convert game.xci          turn an XCI into an NSP
nxpress --convert --to-xci game.nsp turn an NSP into an XCI
nxpress --recompress -B game.nsz    write an NSZ again in blocks (or -S, solid), no NSP in between
nxpress --trim game.xci update.nsp  take away the padding of an XCI and the delta fragments of an update
nxpress --estimate -l 19 game.nsp   tell the size and the time a compression would give
nxpress --estimate --levels game.nsp  the same at the levels 3 to 19, to choose one
nxpress --measure -l 18 game.nsp   try threads and files at once here, and tell the fastest for -t and -m
nxpress -i game.nsz                 show its titles, how it is stored and what it works with
nxpress -V --dat switch.dat games   tell which files are dumps a DAT (No-Intro) lists
nxpress -V game.nup                 check every file of a NUP by its SHA-256, without keys
nxpress -i game.nup                 show the packages of a NUP, with their files and sizes
nxpress --nup "Game dump"           pack a dump folder (base, updates, dlc) into a NUP next to it
nxpress --pack-nup games            one NUP per game of NSP/XCI files: the game, its newest update and its DLC (needs prod.keys)
nxpress --pack-nx games             the same, as one .nx per game
nxpress --extract games             a folder per game with the files of the game, its newest update and its DLC (needs prod.keys)
nxpress --extract --extract-only update --extract-merged games   the game as its update leaves it, in one folder
nxpress -D game.nup                 turn a NUP back into a folder, each file checked by its SHA-256
nxpress --to-nx game.nup            pack a NUP or a dump folder into a .nx (NXFormat) next to it
nxpress --nup game.nx               pack a .nx into a NUP next to it
nxpress -V game.nx                  check every file and block of a .nx, without keys
nxpress --fat32 game.nsp            a file over 4 GB to a folder of parts for a FAT32 microSD (and back)
nxpress --fat32 game.nup            the same for a NUP, read in parts by nx2-flow and NX2 BreRun
nxpress --rename "{name} [{id}][v{version}]" games   rename files by what they hold
nxpress -C --watch -o out inbox     compress every new file copied into inbox, until Ctrl+C
nxpress -C --low-priority games     compress at low priority, so the computer stays responsive
nxpress -C --recursive games        take the files in the folders inside too
```

`nxpress --help` lists every option. The options of nsz work the same, so NXPress can take its place in scripts.

The keys are read from `--keys`, or from a `prod.keys` or `keys.txt` next to NXPress, in the working folder or in `~/.switch`. NUP files need none.

## Extract the files of a game

Extract (`--extract`) reads NSP, NSZ, XCI and XCZ files with your `prod.keys` and writes the files of each game in a folder of its own, next to them or in the folder chosen:

```
Game [0100000000010000][v65536]
├─ info.txt                          the name, title IDs, versions, build IDs and DLC
├─ base/exefs, base/romfs            the game
├─ updates/65536/exefs, …/romfs      its newest update, the RomFS whole and not only what changes
└─ dlc/0100000000011001/0/base/romfs each DLC, by its title ID and version
```

Each NCA is checked by its hash before, the originals stay, and a folder there already is never written into. It is the layout of a dump folder, so Combine makes a NUP or a .nx of it again. A game of more than one program is not extracted, and an update or a DLC needs its game among the files.

What is extracted can be chosen: the game, its update and its DLC, all of them or some (`--extract-only game,update,dlc`, or the title ID of a DLC). The RomFS of the update already holds the files of the game, so the update alone writes about half. What is left out is not read, and `info.txt` tells it with `extracted = no`. The name of the folder tells the choice only when `--pack-name` asks for it, so a game can be extracted twice: `{contents}` writes what was taken (`1G+1U+2D`) and `{layout}` whether it is `Split` or `Merged`.

Everything can also go in one folder (`--extract-merged`): the game as its update leaves it, written once, with the files of its DLC.

```
Game [0100000000010000][v65536]
├─ info.txt
├─ base/exefs, base/romfs            the game, its update and its DLC
└─ not_merged/0100000000011002/romfs the files of a DLC that could not be merged
```

A file of a DLC with the name of one already there and other data is never written over it: only that file goes apart, in `not_merged`, and `info.txt` lists it under its DLC (`not_merged_1`, `not_merged_2`…). Between two DLC, the one with the lower title ID stays in `base`. Combine makes a NUP or a .nx only of what was extracted, and it cannot tell the game, its update and its DLC apart again in a merged folder; the files in `not_merged` are left out.

## NUP files

NUP (`.nup`, [github.com/a55uka/nup](https://github.com/a55uka/nup)) is a container of decrypted Switch and Switch 2 games: a game, its updates and its DLC in one file, as plain files, each stored raw or compressed with zstd and with its own SHA-256. Nothing in it is encrypted, so NXPress reads it without keys:

- **Details** (`-i`) shows each package (the game, an update or a DLC) with its title ID, its version, the name and the publisher the file gives, its files and their size, uncompressed and as stored.
- **Verify** (`-V`) checks the hash of the table of contents, then reads each piece of data once and checks the SHA-256 of every file, decompressing the ones stored with zstd: in order on a hard disk, with several readers at once on an SSD, and the hashing on every thread. A damaged file is told by its path in its package. The code modules of each ExeFS (`main`, `rtld`, `sdk`, `subsdk0`...) are read by their headers too, as the loader of a game reads them: a dump that lost bytes of its code gives a NUP whose hashes match but whose game stops while it launches, and Verify tells the game to be dumped again. Verify takes dump folders too, and reads their code the same way; Combine does it before the NUP gets its name, and makes the NUP all the same, as the dump is, with the warning.
- **Combine** (`--nup`) packs a dump folder into a NUP: the layout the packer of the format reads (`base`, `updates/<version>`, `dlc/<title ID>/<version>/base` or `dlc/<title ID>/<index>`, or the `exefs` and `romfs` of one package) or the new one of OunceCake (`program/<index>`, whose control data gives the name, the publisher and the icon of the game). A dump without control data gets the icon titledb has of its game, as a JPEG of 256×256, or an image of your own (`--nup-icon FILE`); `--fix-nup-icon` gives one to a NUP made already without it, and the card of the NUP in Details does the same with Icon from titledb, Search image (the eShop of Nintendo, by the name of the game, which can be changed) and Choose image, or an image pasted with Ctrl+V. Change image gives another to a NUP given one, and the icons a NUP carries from the game itself are kept. Each file is stored with zstd at level 3, as the packer of the format does, or as it is when zstd does not make it smaller; files with the same data are kept once, and the listings FTP clients leave are left out. The NUP is read back whole and checked before it gets its name.
- **One NUP or .nx per game** (`--pack-nup`, `--pack-nx`, a choice in Combine) reads NSP, NSZ, XCI and XCZ files with your `prod.keys` and packs each game with its newest update and all its DLC, ready for emulators and nx2-flow. Each NCA is checked by its hash as it is read, and the NUP is read back whole by its SHA-256 before `--rm-source` removes the originals. A NUP of more than 64 titles gets a warning: nx2-flow does not open it.
- **Decompress** (`-D`) turns a NUP back into a folder in the layout the packer reads, each file checked by its SHA-256 as it is written. A folder there already is never written into, and a name that would climb out of its folder fails the work.
- **Rename** (`--rename`) names a NUP by what it holds, with the same fields as a game file: the name of the game, its title ID, the version of its newest update, the titles of each kind and its size.

The other works leave NUP files as they are, and say where they are made, unpacked, verified and renamed.

## Building

NXPress needs Go and a C compiler (for zstd). The window uses [Wails](https://wails.io): WebView2 on Windows, WebKitGTK on Linux.

```
go run github.com/tc-hib/go-winres@v0.3.3 make --in build/winres-unofficial/winres.json --arch amd64   # Windows: icon and manifest
go build -tags desktop,production -ldflags "-s -w" .                                          # add webkit2_41 to the tags on Linux
```

A program built this way is an unofficial build: it has a plain icon and says so in its window. The name and the logo of NXPress (the tag `official` and `build/winres`) are for the versions published here, built by the workflow of this repository ([TRADEMARKS.md](TRADEMARKS.md)).

The screenshots show made-up games.

## More

The [wiki](https://github.com/DeLFuS77/NXPress/wiki) has a guide to each section, which installers and emulators read each format, every option of the command line, frequent questions and what to do when something fails. For help, ideas and news of new versions there is also a [Discord server](https://discord.gg/R33zgrfTHW), shared with Switch Library Manager Web.

## License

AGPL-3.0. The name "NXPress" and its logo are not licensed with the code: a modified version needs a name and a logo of its own, and must say it is not NXPress. See [TRADEMARKS.md](TRADEMARKS.md).

Only the versions published here are official: they are built here and signed. Report problems with another build to whoever made it.
