# buildheft

See what takes up space in a packaged game, and why the next update is so big.

Point it at a build folder and it writes one HTML file with a map of everything inside. Bigger boxes take more space.

![Map of a small Godot game, with one box per file](docs/map.png)

*Super Dungeon Delve 1.0.1, a Godot 3.1 web build. [The full report](examples/) compares it with 1.0.0.*

[繁體中文說明](README.zh-TW.md)

## What it does

- **Looks inside Godot packs.** `.pck` files and executables with an embedded pack are opened up, so you see textures and sounds instead of one big file.
- **Looks inside downloads.** Give it the `.zip`, `.apk` or `.aab` that players get. Every file shows what it really adds to the download, also the ones in a pack inside the archive.
- **Lists Unity assets.** Give it the `Editor.log` from your build and it shows the assets that Unity reported.
- **Compares two builds.** What grew, what is new, what went away, what only moved.
- **Estimates a Steam-style update.** A one-line script fix can touch many 1 MB chunks. See [how the estimate works](#the-update-estimate).
- **Finds identical files**, and files that may not be meant for players, such as debug symbols.
- **Fails a CI run** when a build goes over your size limit.

Any other folder works too, Unreal builds included. Unreal's `.pak` and `.ucas` files are shown as single boxes for now.

It only reads your build. Nothing is uploaded, and the report loads nothing from the network.

## Install

You need [Go](https://go.dev/dl/) 1.23 or newer. There are no ready-made downloads yet.

```sh
go install github.com/jackychenlu/buildheft@latest
```

## Use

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

## Archives

A `.zip`, `.apk`, `.aab`, `.apks`, `.xapk`, `.obb`, `.ipa`, `.love` or `.pk3` is read like the folder inside it. The boxes show the compressed size, so they add up to the download, and pointing at one shows its size after unpacking. A pack that was compressed as a whole, as in a zipped web build, is split up too. Its files share the compressed bytes by where they sit in the pack, to within about 40 KB, so ignore small differences between small files there.

The update estimate looks at the unpacked files, because stores and Steam do not send the archive again. Compare an archive with an archive and a folder with a folder, otherwise you compare sizes with and without compression.

An archive in a build folder is opened as well, down to an archive in an archive. To look into a compressed pack or archive, buildheft unpacks it to a temporary file and deletes that afterwards.

## GitHub Action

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

## The update estimate

Valve [documents](https://partner.steamgames.com/doc/sdk/uploading) that Steam cuts files into chunks of about 1 MB and sends only the chunks that the old build does not have. It does not document how it looks for matching chunks, so buildheft gives a range:

- **Low:** an old chunk is found wherever its bytes now sit in a file.
- **High:** an old chunk is found only at a multiple of 1 MB, so everything after an inserted byte counts as new.

Both are before compression. This is an estimate and has not been checked against real Steam uploads. Steam's own number, shown when you upload a build, is the one to trust.

## What has been tested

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

## Similar tools

- [CAVS](https://github.com/orelvis15/cavs-oss) delivers game updates and analyses packs for Steam-style patching in more depth. It writes Markdown and JSON.
- [UnityDataTools](https://github.com/Unity-Technologies/UnityDataTools) goes much deeper into Unity's data files.
- [GodotPCKExplorer](https://github.com/DmitriySalnikov/GodotPCKExplorer) extracts and edits Godot packs.

## Development

```sh
go test ./...
bash action/test.sh
```

To check your own files, set `BUILDHEFT_REAL_PCKS` to a folder of `.pck` files or `BUILDHEFT_REAL_LOGS` to a folder of Unity logs saved as `.txt`, then run the tests.

The pack reader follows `core/io/file_access_pack.cpp` in the [Godot source](https://github.com/godotengine/godot). No code was copied from it. There are no dependencies outside Go's standard library.

## License

MIT. `testdata/godot-4.7` holds a small export from the Godot demo projects under its own MIT license.
