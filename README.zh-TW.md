<div align="center">

<h1>buildheft 🏋️</h1>

<p align="center">
  <img src="https://img.shields.io/badge/%E5%8F%AF%E8%AE%80%E5%8F%96-Godot%20%C2%B7%20Unity%20%C2%B7%20zip%20%C2%B7%20apk-1f7ae0?style=for-the-badge" alt="可讀取: Godot · Unity · zip · apk">
  <img src="https://img.shields.io/badge/%E5%A0%B1%E5%91%8A-%E4%B8%80%E5%80%8B%20HTML%20%E6%AA%94-f2762e?style=for-the-badge" alt="報告: 一個 HTML 檔">
  <img src="https://img.shields.io/badge/%E4%B8%8A%E5%82%B3-%E4%B8%8D%E6%9C%83%E4%B8%8A%E5%82%B3%E4%BB%BB%E4%BD%95%E6%9D%B1%E8%A5%BF-00b894?style=for-the-badge" alt="上傳: 不會上傳任何東西">
  <img src="https://img.shields.io/badge/go-1.23%2B-00add8?style=for-the-badge" alt="go: 1.23+">
  <img src="https://img.shields.io/badge/%E6%8E%88%E6%AC%8A-MIT-30363d?style=for-the-badge" alt="授權: MIT">
</p>

<h3><a href="README.md">English</a> | 繁體中文</h3>

看打包好的遊戲<b>哪裡最佔空間</b>，還有<b>下次更新為什麼那麼大</b>。

<br>

![一個小型 Godot 遊戲的方塊圖，每個檔案一格](docs/map.png)

<i>Super Dungeon Delve 1.0.1，Godot 3.1 的網頁版。方塊越大，佔的空間越多。</i>

</div>

把成品資料夾交給它，就會產生一個 HTML 檔，用方塊圖畫出裡面所有東西。它只讀取你的成品，不會上傳任何東西，報告也不會連網。

## 功能特色 🎯

- [x] **拆開 Godot 封包**：`.pck` 和內嵌封包的執行檔都會打開，看得到裡面的貼圖和聲音
- [x] **直接看玩家下載的檔案**：給它 `.zip`、`.apk` 或 `.aab`，每個檔案會顯示它實際占了多少下載量，連壓縮檔裡的 Godot 封包也會拆開
- [x] **列出 Unity 素材**：給它打包時的 `Editor.log`，就會顯示 Unity 回報的素材大小
- [x] **比較兩個版本**：哪些變大、新增、移除，或只是搬了位置
- [x] **估計 Steam 式的更新大小**：只改一行程式，也可能動到很多個 1 MB 區塊
- [x] **找出內容相同的檔案**，以及可能不該給玩家的檔案，例如除錯符號
- [x] **超過大小上限時讓 CI 失敗**

其他資料夾也能用，包括 Unreal。Unreal 的 `.pak` 和 `.ucas` 目前只會顯示成一整塊。

## 報告 📺

![報告：最上面是大小和更新估計，中間是方塊圖，下面的分頁有最大的檔案和改動](docs/report.png)

這份報告拿遊戲的 1.0.1 和 1.0.0 比較。完整的頁面在 [examples](examples/)，把 HTML 檔下載後打開，就可以點來看。報告的文字目前只有英文。

## 環境需求 📦

| 需要 | 用途 |
| :-- | :-- |
| Windows 10 或 11、macOS 13 以上，或 Linux | 執行。不用另外安裝東西 |
| 打包好的遊戲 | 資料夾、單一檔案或壓縮檔都可以 |
| Unity 的 `Editor.log` | 只有要列出 Unity 素材時才需要 |

## 快速開始 🚀

到[最新的 release](https://github.com/jackychenlu/buildheft/releases/latest) 下載適合你電腦的檔案：

| 電腦 | 檔案 |
|---|---|
| Windows 64 位元 | `buildheft-windows-x64.zip` |
| Apple 晶片的 Mac | `buildheft-macos-arm64.tar.gz` |
| Intel 處理器的 Mac | `buildheft-macos-x64.tar.gz` |
| Linux，64 位元 Intel 或 AMD | `buildheft-linux-x64.tar.gz` |

**Windows：** 解壓縮後，在那個資料夾打開終端機，把遊戲交給它。它沒有自己的視窗，直接點兩下不會有作用。

```powershell
.\buildheft.exe C:\path\to\MyGame
```

**macOS 和 Linux：** 一樣在終端機執行，這裡以 Apple 晶片的 Mac 為例：

```sh
curl -LO https://github.com/jackychenlu/buildheft/releases/latest/download/buildheft-macos-arm64.tar.gz
tar -xzf buildheft-macos-arm64.tar.gz
./buildheft MyGame/
```

接著打開 `buildheft.html`。如果系統跳出警告，請看[常見問題](#-windows-或-macos-跳出警告)。

有 [Go](https://go.dev/dl/) 1.23 以上的話，也可以自己編譯：`go install github.com/jackychenlu/buildheft@latest`

## 使用 🎮

```sh
buildheft MyGame/                              # 產生 buildheft.html
buildheft MyGame-1.1/ --base MyGame-1.0/       # 比較兩個版本
buildheft MyGame/ --unity-log Editor.log       # 加上 Unity 的素材清單
buildheft game.pck                             # 單一檔案也可以
buildheft MyGame-1.1.zip --base MyGame-1.0.zip # 要上傳的壓縮檔也可以
buildheft game.apk                             # Android 遊戲也可以
buildheft MyGame/ --max-size 500MB             # 超過就回傳結束碼 1
```

舊版不必一直留著。先用 `--json v1.json` 存一份小小的快照，之後用 `--base v1.json` 比較。

| 選項 | 意思 |
|---|---|
| `--html 檔案` | 報告寫到哪裡，`none` 就不寫報告 |
| `--json 檔案` | 存一份快照，之後用來比較 |
| `--markdown 檔案` | 寫一份給 pull request 用的摘要 |
| `--base 路徑` | 舊版成品，或它的快照 |
| `--unity-log 檔案`、`--base-unity-log 檔案` | 新版和舊版的 Unity `Editor.log` |
| `--max-size 大小` | 整個成品的上限 |
| `--max-growth 大小` | 可以變大多少，例如 `10MB` 或 `5%` |
| `--max-update 大小` | 更新估計高標的上限 |

結束代碼 0 是沒問題，1 是超過上限，2 是發生錯誤。1 KB 是 1024 位元組，和 Windows 檔案總管相同。

## 運作方式 🧭

```mermaid
flowchart LR
    A["成品資料夾、<br>檔案或壓縮檔"] --> B["打開裡面的東西<br>封包、zip、apk"]
    L["Unity Editor.log"] -.-> C
    B --> C["檔案清單<br>大小和檢查碼"]
    O["舊版成品<br>或 v1.json"] -.-> D
    C --> D["比較兩版<br>估計更新大小"]
    D --> H["buildheft.html"]
    D --> M["給 pull request<br>用的摘要"]
    D --> E["超過上限時<br>結束代碼 1"]
```

## 壓縮檔 🗜️

`.zip`、`.apk`、`.aab`、`.apks`、`.xapk`、`.obb`、`.ipa`、`.love` 和 `.pk3` 會當成裡面的資料夾來讀。方塊顯示的是壓縮後的大小，加起來就是下載量，游標移上去可以看解壓縮後的大小。整包一起壓縮的封包（例如壓成 zip 的網頁版）也會拆開，每個檔案按照它在封包裡的位置分配壓縮後的大小，誤差約 40 KB，所以那裡的小檔案不必計較細微差別。

更新大小的估計看的是解壓縮後的檔案，因為商店和 Steam 不會把整個壓縮檔重送一次。請用壓縮檔比壓縮檔、資料夾比資料夾，否則會拿壓縮前後的大小互比。

成品資料夾裡的壓縮檔也會打開。要看壓縮過的封包內部時，會先解到暫存檔，看完就刪掉。

## GitHub Action 🤖

這個寫法會保留主分支的快照，並在每個 pull request 留言。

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

第一次執行時沒有東西可以比較，所以只會檢查總大小。

## 更新大小只是估計 📉

Valve 的[文件](https://partner.steamgames.com/doc/sdk/uploading)說 Steam 會把檔案切成約 1 MB 的區塊，只傳舊版沒有的區塊，但沒有說明怎麼尋找相同的區塊，所以這裡給一個範圍：

- **低：** 舊區塊的內容搬到檔案的任何位置都找得到。
- **高：** 只有落在 1 MB 倍數的位置才找得到，所以插入點後面全部算新的。

兩個數字都是壓縮前的大小，也還沒有和真正的 Steam 上傳結果比對過。請以上傳時 Steam 顯示的數字為準。

## 測試過什麼 ✅

- **Godot 封包：** 用 Godot 3.1、3.3、3.5、3.6、4.2、4.3、4.5、4.6、4.7 實際匯出的檔案測過，每個檔案都符合封包裡記的檢查碼。
- **壓縮檔：** `.zip` 用 Pixelorama（Godot）、Daggerfall Unity 和 YARG（Unity）的公開下載檔測過，`.apk` 用 Pixelorama 測過，其他種類只用自製樣本。
- **內嵌在執行檔的封包、加密封包：** 只用自製樣本測過。
- **Unity `Editor.log`：** 用公開 repo 裡的真實紀錄測過。
- **Unity 和 Unreal 成品資料夾：** Unity 只測過上面那兩個下載檔，Unreal 還沒測過，目前都當一般資料夾讀取。

加密的封包不會解密。`.7z`、`.rar`、`.tar.gz` 這些格式不會打開。

## 常見問題 🤔

### ❓ Windows 或 macOS 跳出警告

這些檔案沒有用付費憑證簽章，所以系統不知道是誰做的。檔案由 GitHub 直接用這個 repo 的程式碼編譯，release 裡的 `SHA256SUMS.txt` 列出每個檔案的檢查碼。

- **Windows：** 按 **其他資訊**，再按 **仍要執行**。如果開著[智慧型應用程式控制](https://support.microsoft.com/windows/smart-app-control-faq-285ea03d-fa88-4d56-882e-6698afdb7003)，Windows 會擋下沒有簽章的程式，也不能只放行其中一個。
- **macOS：** 用瀏覽器下載的檔案才會這樣，照上面用 `curl` 下載就不會。先試著打開一次，再到 **系統設定 > 隱私權與安全性** 按 **強制打開**。

### ❓ 大小和檔案管理員顯示的不一樣

這裡的 1 KB 是 1024 位元組，和 Windows 檔案總管相同，macOS 則是用 1000 算。壓縮檔顯示的是壓縮後的大小，請和下載檔的大小比。

### ❓ 我的封包只有一大塊

表示它的檔案清單加密了，或是目前不會打開的格式，例如 Unreal 的 `.pak`。

### ❓ Steam 顯示的更新大小不一樣

請以 Steam 為準。這裡的估計還沒有和真正的上傳結果比對過。

## 開發 🛠️

```sh
go test ./...
bash action/test.sh
```

想用自己的檔案測試，把 `BUILDHEFT_REAL_PCKS` 設成放 `.pck` 的資料夾，或把 `BUILDHEFT_REAL_LOGS` 設成放 Unity 紀錄（存成 `.txt`）的資料夾，再執行測試。

讀封包的方式照著 [Godot 原始碼](https://github.com/godotengine/godot)的 `core/io/file_access_pack.cpp`，沒有複製它的程式。除了 Go 標準函式庫，沒有其他相依套件。

## 類似的工具 🧰

- [CAVS](https://github.com/orelvis15/cavs-oss)：負責發送遊戲更新，也更深入分析 Steam 式更新的封包，輸出 Markdown 和 JSON。
- [UnityDataTools](https://github.com/Unity-Technologies/UnityDataTools)：更深入看 Unity 的資料檔。
- [GodotPCKExplorer](https://github.com/DmitriySalnikov/GodotPCKExplorer)：解開和編輯 Godot 封包。

## 授權 📝

MIT。`testdata/godot-4.7` 是 Godot 官方示範專案的小型匯出檔，附有它自己的 MIT 授權。
