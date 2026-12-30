See what takes up space in a packaged game, and why the next update is so big. This is the first release.

繁體中文說明在下面。

## Which file?

| Computer | File |
|---|---|
| Windows 10 or 11, 64-bit | `buildheft-windows-x64.zip` |
| Mac with Apple silicon, macOS 13 or newer | `buildheft-macos-arm64.tar.gz` |
| Mac with an Intel processor, macOS 13 or newer | `buildheft-macos-x64.tar.gz` |
| Linux, 64-bit Intel or AMD | `buildheft-linux-x64.tar.gz` |

Unpack it and run it in a terminal: `buildheft path/to/MyGame`, then open `buildheft.html`. Nothing else has to be installed, and nothing is uploaded. The [README](https://github.com/jackychenlu/buildheft#quick-start-) has the steps for each system.

## Good to know

- The files are **not signed**, so Windows or macOS may warn before the first start. [What to do then](https://github.com/jackychenlu/buildheft#-windows-or-macos-warns-about-the-download)
- Each file was started on its own system on GitHub's servers with a small Godot pack before this release was made. Nobody has tried them on other computers yet.
- The update size is an estimate and has not been checked against real Steam uploads.

---

看打包好的遊戲哪裡最佔空間，還有下次更新為什麼那麼大。這是第一個 release。

下載適合你電腦的檔案（見上表），解壓縮後在終端機執行 `buildheft 遊戲資料夾`，再打開 `buildheft.html`。不用另外安裝東西，也不會上傳任何東西。各系統的步驟在 [README](https://github.com/jackychenlu/buildheft/blob/main/README.zh-TW.md#快速開始-)。

- 檔案**沒有簽章**，Windows 或 macOS 第一次打開時可能會警告，[處理方式在這裡](https://github.com/jackychenlu/buildheft/blob/main/README.zh-TW.md#-windows-或-macos-跳出警告)。
- 每個檔案都先在 GitHub 的伺服器上，用對應的系統和一個小的 Godot 封包執行過。還沒有人在其他電腦上試過。
- 更新大小只是估計，還沒有和真正的 Steam 上傳結果比對過。
