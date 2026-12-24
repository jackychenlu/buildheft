# buildheft

看打包好的遊戲哪裡最佔空間，還有下次更新為什麼那麼大。

把成品資料夾交給它，就會產生一個 HTML 檔，用方塊圖畫出裡面所有東西。方塊越大，佔的空間越多。

![一個小型 Godot 遊戲的方塊圖，每個檔案一格](docs/map.png)

*Super Dungeon Delve 1.0.1，Godot 3.1 的網頁版。[完整報告](examples/)是拿它和 1.0.0 比較。*

[English](README.md)

## 能做什麼

- **拆開 Godot 封包：** `.pck` 和內嵌封包的執行檔都會打開，看得到裡面的貼圖和聲音。
- **直接看玩家下載的檔案：** 給它 `.zip`、`.apk` 或 `.aab`，每個檔案會顯示它實際占了多少下載量，連壓縮檔裡的 Godot 封包也會拆開。
- **列出 Unity 素材：** 給它打包時的 `Editor.log`，就會顯示 Unity 回報的素材大小。
- **比較兩個版本：** 哪些變大、新增、移除，或只是搬了位置。
- **估計 Steam 式的更新大小：** 只改一行程式，也可能動到很多個 1 MB 區塊。算法見下方說明。
- **找出內容相同的檔案**，以及可能不該給玩家的檔案，例如除錯符號。
- **超過大小上限時讓 CI 失敗。**

其他資料夾也能用，包括 Unreal。Unreal 的 `.pak` 和 `.ucas` 目前只會顯示成一整塊。

它只讀取你的成品，不會上傳任何東西，報告也不會連網。

## 安裝

需要 [Go](https://go.dev/dl/) 1.23 以上。目前還沒有現成的下載檔。

```sh
go install github.com/jackychenlu/buildheft@latest
```

## 使用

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

全部選項和 GitHub Action 的寫法請看[英文說明](README.md#use)。

## 壓縮檔

`.zip`、`.apk`、`.aab`、`.apks`、`.xapk`、`.obb`、`.ipa`、`.love` 和 `.pk3` 會當成裡面的資料夾來讀。方塊顯示的是壓縮後的大小，加起來就是下載量，游標移上去可以看解壓縮後的大小。整包一起壓縮的封包（例如壓成 zip 的網頁版）也會拆開，每個檔案按照它在封包裡的位置分配壓縮後的大小，誤差約 40 KB，所以那裡的小檔案不必計較細微差別。

更新大小的估計看的是解壓縮後的檔案，因為商店和 Steam 不會把整個壓縮檔重送一次。請用壓縮檔比壓縮檔、資料夾比資料夾，否則會拿壓縮前後的大小互比。

成品資料夾裡的壓縮檔也會打開。要看壓縮過的封包內部時，會先解到暫存檔，看完就刪掉。

## 更新大小只是估計

Valve 的[文件](https://partner.steamgames.com/doc/sdk/uploading)說 Steam 會把檔案切成約 1 MB 的區塊，只傳舊版沒有的區塊，但沒有說明怎麼尋找相同的區塊，所以這裡給一個範圍：

- **低：** 舊區塊的內容搬到檔案的任何位置都找得到。
- **高：** 只有落在 1 MB 倍數的位置才找得到，所以插入點後面全部算新的。

兩個數字都是壓縮前的大小，也還沒有和真正的 Steam 上傳結果比對過。請以上傳時 Steam 顯示的數字為準。

## 測試過什麼

- **Godot 封包：** 用 Godot 3.1、3.3、3.5、3.6、4.2、4.3、4.5、4.6、4.7 實際匯出的檔案測過，每個檔案都符合封包裡記的檢查碼。
- **壓縮檔：** `.zip` 用 Pixelorama（Godot）、Daggerfall Unity 和 YARG（Unity）的公開下載檔測過，`.apk` 用 Pixelorama 測過，其他種類只用自製樣本。
- **內嵌在執行檔的封包、加密封包：** 只用自製樣本測過。
- **Unity `Editor.log`：** 用公開 repo 裡的真實紀錄測過。
- **Unity 和 Unreal 成品資料夾：** 還沒用真實成品測過，目前當一般資料夾讀取。

加密的封包不會解密。`.7z`、`.rar`、`.tar.gz` 這些格式不會打開。

## 授權

MIT。`testdata/godot-4.7` 是 Godot 官方示範專案的小型匯出檔，附有它自己的 MIT 授權。
