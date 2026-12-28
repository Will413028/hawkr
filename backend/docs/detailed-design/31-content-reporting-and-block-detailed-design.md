# 內容檢舉與封鎖

內容檢舉、審核與封鎖的行為以模組規格為準，本文只列入口。

| 題目 | 唯一來源 |
|---|---|
| 檢舉的送出、案件、認定、處分與申覆 | `backend/docs/modules/moderation.md` |
| 措施、停權、內容下架與重刊比對 | `backend/docs/modules/moderation/measures.md` |
| 佐證附件與 media 引用 | `backend/docs/modules/moderation/governance.md` |
| 買家封鎖其他買家或店家（`buyer.blocked_buyers`、`buyer.blocked_stores`） | `backend/docs/modules/buyer.md` |
| 店家封鎖買家（`seller.store_blocks`） | `backend/docs/modules/seller.md` |
| 貼文、留言與討論區的可見性 | `backend/docs/modules/social.md` |
| 後台畫面 | `backend/docs/detailed-design/32-seller-governance-and-food-safety-detailed-design.md` |
| 決策 | ADR `docs/adr/2026-12-28-moderation-owns-review-and-enforcement-consolidated.md` |

對外 API 是 `api/hawkr/moderation/v1alpha1/`（買家與賣家）與 `api/hawkr/admin/moderation/v1alpha1/`（後台）。
