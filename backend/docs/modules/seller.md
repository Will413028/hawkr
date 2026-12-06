# seller 模組行為規格

本文是單體 `seller` 模組行為的唯一來源。店家業務身分與店家 profile 的擁有者；涵蓋申請開店、入駐同意、profile、logo 與封面、店家封鎖、措施與停權、治理（通報、案件、認定、申訴）、KYC、運費設定、關店與清理、商家名單、商品瀏覽數、能力與刪帳參與者。

## 子領域規格索引

本模組規格按子領域拆分為多份檔案，各節保留原本 `§N` 編號，改動時直接讀對應的子檔案：

| 子領域檔案 | 涵蓋主題 | 原始章節 |
|---|---|---|
| `backend/docs/modules/seller/overview.md` | 概覽、開店申請、Profile 與封鎖 | §1 範圍與公開面、§2 申請開店與店家身分、§3 店家 profile、logo 與封面、§4 店家封鎖 |
| `backend/docs/modules/seller/measures.md` | 措施、停權、終止合作與生效判定 | §5 措施與停權、§6 終止合作、§17 後台店家清單與措施生效中的定義 |
| `backend/docs/modules/seller/governance.md` | 治理（通報、案件、主管機關來函、佐證） | §7 治理：通報與案件、§8 主管機關來函與案件詢問、§9 佐證與 media 引用 |
| `backend/docs/modules/seller/lifecycle.md` | 能力與權限、關店清理、可曝光公告、刪帳 | §10 能力與權限、§11 關店、恢復營業與兩段清理、§12 可曝光公告、§22 刪帳參與者 |
| `backend/docs/modules/seller/kyc.md` | KYC 認證與收款帳戶邊界 | §13 KYC 認證、§14 收款帳戶與舊通知的邊界 |
| `backend/docs/modules/seller/operations.md` | 商家名單、商品瀏覽數、開發種子、運費設定 | §15 商家名單、§16 商品瀏覽數、§19 本機開發種子、§24 運費設定 |
| `backend/docs/modules/seller/internals.md` | 交易與鎖順序、儲存代碼、pub_* 語意、已知限制 | §18 交易邊界與鎖順序、§20 儲存的代碼與 CHECK、§21 發布的讀取介面（pub_*）語意、§23 已知限制 |
