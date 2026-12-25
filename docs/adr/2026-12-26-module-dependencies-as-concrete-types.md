# 模組對外的依賴寫具體型別，循環由編譯器拒絕

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-26）；取代 `docs/adr/2026-12-26-module-dependencies-declared-by-assembly-functions.md`；修訂 `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` 的反向 port（保留 2 條改成 0 條）與 `docs/adr/2026-12-22-coupon-membership-and-crm-stats-read-ordering.md` 的「coupon 定義 port」（改成呼叫端帶入） |
| 領域 | architecture |
| 日期 | 2026-12-26 |
| 影響範圍 | `backend/internal/modules` 全部模組、`backend/internal/app`、`backend/internal/arch` |

## 脈絡

- 模組對外的 `Deps` 多半是介面或函式，由 `internal/app` 填入實作，所以接線可以形成編譯器看不到的循環。架構審查找到的循環都是這一種。
- 從外面補檢查試過兩種。追蹤值的流向：兩輪審查各找到約 9 種繞法。組裝函式：同一個依賴要宣告兩次，再用約 400 行檢查比對，而且會誤報正常寫法。
- 錯在前提：對外的 `Deps` 不必是介面。

## 決策

- 模組對外的 `Deps`、建構函式與匯出方法的參數，只准用允許清單內的型別：提供者模組的具體型別、資料型別、時鐘與產生 ID 的函式。沒列到的一律失敗。
- 依賴因此就是 import：反向依賴會編譯失敗，依賴表由既有的 import 檢查守住。
- 外部供應商（金流、語言模型、圖片生成、物件儲存、推播、寄信、公司登記查詢）也用具體型別：由擁有介面的套件提供一個不公開內容的型別，只能用它自己的建構函式做出來（正式連線、開發用替身、停用）。外面不能塞自訂實作。
- 匯出方法不收函式。串流改成回傳可逐筆讀取的結果。唯一例外是 `delegation` 的 `DelegatedRead`、`DelegatedWrite`：它們要把呼叫端的動作包在授權與稽核的同一個交易裡，只准 `internal/httpapi` 呼叫；它在所有模組之上，不會形成模組循環。
- 介面留在使用端模組內部，供自己的測試替換；轉接器搬進使用端。
- 事件的訂閱方依賴發布方，訂閱直接寫模組的處理方法，不寫閉包。`payment` 對 `StoreClosed`、`StoreReopened` 的訂閱改成 `seller` 在同一個交易直接呼叫。必須有人接的事件（`PublishRequired`）方向同樣由 import 看見；另有測試確認每個指名的訂閱都有接上，這是查漏接，不是依賴的例外。
- `coupon`→`ordering` 消除：買家在哪些店消費過，由呼叫端先問 `ordering` 再帶入；`coupon` 不查證，也不另存。漏帶時買家被拒，不會多發券。
- `social`→`delegation` 消除：代行排程到點的工作歸 `delegation`；它先請 `social` 鎖住貼文並判斷狀態，再查授權，然後請 `social` 發布或取消。
- `buyer`→`catalog`、`seller`→`catalog` 是暫時例外，在搬移資料歸屬時消除；之後沒有任何反向依賴。

## 替代方案

- 組裝函式：改動較小，但循環靠自寫檢查，不是編譯器。
- 介面與轉接器放進每個模組的接線子套件：編譯器仍看不到循環，且多約 20 個套件。
- 只查 import：看不到經注入形成的循環。
- dig／fx：新增外部套件，接線錯誤延到啟動時才出現。
- `coupon` 自己存一份消費紀錄：`2026-12-22` 的 ADR 已否決同樣的複本，要維護同步與重建。

## 代價

- 和 Go「介面放在使用端」的建議有部分出入：介面仍在使用端，但外部不能替換。換來的是依賴方向由編譯器守住。
- 外部測試不能直接塞假物件，要改用真的模組，只在供應商處放假物件。
- 新增供應商實作要改擁有它的套件，不能從外面注入。
- `DelegatedRead`、`DelegatedWrite` 收的函式由 import 規則限制呼叫端，不是由編譯器看出來源。
