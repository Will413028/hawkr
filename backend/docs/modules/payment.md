# payment 模組行為規格

payment 是收款與付款的模組（ADR `docs/adr/2026-12-06-go-modular-monolith-consolidated.md` D2；依賴表只准它 import identity）。擁有收款帳戶（收款開通 ADR D28）與付款（§9）；移動與訂單層級對平（§10）、結果不明的收斂（§11）、退款（§12）、信用卡爭議（§14）；撥款對帳與手續費是 B10，進來時擴充這份規格。

## 子領域規格索引

本模組規格按子領域拆分為多份檔案，各節保留原本 `§N` 編號，改動時直接讀對應的子檔案：

| 子領域檔案 | 涵蓋主題 | 原始章節 |
|---|---|---|
| `backend/docs/modules/payment/accounts.md` | 範圍與公開面、收款帳戶、收款事件與 inbox、後台、事件 | §1 範圍與公開面、§2 收款帳戶、§3 收款事件與 inbox（D29）、§4 後台、§5 事件 |
| `backend/docs/modules/payment/charges.md` | 付款、移動與對平 | §9 付款、§10 移動與訂單層級對平 |
| `backend/docs/modules/payment/refunds.md` | 結果不明的收斂、退款 | §11 結果不明的收斂（ADR D68、計畫 D10）、§12 退款（計畫 3c；D4、D5 修訂、D10） |
| `backend/docs/modules/payment/internals.md` | 發布的讀取介面、鎖順序、已知限制、過渡期介面 | §6 發布的讀取介面、§7 鎖順序、§8 已知限制、§13 過渡期給舊服務的介面（計畫 B2 步驟 4） |
| `backend/docs/modules/payment/disputes.md` | 信用卡爭議 | §14 爭議 |
