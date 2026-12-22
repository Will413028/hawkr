# 步驟 1 技術試驗的結果

2026-12-22，本機 Xcode 27.2、Swift 6.4.2。拋棄式程式不進版控；下列指令足以重做。

| 項目 | 結論 |
|---|---|
| (a) 遠端 plugin 生成 | 成立 |
| (b) Swift 6 語言模式編譯 | 成立 |
| (c) 連線行為 | 四項都成立，但只對「真的 HTTP 層加假資料」測過，沒有對完整單體測 |
| (d) 生成量與編譯時間 | 59 檔、64,799 行、3.0 MB；乾淨編譯 87–113 秒 |
| (e) CI 的 `xcode-27` runner | 不可靠，改用 `macos-26`（Will 2026-12-23 同意） |
| (f) 傳遞依賴 | 共 16 個套件，6 個要釘回較早版本 |
| (g) OSV-Scanner 讀 `Package.resolved` | 成立 |
| (h) `--force-resolved-versions` | 部分成立：過期會失敗，缺檔不會 |

## a、d：生成

`api/.buf-version` 的 buf 1.50.0，外掛 `buf.build/apple/swift:v1.42.1`（`Visibility=Public`、`FileNaming=PathToUnderscores`、`include_imports: true`）與 `buf.build/connectrpc/swift:v1.2.3`（另加 `GenerateAsyncMethods=true`、`GenerateCallbackMethods=false`）。輸入是 `api/` 排除 `hawkr/admin`，加 `google/rpc/error_details.proto`。

```
./bin/buf generate   3.710 total
files/lines/bytes       59    64799 3012313
```

swift-protobuf 生成檔的首行是 `// DO NOT EDIT.`，現行 `check-no-comments.py` 的生成檔判斷不認得它（步驟 2b 已列）。

## b、d：編譯

`swift-tools-version: 6.0` 的 package，平台 iOS 26／macOS 26，零警告、零錯誤：

```
Build complete! (86.64 sec)
swift build --product probe  98.45s user 26.66s system 110% cpu 1:52.76 total
```

量測時同機有下載在跑，數字只當上限參考。

## c：連線

測試伺服器用單體的 `rpc.NewInterceptor` 與生成的 handler，資料寫死。起資料庫容器被本機規則擋下，所以對完整單體的驗證改在步驟 2a 的截圖驗收做。

```
GET /hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks al="en" ae="gzip" resp-enc="gzip" bytes=292
GET ok 40 產地直送 0
zh-TW -1 response.code: internalError error.code: invalidArgument fields: ["max_results"] msg: ["negative"] retry: []
zh-TW -2 response.code: unavailable error.code: resourceExhausted fields: [] msg: ["too many"] retry: [7]
refused: unavailable NSURLErrorDomain Code=-1004 details 0
```

步驟 3a 必須照做的兩點：

- 錯誤碼只讀 `response.error.code`。`response.code` 是由 HTTP 狀態推出來的，把 `invalid_argument` 變成 `internalError`、`resource_exhausted` 變成 `unavailable`；拿它分類會重試不該重試的請求。
- 沒收到回應時 `error.exception` 是 `URLError`，伺服器回的錯誤沒有，用它區分兩者。3a 的停止條件因此不會觸發。

## e：CI runner

暫時分支的 workflow，`runs-on: xcode-27`，選 `/Applications/Xcode_27.2.app`，啟動現成的 iPhone 17（iOS 27.2）：

```
Xcode 27.2 ／ Apple Swift version 6.4.2
Status=4294967295, isTerminal=YES, Elapsed=01:33.   （模擬器冷啟動）
boot 步驟 success：15:05:22 → 15:08:40
```

- 排隊：兩次 run 從建立到開始各約 10 分鐘（14:43:21→14:53:25、14:55:03→15:05:08）。只有兩個樣本。
- 選模擬器要指定 runtime `iOS-27-2` 與裝置名稱。映像另有只給 iPhone Duo 用的 `iOS-27-2-iPhone19-4`，取「最後一個 iOS runtime」會選到它並以 code 403 失敗（第一次 run 因此紅）。
- 正式 CI（run 51108941926）三次都等 15 分鐘後被取消，訊息是 `The job was not acquired by Runner of type hosted even after multiple attempts`；同樣回報見 actions/runner-images #15291。
- 改用 `macos-26`、Xcode 26.6、iOS 26.5（run 51116555123）：排隊 11 分鐘，`make check` 5 分 06 秒、`make ui-test` 6 分 52 秒，都通過。只有一個樣本，它也可能缺機器。
- 步驟 2a 因此只在 `ios/**`、`api/**` 與自身 workflow 改動時觸發。

## f：套件清單（Will 2026-12-22 同意）

四個直接依賴加 12 個傳遞依賴。預設解析會拿到 6 個發佈未滿兩週的版本（GTMAppAuth 6.1.0、swift-collections 1.7.8、swift-nio 2.106.1、swift-nio-http2 1.47.0、swift-nio-ssl 2.39.1、swift-system 1.9.1），已用 `swift package resolve <套件> --version <版本>` 釘回下表版本，解析成功、OSV-Scanner 沒有已知弱點；含兩個登入 SDK 的 iOS 編譯還沒跑，留給步驟 2a。

| 套件 | 版本 | 發佈日 | 誰帶進來 |
|---|---|---|---|
| `connectrpc/connect-swift` | 1.2.3 | 2026-05-21 | 直接 |
| `apple/swift-protobuf` | 1.42.1 | 2026-12-02 | 直接 |
| `google/GoogleSignIn-iOS` | 10.1.0 | 2026-10-23 | 直接 |
| `line/line-sdk-ios-swift` | 5.18.0 | 2026-12-01 | 直接 |
| `apple/swift-nio` | 2.105.3 | 2026-12-01 | connect-swift |
| `apple/swift-nio-http2` | 1.46.1 | 2026-11-23 | connect-swift |
| `apple/swift-nio-ssl` | 2.37.8 | 2026-11-26 | connect-swift |
| `apple/swift-atomics` | 1.3.1 | 2026-06-23 | connect-swift |
| `apple/swift-collections` | 1.7.7 | 2026-11-30 | connect-swift |
| `apple/swift-system` | 1.9.0 | 2026-11-12 | connect-swift |
| `openid/AppAuth-iOS` | 3.1.0 | 2026-12-03 | GoogleSignIn |
| `google/app-check` | 12.1.0 | 2026-11-10 | GoogleSignIn |
| `google/GTMAppAuth` | 6.0.0 | 2026-08-28 | GoogleSignIn |
| `google/gtm-session-fetcher` | 5.3.1 | 無 release，commit 2026-08-04 | GoogleSignIn |
| `google/GoogleUtilities` | 8.1.6 | 2026-12-03 | GoogleSignIn |
| `google/interop-ios-for-google-sdks` | 101.0.0 | 無 release，commit 2024-12-06 | GoogleSignIn |

connect-swift 的 `Connect` 產品不連結 swift-nio 系列（只有 `ConnectNIO` 用到），它們會被下載與鎖定，但不進 App。

## g：弱點掃描

OSV-Scanner 2.7.0（`supply-chain.yml` 的版本）讀到 16 個套件、沒有已知弱點。反例：把 swift-nio-http2 改成 1.19.0，回報 8 個弱點，證明不是默默略過。

## h：禁止自動更新

```
resolved 與 manifest 一致：exit 0
manifest 改了、resolved 沒跟上：error: an out-of-date resolved file was detected …  exit 1
沒有 Package.resolved：exit 0
```

缺檔不會失敗，所以 `make check` 要另外確認兩份 `Package.resolved` 都在版控內。
