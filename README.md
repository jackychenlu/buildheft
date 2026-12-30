<div align="center">

<h1>buildheft 🏋️</h1>

<p align="center">
  <img src="https://img.shields.io/badge/reads-Godot%20%C2%B7%20Unity%20%C2%B7%20zip%20%C2%B7%20apk-1f7ae0?style=for-the-badge" alt="reads: Godot · Unity · zip · apk">
  <img src="https://img.shields.io/badge/report-one%20HTML%20file-f2762e?style=for-the-badge" alt="report: one HTML file">
  <img src="https://img.shields.io/badge/uploads-nothing-00b894?style=for-the-badge" alt="uploads: nothing">
  <img src="https://img.shields.io/badge/go-1.23%2B-00add8?style=for-the-badge" alt="go: 1.23+">
  <img src="https://img.shields.io/badge/license-MIT-30363d?style=for-the-badge" alt="license: MIT">
</p>

<h3>English | <a href="README.zh-TW.md">繁體中文</a></h3>

See <b>what takes up space</b> in a packaged game, and <b>why the next update is so big</b>.

<br>

![Map of a small Godot game, with one box per file](docs/map.png)

<i>Super Dungeon Delve 1.0.1, a Godot 3.1 web build. Bigger boxes take more space.</i>

</div>

Point it at a build folder and it writes one HTML file with a map of everything inside. It only reads your build. Nothing is uploaded, and the report loads nothing from the network.

## Features 🎯

- [x] **Looks inside Godot packs.** `.pck` files and executables with an embedded pack are opened up, so you see textures and sounds instead of one big file
- [x] **Looks inside downloads.** Give it the `.zip`, `.apk` or `.aab` that players get. Every file shows what it really adds to the download
- [x] **Lists Unity assets.** Give it the `Editor.log` from your build and it shows the assets that Unity reported
- [x] **Compares two builds.** What grew, what is new, what went away, what only moved
- [x] **Estimates a Steam-style update.** A one-line script fix can touch many 1 MB chunks
- [x] **Finds identical files**, and files that may not be meant for players, such as debug symbols
- [x] **Fails a CI run** when a build goes over your size limit

Any other folder works too, Unreal builds included. Unreal's `.pak` and `.ucas` files are shown as single boxes for now.

## The report 📺

![The report: sizes and the update estimate on top, the map in the middle, and tabs for the largest files and the changes](docs/report.png)

This one compares version 1.0.1 of the game with 1.0.0. The whole page is in [examples](examples/): download the HTML file and open it to click around.

## Requirements 📦

| You need | For |
| :-- | :-- |
| Windows 10 or 11, macOS 13 or newer, or Linux | Running it. Nothing else has to be installed |
| A packaged game | A folder, a single file or an archive |
| Unity's `Editor.log` | Only for the list of Unity assets |

## Quick start 🚀

Download the file for your computer from the [latest release](https://github.com/jackychenlu/buildheft/releases/latest):

| Computer | File |
|---|---|
| Windows, 64-bit | `buildheft-windows-x64.zip` |
| Mac with Apple silicon | `buildheft-macos-arm64.tar.gz` |
| Mac with an Intel processor | `buildheft-macos-x64.tar.gz` |
| Linux, 64-bit Intel or AMD | `buildheft-linux-x64.tar.gz` |

**Windows:** unpack the zip, open a terminal in that folder and give it your game. It has no window of its own, so a double-click does nothing useful.

```powershell
.\buildheft.exe C:\path\to\MyGame
```

**macOS and Linux:** the same in a terminal, here for a Mac with Apple silicon:

```sh
curl -LO https://github.com/jackychenlu/buildheft/releases/latest/download/buildheft-macos-arm64.tar.gz
tar -xzf buildheft-macos-arm64.tar.gz
./buildheft MyGame/
```

Then open `buildheft.html`. If your system warns about the file, see [the questions](#-windows-or-macos-warns-about-the-download).

With [Go](https://go.dev/dl/) 1.23 or newer you can also build it yourself: `go install github.com/jackychenlu/buildheft@latest`

## Use 🎮

```sh
buildheft MyGame/                              # writes buildheft.html
buildheft MyGame-1.1/ --base MyGame-1.0/       # compare two builds
buildheft MyGame/ --unity-log Editor.log       # add Unity's asset list
buildheft game.pck                             # a single file works too
buildheft MyGame-1.1.zip --base MyGame-1.0.zip # so does the archive that you upload
buildheft game.apk                             # and an Android game
buildheft MyGame/ --max-size 500MB             # exit code 1 if it is larger
```

You don't have to keep old builds around. Save a small snapshot with `--json v1.json` and pass it later as `--base v1.json`.

| Option | Meaning |
|---|---|
| `--html FILE` | Where to write the report. `none` writes no report |
| `--json FILE` | Save a snapshot for later comparisons |
| `--markdown FILE` | Write a summary for a pull request |
| `--base PATH` | Older build, or its snapshot |
| `--unity-log FILE`, `--base-unity-log FILE` | Unity `Editor.log` of the new and the old build |
| `--max-size SIZE` | Limit for the whole build |
| `--max-growth SIZE` | Limit for the growth, such as `10MB` or `5%` |
| `--max-update SIZE` | Limit for the high end of the update estimate |

Exit codes are 0 for fine, 1 for over a limit and 2 for an error. 1 KB is 1024 bytes, as in Windows Explorer.

## How it works 🧭

```mermaid
flowchart LR
    A["Build folder,<br>file or archive"] --> B["Open what is inside<br>packs, zips, apks"]
    L["Unity Editor.log"] -.-> C
    B --> C["List of files<br>with sizes and checksums"]
    O["Older build<br>or v1.json"] -.-> D
    C --> D["Compare<br>and estimate the update"]
    D --> H["buildheft.html"]
    D --> M["Summary for<br>a pull request"]
    D --> E["Exit code 1<br>over your limit"]
```

## Archives 🗜️

A `.zip`, `.apk`, `.aab`, `.apks`, `.xapk`, `.obb`, `.ipa`, `.love` or `.pk3` is read like the folder inside it. The boxes show the compressed size, so they add up to the download, and pointing at one shows its size after unpacking. A pack that was compressed as a whole, as in a zipped web build, is split up too. Its files share the compressed bytes by where they sit in the pack, to within about 40 KB, so ignore small differences between small files there.

The update estimate looks at the unpacked files, because stores and Steam do not send the archive again. Compare an archive with an archive and a folder with a folder, otherwise you compare sizes with and without compression.

An archive in a build folder is opened as well, down to an archive in an archive. To look into a compressed pack or archive, buildheft unpacks it to a temporary file and deletes that afterwards.

## GitHub Action 🤖

This keeps a snapshot of the main branch and comments on each pull request.

```yaml
permissions:
  contents: read
  pull-requests: write

steps:
  # ... your steps that build the game into build/ ...

  - uses: actions/cache/restore@v6
    with:
      path: main.json
      key: buildheft-${{ github.run_id }}
      restore-keys: buildheft-

  - uses: jackychenlu/buildheft@main
    with:
      path: build
      base: main.json
      max-size: 500MB
      max-growth: 5%
      snapshot: new.json
      comment: true

  - uses: actions/upload-artifact@v7
    if: always()
    with:
      name: build-size
      path: buildheft.html

  - if: github.ref == 'refs/heads/main'
    run: mv new.json main.json
  - uses: actions/cache/save@v6
    if: github.ref == 'refs/heads/main'
    with:
      path: main.json
      key: buildheft-${{ github.run_id }}
```

The first run has nothing to compare with, so it only checks the total size.

## The update estimate 📉

Valve [documents](https://partner.steamgames.com/doc/sdk/uploading) that Steam cuts files into chunks of about 1 MB and sends only the chunks that the old build does not have. It does not document how it looks for matching chunks, so buildheft gives a range:

- **Low:** an old chunk is found wherever its bytes now sit in a file.
- **High:** an old chunk is found only at a multiple of 1 MB, so everything after an inserted byte counts as new.

Both are before compression. This is an estimate and has not been checked against real Steam uploads. Steam's own number, shown when you upload a build, is the one to trust.

## What has been tested ✅

| Input | Tested with |
|---|---|
| Godot packs, formats 1 to 4 | Exports made by Godot 3.1, 3.3, 3.5, 3.6, 4.2, 4.3, 4.5, 4.6 and 4.7. Every listed file matched the checksum stored in the pack |
| Pack inside an executable | Samples made for the tests, not a real export |
| Encrypted packs | Samples made for the tests, not a real export |
| Unity `Editor.log` | Real logs from public repositories, old and recent. The log in this repository is made up |
| `.zip` | Public downloads of a Godot game tool (Pixelorama 1.2.4 and 1.2.5) and of two Unity games (Daggerfall Unity 1.1.1, YARG 0.14.0) |
| `.apk` | Pixelorama 1.2.4 and 1.2.5 for Android. The other kinds of archive only with samples made for the tests |
| Unity and Unreal build folders | Unity only as the two downloads above, Unreal not yet. They are read as ordinary folders |

Things to know:

- Encrypted packs are never decrypted. If the file list is encrypted, the pack is one box.
- Unity's log gives uncompressed sizes rounded to one decimal, so they don't add up to the size on disk. Addressables and asset bundles are not in that list.
- Archives in other formats, such as `.7z`, `.rar` and `.tar.gz`, are not opened. Encrypted files in an archive are shown, but not compared.
- Types and "may not be meant for players" are judged by file name.

## Questions 🤔

### ❓ Windows or macOS warns about the download

The files are not signed with a paid certificate, so the system does not know who made them. GitHub builds them from the code in this repository, and `SHA256SUMS.txt` in the release lists their checksums.

- **Windows:** choose **More info**, then **Run anyway**. With [Smart App Control](https://support.microsoft.com/windows/smart-app-control-faq-285ea03d-fa88-4d56-882e-6698afdb7003) turned on, Windows blocks unsigned programs and allows no exception for a single one.
- **macOS:** this happens with files downloaded in a browser, not with `curl` as above. Try to open it once, then choose **Open Anyway** under **System Settings > Privacy & Security**.

### ❓ The sizes differ from my file manager

1 KB is 1024 bytes here, as in Windows Explorer. macOS counts 1000. An archive shows compressed sizes, so compare it with the size of the download.

### ❓ My pack is one big box

Then its file list is encrypted, or it is a format that isn't opened, such as Unreal's `.pak`.

### ❓ Steam shows another number for my update

Trust Steam's. The estimate here has not been checked against real uploads.

## Development 🛠️

```sh
go test ./...
bash action/test.sh
```

To check your own files, set `BUILDHEFT_REAL_PCKS` to a folder of `.pck` files or `BUILDHEFT_REAL_LOGS` to a folder of Unity logs saved as `.txt`, then run the tests.

The pack reader follows `core/io/file_access_pack.cpp` in the [Godot source](https://github.com/godotengine/godot). No code was copied from it. There are no dependencies outside Go's standard library.

## Similar tools 🧰

- [CAVS](https://github.com/orelvis15/cavs-oss) delivers game updates and analyses packs for Steam-style patching in more depth. It writes Markdown and JSON.
- [UnityDataTools](https://github.com/Unity-Technologies/UnityDataTools) goes much deeper into Unity's data files.
- [GodotPCKExplorer](https://github.com/DmitriySalnikov/GodotPCKExplorer) extracts and edits Godot packs.

## License 📝

MIT. `testdata/godot-4.7` holds a small export from the Godot demo projects under its own MIT license.
