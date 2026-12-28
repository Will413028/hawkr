# 審核與處分的後台畫面

後台（`admin/`）操作檢舉案件、處分、主管機關來函與買家管理的畫面。行為規則以 `backend/docs/modules/moderation.md` 與其子檔為準；營運步驟見 `backend/docs/runbooks/seller-violation-management-runbook.md` 與 `food-safety-incident-runbook.md`。

## 畫面

| 路徑 | 內容 |
|---|---|
| `/admin/queue` | 待辦 |
| `/admin/reports` | 檢舉案件：分頁「進行中」「已結案」「全部檢舉」 |
| `/admin/moderation/cases/[id]` | 案件詳情：快照、認定（裁定申覆、撤銷隱藏）、處分、檢舉與標記、詢問賣家、內部註記；決定案件、建立措施或處分、終止合作、改嚴重度 |
| `/admin/measures` | 措施與申覆：分頁「待裁定」「複審到期」「生效中」「全部」 |
| `/admin/measures/[id]` | 措施詳情：裁定申覆與解除請求、修改、結束、撤銷、延後複審、關聯帳號、註記、版本與認定 |
| `/admin/authority-orders`、`/new`、`/[id]` | 主管機關來函：分頁「處理中」「已完成」「已撤銷登記」 |
| `/admin/match-reviews/[id]` | 重刊比對待審 |
| `/admin/merchants/[id]` | 賣家詳情：生效中的措施、措施紀錄、建立措施、終止合作 |
| `/admin/members`、`/[id]` | 買家管理：依受限或停權篩選；詳情有目前狀態、生效中的處分、處分歷史、相關案件、建立處分 |
| `/admin/posts` | 貼文管理：下架與恢復貼文 |

## API

`hawkr.admin.moderation.v1alpha1.ModerationAdminService`（`api/hawkr/admin/moderation/v1alpha1/`）。各方法需要的權限見 `backend/docs/modules/moderation.md` §10 與 `moderation/governance.md` §7.1。
