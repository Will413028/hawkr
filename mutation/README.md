# mutation 驗收清單

一份清單對應一個計畫步驟（例如 `a3-10f-3c.json`）。每個 mutant 在 CI 的拋棄式 checkout 裡把一個檔案的 `old` 換成 `new`，再跑指定的測試；測試必須變紅（KILLED），代表這個行為真的被測試鎖住。

Go 的 mutant 可在開發機跑：在 repo 複本裡執行，`go-integration` 帶 `HAWKR_TESTDB_URL` 連本機已在跑的 Postgres，不起容器。最終依據是 `.github/workflows/mutation.yml`；結果出來之前，計畫的進度標「待 CI」。

清單是該步驟的一次性證據，不是回歸防線：CI 只在清單或 runner 變動時跑，之後測試被改弱不會被發現。步驟結案時刪掉清單，結果記在計畫的進度表，要重跑舊清單從 git 歷史取回；要長期守住的行為寫成一般測試或守門檢查。

## 什麼時候要寫

只有改到下列行為的步驟要附清單，其餘以一般測試為準：

- 金流：金額計算、收款、退款、撥款、記帳。
- 授權：誰能呼叫、誰擁有資源、賣家能力、看不到的內容。
- 鎖與併發：鎖順序、冪等、重試、同時寫入。
- 不變量：資料庫約束、狀態轉換、保全與刪除資料的條件。

依據是 2026-10 到 12 月的 CI 統計：`backend/docs/plans/2026-12-23-architecture-review-fixes/gates.csv`。

## 格式

```json
{"mutants": [
  {"id": "short-kebab", "stack": "website", "file": "website/features/report/report-logic.ts",
   "old": "exact text", "new": "replacement",
   "test": "features/report/my-reports.unit.test.ts hides the supplement button once the report has an outcome",
   "why": "一句話：這個 mutant 拿掉了什麼行為"}
]}
```

- `id`：清單內唯一。
- `file`：從 repo 根目錄起算的路徑。
- `old`：必須在 `file` 裡剛好出現一次，否則 `APPLY-FAILED`。可含換行與縮排（JSON 的 `\n`、`\t`），逐字比對。
- `new`：替換文字，可為空字串（刪除）。mutant 必須仍可編譯或載入：Go 的變數刪了之後不能變成未使用，要保留引用（否則 `BUILD-FAILED`）。
- `test`：測試選擇器，格式依 stack（下表）。`why` 必填。

## stack 與選擇器

| stack | 選擇器 | 實際執行（工作目錄） |
|---|---|---|
| `go-integration` | `<相對 backend 的套件目錄> <regex>` | `go test -json -count=1 -vet=off -tags integration ./<套件>/ -run '<regex>'`（`backend`，`GOWORK=off`） |
| `go` | 同上 | 同上但不帶 integration tag |
| `go:<模組目錄>`、`go-integration:<模組目錄>` | 同上，套件目錄改為相對該模組 | 同上，工作目錄改為 `<模組目錄>`（相對 repo 根目錄，例如 `backend/gateway`，`GOWORK=off`）；目錄必須存在且有 `go.mod`（`--validate` 檢查） |
| `website` | `<相對 website 的測試檔> [測試名稱]` | `pnpm exec <website/package.json 的 test:file script> <檔> --reporter=json -t '<名稱>'`（`website`；`test:file` 目前是 `vitest run --project unit`，`pnpm test` 也呼叫它。script 必須恰為 `vitest run --project unit`（或 `--project=unit`），前後不得有其他 token） |
| `admin` | `<相對 admin 的測試檔> [測試名稱]` | `<admin/package.json 的 test:file script> --test-reporter=tap [--test-name-pattern '<名稱>'] <檔>`（`admin`；`test:file` 目前是 `node --import tsx --import ./tests/setup/env.mjs --test`，`pnpm test` 也呼叫它，runner 讀 script 後直接以 node 執行；script 必須恰為 `node`、零或多組 `--import <specifier>`、`--test`，specifier 不得以 `-` 開頭或含 glob、shell 字元、空白）。`--test-name-pattern` 必須在檔案之前，放後面 node 會忽略並整檔照跑 |
| `ts-package:hawkr-api-ts`（只接受這個） | `<相對 packages/hawkr-api-ts 的測試檔> [測試名稱]` | `pnpm exec vitest run <檔> --reporter=json -t='<名稱>'`（該套件目錄） |
| `swift-package:HawkrKit`（只接受這個） | `<相對 ios/HawkrKit 的測試檔> <regex>` | `swift test --package-path HawkrKit --scratch-path .build/kit --force-resolved-versions --filter '<regex>'`（`ios`；CI 跑在 `macos-26`） |

- Go 的 regex 要錨定（`^TestX$`，子測試 `^TestX$/^sub$`）：前綴比對可能讓被擋下的 mutant 被誤判。
- admin 與 website 的 `test:file` script 必須是單純的 argv：不得含 `&&`、`;`、`|`、重導向、`$` 展開或 `VAR=value` 前綴，不是字串或不完全符合上述文法都是清單錯誤；文法刻意嚴格，兩支 script 要新增旗標時必須同步修改 runner 的文法（`--validate` 會在改動 package.json 的 PR 就擋下）。
- admin 的名稱是 regex；TAP 摘要 `# tests` 能分辨檔案層級通過但 selector 沒有測試的情形。
- Swift 的 regex 比對 `<測試 target>.<suite>/<測試>()`；XCTest 的測試不算數。
- website 一律只跑 `unit` project（vitest 設定的另一個 project 是 browser）；測試名稱是 `-t` 的子字串或 regex，要唯一對到預期變紅的測試。
- 每個 mutant 先在未改動的樹上跑一次同樣的測試作基準。Go 讀 `go test -json` 的 Test pass/fail actions；website 與 TS package 讀 Vitest JSON 摘要；Swift 讀 swift-testing 的 `Test run with N tests` 摘要（selector 沒對到測試時 `swift test` 仍以 0 結束，判為 `ERROR`；程序 crash 而沒有摘要也是 `ERROR`，不算 `KILLED`）；admin 讀 TAP 的 `# tests`、`# pass`、`# fail`。基準失敗，或沒有至少一個成功執行的測試時回報 `ERROR`，不把它當作 `SURVIVED` 或 `KILLED`。

## 結果

| 結果 | 意思 |
|---|---|
| `KILLED` | 測試變紅，符合預期 |
| `SURVIVED` | 測試仍綠：這個行為沒被測試鎖住，補測試或確認 mutant 無意義 |
| `APPLY-FAILED` | `old` 出現 0 次或多次（程式已變動，清單過期） |
| `BUILD-FAILED` | mutant 本身壞了（編譯、轉換失敗），不是測試擋下的，job 失敗；修 `new` |
| `TIMEOUT` | 超過 15 分鐘（含建置檢查），視為沒被擋下；逾時會殺掉整個行程樹 |
| `ERROR` | 基準測試失敗、selector 沒有成功執行任何測試，或指令無法啟動；job 失敗 |

mutant 套用後先檢查還能建置：Go 跑 `go test -c -o /dev/null [-tags integration] ./<套件>/`，Swift 跑 `swift build --build-tests`。建置檢查本身真的失敗才是 `BUILD-FAILED`，逾時是 `TIMEOUT`，無法啟動是 `ERROR`。website、admin、`ts-package` 沒有便宜的逐 mutant 編譯，改看測試輸出。admin（tsx／esbuild）失敗且含 `TransformError`、`Transform failed` 或 `SyntaxError` 同樣是 `BUILD-FAILED`。website 與 `ts-package` 看 vitest 輸出：失敗且含 `Transform failed`、`SyntaxError` 或 `Failed to parse source` 才是 `BUILD-FAILED`。其他沒有這些標記的失敗（含沒有測試摘要）算測試擋下（`KILLED`）。Go 測試帶 `-vet=off`（vet 失敗不該被算成 KILLED，建置仍由 `go test -c` 檢查），`-timeout` 設成 20 分鐘，比 runner 的 15 分鐘長。

mutant 的目標是 `*.sql` 檔，且同目錄有 `atlas.sum` 時，套用後 runner 會依 Atlas 的演算法重算並改寫該 `atlas.sum`（逐檔累加的 SHA-256，第一行是總雜湊），還原時一併還原。必要條件：整合測試建庫前先驗證 `atlas.sum`，不重算的話改 migration 的 mutant 一律先死在 checksum 檢查，migration 定義的約束（NOT NULL、CHECK、索引）就沒辦法被 mutation 驗證。這條規則只看「同目錄有 `atlas.sum`」，不針對特定清單。檢視或函式已被較新的 migration 重新定義時，`--validate` 失敗並指出該檔：舊定義改了也沒有作用。不呼叫 Atlas CLI：repo 內每個 `atlas.sum` 都由 Atlas 產生，`test_run.py` 逐位元組重現全部，Atlas 改格式時重新產生的檔會讓這個測試失敗；mutation job 因此不必另裝 Atlas。

每個選取的 mutant 都 `KILLED` 才算通過；摘要也寫進 job summary。

push 只跑該次推送改到的清單。上一次有 `ERROR` 或 `SURVIVED`、而修正沒有改到那份清單時，下一次 mutation 全綠不代表它被判定過：以 `gh workflow run mutation.yml --ref dev -f manifests="mutation/<步驟>.json"` 補跑，再標完成。

`--compile` 對每個 Go mutant 用 `go vet -overlay` 疊上改過的檔做型別檢查，不改工作樹、不跑測試，用來在推之前找出編譯不過的 mutant（常見原因：拿掉變數的唯一用處）；其他 stack（含 Swift）與非 `.go` 檔標 `SKIPPED`。`--changed-since <commit>` 只處理那之後新增或改過的 mutant。`--baseline` 只在未變異程式碼上執行清單裡的 selectors，不套用 mutant；按 stack 列出 `PASS` 與 `ERROR` 數並列出錯誤項，用於全清單 selector 盤點。

## 新增一份清單

1. 找出要驗的行為與鎖住它的測試名稱；`old` 取最小但唯一的片段。
2. 在 `mutation/<步驟>.json` 寫 mutant，不要為了讓 mutant 可被擋下去改測試或產品碼。
3. 本機做格式與編譯檢查（不執行測試）：`python3 scripts/mutation/run.py --validate mutation/<步驟>.json` 確認 `old` 恰好一次、測試檔存在；換成 `--compile` 確認改完還編譯得過。推的時候 pre-push 會對這次改到的 mutant 自動跑 `--compile`。
4. 推上去；push 與 PR 只跑這次改到的清單，runner 或 workflow 改了則全跑。`workflow_dispatch` 可用 `manifests` 輸入指定清單。
5. 清單過期（`old` 不再恰好一次、測試檔不見）由 repo-hygiene 的 `--validate` 步驟抓：repo-hygiene 沒有 path 條件，每次 push、PR 與每週排程都跑，所以改了被 mutate 的程式也會看到。
6. runner 的單元測試：`python3 -m unittest scripts/mutation/test_run.py`（repo-hygiene 也會跑）。
