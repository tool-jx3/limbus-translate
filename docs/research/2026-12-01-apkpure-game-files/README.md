# 從 APKPure 的 Android 安裝檔取得遊戲檔案

2026-12-01。依據是 APKPure 上的 Android 版 1.120.0（版本代碼 501，2026-11-26 的更新），部分項目另外用 1.119.1 與 1.119.0 對過。**這份報告不改任何譯文與程式。**

起因是要自己取得官方語言包網址裡的 token，不再依賴第三方的狀態 API（做成了另一個專案 [limbus-token](https://github.com/tool-jx3/limbus-token)）。過程中確認：**不需要安裝遊戲、不需要任何帳號，就能從 APKPure 讀出 Android 安裝檔裡的個別檔案，每次只抓幾十萬到一百萬位元組**。這一份記下取得的方法、包裡有什麼、哪些對這個專案的研究有用、哪些還是只能從 Windows 版取得。

讀檔案用的腳本在 [method/apkfiles.py](method/apkfiles.py)。

## 結論

1. **token**：語言包網址的 token 在 Android 版裡，而且和 Steam 版相同（三次更新都對過）。位置是資源包裡的 `TextAssetPatchConfig`，也就是 [10-assets.md](../2026-11-15-game-text-logic/10-assets.md) 第 1 節那個物件。
2. **程式的字串常值**：Android 版的 `global-metadata.dat` 是標準格式，**沒有加密**，37,572 個字串常值抓不到 1 MB 就能全部讀出來。Windows 版的要先用 `md_decrypt.py` 解密，而且要有遊戲檔案。
3. **取代不了 Windows 版的地方**：
   - 程式本體是 ARM64 的 `libil2cpp.so`，而且程式碼區段在檔案裡不是明文的機器碼（app 有加殼保護），不能反組譯。這份研究不處理這層保護。
   - 靜態資料包不在安裝檔裡。
   - 介面資源（Windows 版的 `resources.assets`）在 Android 版拆成兩千多個以雜湊命名的檔，現有的 `unityres.py` 沒有試過能不能讀。
4. **來源是第三方的鏡像站**。APKPure 不是官方，也曾經散布被改過的 app。這裡只讀位元組，不安裝也不執行；拿來當依據的 token 另外對官方 CDN 驗證過。其他讀到的內容沒有官方來源可以對照，引用時要註明出處是 APKPure 的 Android 版。

## 1. 怎麼取得

### 版本清單

`GET https://api.pureapk.com/m/v3/cms/app_version?hl=en-US&package_name=com.ProjectMoon.LimbusCompany`，標頭 `x-cv: 3172501`、`x-sv: 29`、`x-abis: arm64-v8a`、`x-gp: 1`（與 [EFForg/apkeep](https://github.com/EFForg/apkeep) 相同）。

- 回應是二進位（protobuf），每個版本一段，以 `version_list` 開頭。回了 40 段，最舊到 1.105.0。
- 每段有下載網址 `https://download.pureapk.com/b/XAPK/<id>?…`。網址最後一個參數 `c` 的末段是 base64，解開是 `dev=Project Moon&t=xapk&s=<檔案大小>&vn=<版本名稱>&vc=<版本代碼>`。
- 每段有三個日期：app 在 APKPure 建立的日期、這個版本的日期、網址的有效期限（查詢時間加兩天）。
- 同一個版本代碼可能有兩段：看過的一組（494）是不同 CPU 架構的包（`arm64_v8a` 與 `armeabi_v7a`），兩個包裡的資源包大小相同、token 相同。
- Python `urllib` 預設的 User-Agent 會被回 403；curl、Go 的預設值與自訂的名稱都可以。

### 只讀需要的部分

下載網址回 302 到 `data.winudf.com`，那裡支援 HTTP Range（不接受 HEAD）。

- 下載到的是 XAPK：一個 zip，裡面放三個 APK，APK 本身也是 zip。
- **外層 zip 沒有壓縮（stored）**，所以裡面的 APK 可以在原地當成 zip 讀：先讀外層的目錄，算出 APK 的位置，再讀 APK 的目錄，最後只抓要的那個檔。
- 資源包裡的檔也幾乎都沒有壓縮（3,419 個裡 3,414 個），可以直接抓任意一段。主程式 APK 裡多數是壓縮的（249 個裡 79 個），壓縮的檔只能從頭讀，但可以讀到夠了就停。

實測的流量（整包是 1,479,063,764 位元組）：

| 做什麼 | 抓了多少 | 請求數 |
|---|---|---|
| 列出三個 APK 的全部檔名與大小 | 606,690 | 12 |
| 讀出 `TextAssetPatchConfig`（860 位元組的檔） | 451,225 | 8 |
| 讀出全部字串常值（`global-metadata.dat` 的前 127 萬位元組） | 941,273 | 11 |

### 什麼時候有新版本

APKPure 比官方晚一點。`limbus-token` 研究時量到的三次更新（UTC）：

| 版本 | 原本的狀態 API 記的 token 時間 | APKPure API 的版本日期 | 檔案的最後修改時間 |
|---|---|---|---|
| 1.120.0（11-26） | 02:52:27 | 03:06:58 | 03:51:23 |
| 1.119.1（11-19） | 02:48:24 | 03:03:35 | 03:06:15 |
| 1.119.0（11-12） | 02:54:23 | 02:38:47 | 沒有量 |

- 1.119.0 在 API 上另有一段，日期是 11-13 01:22:53，檔案的最後修改時間是 11-13 01:24:05：同一個版本隔天又上架了一個檔。上面讀出 token 的是這一個。
- 狀態 API 的時間沒有標時區，看起來是 UTC（推定）。
- 新版本「已經列在 API、但檔案還沒放好」的那段時間下載會回什麼，沒有看到過。`limbus-token` 的做法是核對檔案大小與 API 列的相同才採用。

## 2. 包裡有什麼

XAPK 的五個項目：`com.ProjectMoon.LimbusCompany.apk`（33.9 MB）、`config.arm64_v8a.apk`（68.4 MB）、`UnityDataAssetPack.apk`（1,376.7 MB）、`icon.png`、`manifest.json`。

**主程式 APK**（249 個檔，解開 97.7 MB）：

| 檔案 | 大小 | 說明 |
|---|---|---|
| `assets/bin/Data/Managed/Metadata/global-metadata.dat` | 48,661,452 | 標準格式，見第 3 節 |
| `assets/bin/Data/globalgamemanagers` | 12,618,228 | |
| `assets/bin/Data/globalgamemanagers.assets.split0`～`9` | 10,114,568 | 每 1 MiB 切一個檔 |
| `assets/bin/Data/level0`、`sharedassets0.assets.split0`～`6` | | 只有第一個場景在這裡 |
| `assets/AppSealing/*`、`assets/sealed1.dex`、`sealed2.dex` | | 加殼保護（AppSealing）的檔，沒有看內容 |

**架構 APK**（25 個檔）：`lib/arm64-v8a/libil2cpp.so`（195,302,144 位元組）、`libunity.so`、fmod 與 Firebase 的函式庫。

**資源包**（3,419 個檔）：

| 檔案 | 個數 | 大小 | 說明 |
|---|---|---|---|
| `assets/bin/Data/<32 個十六進位字元>` | 2,837 | 671 MB | Unity 的序列化檔，一個資源一個檔；`TextAssetPatchConfig` 是其中一個 |
| `assets/bin/Data/<32 個十六進位字元>.resource` | 4 | 114 MB | |
| `assets/bin/Data/level1`～`15`、`sharedassets1`～`15.assets` | | 約 570 MB | 大的切成 `.split*` |
| `assets/aa/catalog.bin` | 1 | 6,188,840 | Addressables 的目錄（二進位格式） |
| `assets/aa/settings.json` | 1 | 4,164 | Addressables 的設定，見第 3 節 |
| `assets/aa/<a 開頭的 token>/*.bundle` | 3 | 14 MB | `fmodtitle_s1_0`、`addressablefonts`、`scriptableobject_s1_0` |

和 Windows 版（[10-assets.md](../2026-11-15-game-text-logic/10-assets.md) 開頭列的檔案）的差別：

- 沒有叫 `resources.assets` 的檔。Windows 版放在那裡的資源，在這裡是那兩千多個以雜湊命名的檔（推定：`TextAssetPatchConfig` 在 Windows 版的 `resources.assets` 裡，在這裡是其中一個雜湊檔名的檔）。
- 場景檔是 `level0`～`15`，Windows 版 2026-11-12 是 `level0`～`8`。是平台不同還是版本不同，沒有確認。
- 安裝檔裡只有 3 個 bundle。其餘的（含靜態資料包）是遊戲啟動後才下載的。

## 3. 讀出來確認過的內容

### `TextAssetPatchConfig`

資源包的 `assets/bin/Data/b7795fcd99db8fe4c8b47c611c67639a`，860 位元組。1.119.0、1.119.1、1.120.0 三個版本都是這個檔名。裡面的字串（照順序）：

| 字串 | 對應 [10-assets.md](../2026-11-15-game-text-logic/10-assets.md) 第 1 節 |
|---|---|
| `TextAssetPatchConfig` | 物件名稱 |
| `Assets/Resources_moved/StaticData/static-data` | 那一節沒列 |
| `Assets/Resources_moved/Localize` | `_localizeDataPath` |
| `Assets/Sound/FMODBuilds`、`Asset/Bank` | 那一節沒列（音效） |
| `https://downloadcommon.limbuscompanycdn.org/l20261126_CyAvkL3PNEtM8xcoews6` | `_remoteUrlLocalize` |
| `https://downloadfmod.limbuscompanycdn.org/f20261126_L5cWdTOpjwgakDkvp30w` | 那一節沒列（音效的下載位置） |
| 兩個 base64 字串（32 與 16 位元組） | 推定是加密的靜態資料用的金鑰，與 `LocalizePatchInfo.json` 裡那一組同性質；和文字檔無關，這份報告與腳本都不記錄 |
| `Assets/Resources_moved/StaticData_Encrypted/static-data` | 那一節沒列 |
| `Assets/Sound/FmodPatchInfo.json` | 那一節沒列 |
| `Assets/LocalizePatch/LocalizePatchInfo.json` | `_localizePatchInfoFilePath` |

- **token 和 Steam 版相同**（確認）：1.120.0 是 `l20261126_CyAvkL3PNEtM8xcoews6`，1.119.1 是 `l20261119_4Eq_wJ8_ZGT2-Y1MVwFc`，1.119.0 是 `l20261112_5pAcdxbyP1RC08yIrdPw`，都等於 `raw` 分支同一週 `meta/source.json` 記的 token。
- 欄位名稱在這個檔裡看不到（序列化檔只存值），上表的對應是依字串內容推定的。`_patchMode`、`_localizeLoadMode` 這兩個數值欄位沒有另外解讀。
- 靜態資料的兩個路徑是新看到的線索。照語言包的做法猜了五個網址（`<base>/Assets/Resources_moved/StaticData/static-data`、加 `.zip`、加 `.json`，以及 `StaticData_Encrypted` 的兩個），**都回 404**。靜態資料是不是也能從這台主機拿到，沒有結論。

### Addressables 的設定

`assets/aa/settings.json` 指出 Android 版的遠端目錄在 `https://downloadaos.limbuscompanycdn.org/a20261126_WDCc-q7vzPmE9ozQ4sgj/catalog_S1.hash`。

- Windows 版的目錄網址是 `s<日期>_…`（[10-assets.md](../2026-11-15-game-text-logic/10-assets.md) 的補正），Android 是 `a<日期>_…`，主機也不同。所以 bundle 是各平台一份，語言包（`downloadcommon`、`l…`）與音效（`downloadfmod`、`f…`）是共用的。
- 這台主機沒有連過，不知道它對非遊戲的請求是不是也回 403。
- 安裝檔裡的 `catalog.bin` 沒有解析。

### `global-metadata.dat` 沒有加密

- 開頭是 IL2CPP 的標準識別碼 `AF 1B B1 FA`，版本 39；Windows 版同一個檔要先解密（`md_decrypt.py`）。
- 檔頭之後是字串常值的索引（位移 380，37,573 個 4 位元組的項目，最後一個是結尾）與內容（位移 150,672，1,117,237 位元組）。內容是明文的 UTF-8：37,572 個常值，5,915 個含韓文。
- 找得到 Windows 版報告裡出現過的常值：`/localize_{0}.zip`、`RemoteLocalizeFileList`、`ko-KR`；另外有 `Assets/Resources_moved/LocalizePatchInfo.json`。
- **只確認了檔頭與字串常值這一段**（檔案前 127 萬位元組）。後面的型別、方法名稱等表格沒有讀，不知道是不是同樣沒有加密。
- Android 與 Windows 的程式是同一份原始碼編出來的（推定），但平台專用的部分會不同：這裡找不到 `Lang/`（自訂語言包的資料夾，可能在 Android 版是另一種組法，也可能沒有這個功能）。拿 Android 的常值推論 Windows 版的行為時要留意。

### `libil2cpp.so` 的程式碼不是明文

架構 APK 的 `lib/arm64-v8a/libil2cpp.so`（195,302,144 位元組，ELF、AArch64）。在 `.text` 與 `il2cpp` 兩個程式碼區段各取四個 4 KiB 的區塊檢查：不是高亂度的資料（解不出任何一道 ARM64 指令），就是整塊填零。也就是說，程式碼在檔案裡是被保護起來的，要到執行時才還原；主程式 APK 裡有加殼保護的檔（`assets/AppSealing/*`）。

- 所以沒有、也不打算做 ARM64 版的反組譯腳本：那需要先解開這層保護，不在這份研究的範圍內。
- `global-metadata.dat` 的字串常值是明文（上一節），不受影響。
- 檢查完就刪掉了下載的檔，沒有保留。

### 不需要 token 的版本資訊

資源包的另一個檔裡有 `https://downloadcommon.limbuscompanycdn.org/serverinfos_nRtXsw5JLHS4z5PsiNio.json`（確認可以直接下載）。內容是各平台目前上線的版本：2026-12-01 時 `android`、`ios`、`windows` 的正式服都是 `1.120.0`，審核服是 `1.120.1`。裡面沒有 token，但可以用來判斷有沒有新版本。檔名裡那一段會不會換，沒有確認。

## 4. 對這個專案的用處

| 研究要的東西 | 現在怎麼取得 | 能不能改從 APKPure |
|---|---|---|
| 語言包的 token | 第三方的狀態 API（`LIMBUS_STATUS_URL`） | **可以**。已做成 `limbus-token`，輸出同格式的 JSON |
| 程式的字串常值（`lit.py`） | Windows 版的 `global-metadata.dat`，要解密 | **可以**，而且能放進 CI：`apkfiles.py literals`。例如遊戲更新後檢查 `/localize_{0}.zip` 這類常值還在不在 |
| 下載設定（`TextAssetPatchConfig`） | Windows 版的 `resources.assets`（`unityres.py`） | **可以**：`apkfiles.py config`，但只有字串值 |
| 反編譯、反組譯（`lift.sh`、`who.py`、`disasm.py`、`fingerprint.py`） | Windows 版的 `GameAssembly.dll` | **不行**。Android 是 ARM64 的 `libil2cpp.so`，它的程式碼區段不是明文（見第 3 節）；這類分析繼續用 Windows 版 |
| 樣式表、換行規則、靜態標籤（`unityres.py`） | Windows 版的 `resources.assets`、場景檔 | **沒有試**。資料應該在那兩千多個雜湊檔名的檔與 `level*`、`sharedassets*` 裡，但不知道哪個檔是哪個資源，`unityres.py` 也沒有對這種配置跑過 |
| 靜態資料包（`staticdata.py`、劇情檔順序） | 本機遊戲的快取 | **不行**。安裝檔裡沒有；遠端的位置在沒解析的 `catalog.bin` 裡，主機也沒有試 |
| 官方檔案清單、語音表、清冊 | 官方 CDN（`lct fetch`） | 不需要，原本就不用遊戲檔案 |

最直接的用處是前兩項：token 不再依賴別人的服務；字串常值可以在沒有遊戲檔案的環境裡定期檢查。

## 5. 沒有確認的事

- APKPure 上的檔是不是和 Google Play 的完全相同。沒有官方來源可以對照；唯一有獨立佐證的是 token（官方 CDN 認得，而且和 Steam 版相同）。
- `global-metadata.dat` 字串常值以外的部分。
- `libil2cpp.so` 只取樣檢查了程式碼區段的八個區塊，沒有看其他區段。
- Android 版程式和 Windows 版在文字處理上有沒有差別。這份報告沒有讀任何程式邏輯。
- 那兩千多個雜湊檔名的檔各是什麼資源。只認出 `TextAssetPatchConfig` 一個，以及含 `serverinfos` 網址的一個。
- `catalog.bin` 的內容，以及 `downloadaos.limbuscompanycdn.org` 能不能從遊戲以外下載。
- APKPure 的 API 與下載端之後會不會改格式、擋自動化的請求或下架這個 app。這些都不是公開承諾的介面。

## 6. 方法

腳本只用 Python 標準函式庫，會連 `api.pureapk.com`、`download.pureapk.com`、`data.winudf.com`：

```bash
python3 -I method/apkfiles.py versions
```

```bash
python3 -I method/apkfiles.py list -o <資料夾>
```

```bash
python3 -I method/apkfiles.py config
```

```bash
python3 -I method/apkfiles.py literals -o literals.jsonl
```

```bash
python3 -I method/apkfiles.py get UnityDataAssetPack.apk assets/aa/settings.json -o settings.json
```

- 都可以加 `--version <版本代碼>` 指定版本（放在子指令前面，例如 `--version 494 config`）；不加就是最新的。
- `list -o` 把每個 APK 的完整檔名清單寫成 `<APK 名稱>.tsv`。
- `literals` 每行輸出一個 JSON 字串。
- `get` 加 `--head N` 只讀檔案開頭至少 N 位元組（壓縮的大檔只能這樣讀一部分）。
- `config` 不印那兩個金鑰性質的字串，只印長度。
- 讀到的檔案大小和 API 列的不同時直接停下（表示拿到的不是列出的那個檔）。

下載到的東西不放進版控。腳本不安裝、不執行任何抓到的檔案。

## 相關

- [limbus-token](https://github.com/tool-jx3/limbus-token)：用同樣的方法定期取得 token 的專案；它的 `docs/` 有為什麼不用 Steam 與 Google Play 的紀錄。
- [10-assets.md](../2026-11-15-game-text-logic/10-assets.md)：Windows 版的下載設定與網址。
- [method/README.md](../2026-11-15-game-text-logic/method/README.md)：反編譯與資源檔的腳本，需要 Windows 版的遊戲檔案。
