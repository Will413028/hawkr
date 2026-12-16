# 行動端：只做 iOS、以 Swift 重寫成一支買賣合一的 App，Flutter App 立即凍結

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-06） |
| 領域 | frontend |
| 日期 | 2026-12-06 |
| 影響範圍 | `buyer-app/`、`seller-app/`、`packages/hawkr_*`（Dart）、`api/` 生成端、`backend/cmd/uitext-gen`、twaddr 生成、`.github/workflows/`、`backend/docs/plans/2026-09-24-go-modular-monolith.md`「模組完成的定義」 |
| 相關 | ADR `2026-09-26-external-contract-protobuf-connect.md`、`2026-10-30-identity-self-hosted-federated-login.md`、`2026-10-17-multi-locale-architecture.md`、`2026-09-27-app-version-gate-shared-package.md` |

## 脈絡

需求（Will 2026-12-06）：不再做 Android。現況是兩支 Flutter App（buyer、seller），共用 5 個 Dart 套件；主計畫把「前端改用生成的 client」列進模組完成的定義，每搬一個模組兩支 App 都要跟著改接線。

seller-app 盤點（2026-12-06，`rg` 與目錄結構，未逐頁讀流程）：約 7.9 萬行，order 13.7k、seller 13.7k（KYC、停權申訴）、product 11.1k、post 10.1k，其餘 coupon、customer、dashboard、procurement、wallet、report 等；沒有響鈴、常亮或常駐接單，背景模式只有 `remote-notification`、`fetch`，訂單狀態靠靜默推播。auth、chat、notification、settings、review、app_update、media 七個模組兩支 App 各寫一份。

約束：

- 外部：只有一位開發者。
- 外部：iOS 建置需要 macOS runner（GitHub Actions 標準 runner，public repo 免費但排隊與時間較長）。
- 繼承：系統從未上線，App 舊版相容不是約束（根目錄 `AGENTS.md`）。現在仍成立。
- 繼承：`api/` 是對外契約唯一來源，client 不放自己的生成碼。現在仍成立，Swift 端照樣適用。

## 考慮過的方案與決策

| 題目 | 決策 | 沒選的方案與理由 |
|---|---|---|
| D1 平台與技術 | 只做 iOS，用 Swift（SwiftUI）重寫 | 保留 Flutter、只停 Android：成本最低，但 Will 不打算再維護 Dart，且要的是原生 iOS 體驗；Flutter 雙平台（跨平台業界基準）：需求就是不做 Android，跨平台的主要好處消失 |
| D2 App 數量 | 買賣合一的一支 App，賣家中心是獨立的導覽區塊 | 兩支 App（Uber Eats／Uber Eats Manager 的做法）：適用於賣家需常駐接單、使用者與買家不重疊；盤點顯示沒有常駐需求，單人維護兩支 App 與兩份審核的成本不值得。業界合一的例子：蝦皮主 App 的「我的 → 開始販售／我的商店」（另有給重度賣家的 Seller Centre App，動作與主 App 同步；[BigSeller 2025-09](https://www.bigseller.pro/blog/articleDetails/3792/shopee-seller-centre-app.htm)）；拆開的例子：[Uber Eats Manager](https://apps.apple.com/app/id1513643071) |
| D3 Flutter 的處置 | 立即凍結：不再修改、不再為它跑 CI；讀它當「App 需要哪些資料」的規格 | 持續改到 Swift 版完成：接線工作在 Swift 重寫時整份丟掉 |
| D4 主計畫的模組完成定義 | 「前端改用生成的 client」只限 website、admin；App 專用路徑（Bearer、分段續傳）由後端 Connect integration 測試涵蓋；設計 proto 時逐一讀該模組的 Flutter 畫面與 model 列出欄位需求 | 照原定義：與 D3 矛盾 |
| D5 共用程式 | Dart 套件改成一個 Swift Package；Connect client 用 connect-swift，`api/` 加 Swift 的 `buf.gen.yaml`；`uitext-gen`、twaddr 生成器加 Swift 輸出，drift 檢查一併延伸 | App 內手寫：違反「client 不放自己的生成碼」與文案目錄的同源規則 |

## 理由與代價

- 取得：只維護一個平台、一支 App、一份共用程式；重構期間不再花工夫在注定丟掉的 Flutter 接線上。
- 代價：Swift 版完成前沒有能用的 App；舊 REST 隨模組搬遷刪除後，Flutter App 會壞。作品集需要 demo 時，以凍結當下的 tag 建置舊版。
- 代價：失去「接 App 時才發現契約問題」的回饋（例如 UUID 被 `int.tryParse` 變成 0、地址 ID 用 int），改由 D4 的 proto 設計前盤點補上。
- 代價：失去 Android 使用者。上線前沒有使用者，現在不是約束。

## 撤銷條件

- 需要 Android 使用者（例如目標市場或合作對象要求）。
- 出現賣家需常駐接單的需求（響鈴、平板常駐），重新評估 D2。
- Swift 重寫長期不開工，凍結的 App 成為作品集缺口：重新評估 D3。

## 後續

- 主計畫「模組完成的定義」的 client 條目已改（D4）。
- 把計畫中以 buyer-app、seller-app 為觸發的延後項改成「Swift 重寫時處理」或刪除。
- 停掉 `buyer-ci.yml`、`seller-ci.yml` 與 `dart-packages.yml` 的 Flutter 範圍，打凍結 tag。
- Swift 重寫以 phase-plan 規劃。

## 修訂：Flutter 從 dev 刪除，生成器與檢查不再產出 Dart（2026-12-06，Will 決定）

原決策段保留歷史。D3 原本把兩支 App 與 Dart 套件留在 dev 上凍結，生成器照常產出 Dart。留著的代價是後端重構仍要維護 Dart 生成物，OSV 掃描與 Dependabot 也會持續替凍結的 lockfile 開工單；這些都是為了不會再改的程式付出的成本。

- `buyer-app/`、`seller-app/` 與 `packages/hawkr_api`、`hawkr_auth`、`hawkr_app_update`、`hawkr_twaddr`、`hawkr_ui_text` 從 dev 刪除；完整版本在 tag `flutter-freeze-2026-12-06`，設計 proto 時用 `git show flutter-freeze-2026-12-06:<路徑>` 讀（取代 D3「讀它當規格」的位置，D4 的做法不變）。
- `uitext-gen`、twaddr、image preset、CodeMeta 的生成器不再輸出 Dart；`api/` 不再有 Dart 的 `buf.gen.yaml`；mutation runner 不再接受 `flutter:`、`dart-package:` stack，含這些 stack 的清單項目刪除。
- website 的 design token 檢查只比對 Web CSS，`contrast.py` 只檢查 website 與 admin。
- Dependabot 的 pub 項目、OSV 基準的 RubyGems 項目（只來自 App 的 `ios/Gemfile.lock`）刪除。
- 沒選的方案：檔案留在 dev、只拿掉生成與檢查。OSV 與 Dependabot 仍要另外排除這些目錄，Dart 生成物也會逐漸過期，留著的檔案反而會誤導讀者。
