# 代行工作區：與店主同一套頁面，不逐筆確認，差異只用權限表達

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-11） |
| 領域 | frontend |
| 日期 | 2026-12-11 |
| 影響範圍 | website `features/delegated-operations`（`OperationConfirmDrawer`、`OperationEndDialog`、`DelegatedSellerDataProvider`）、`lib/seller-data/scope.tsx`、`features/seller-center/**`、`features/seller/**` |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D77；`2026-12-10-delegation-reason-per-session-and-seller-activity-log.md`；`2026-12-10-delegated-access-same-resource-service.md` |

## 脈絡

代行寫入（上下架、批次下架、存店家資訊、換圖、發貼文）前都要開確認抽屜；抽屜原本收逐筆原因與通知選項，D76 移除後只剩前端組的差異表與版本號，版本衝突本來就由伺服器以 etag 拒絕。店主做同樣動作不確認，只在刪商品、刪貼文、關店等不可逆動作確認。代行工作區頂部列已常駐顯示店名、權限、剩餘時間與結束按鈕。共用賣家頁另有大量代行模式分支與代行專用指令通道 `delegatedCommands`。

約束：原因與案件編號（session 層）、每筆稽核（伺服器）、代行沿用店主 API（external／已決，皆由伺服器滿足）；逐筆人工確認與逐筆通知（inherited：公司時期 UI，無出處，不再成立）。

## 選項

- **保留抽屜，只顯示差異**：多一個店主沒有的步驟；差異由前端組，可能與實際送出內容不一致；確認過多會被習慣性點掉。
- **（業界基線）常駐身分橫幅＋與本人相同的流程**：GitHub Enterprise impersonation、Salesforce Login-As、Zendesk／Intercom 代登入、Stripe support access 都是開始時記原因、期間常駐橫幅、動作照原產品走、事後看稽核；NN/g 建議確認只給不可逆或後果重大的動作。業界對照依記憶整理，未逐一查證。

## 決策

- 刪 `OperationConfirmDrawer` 與 `scope.confirmMutation`；破壞性動作沿用店主已有的確認。
- 一次影響多筆的動作（批次下架）店主與代行共用同一個「將下架 N 件商品」確認。
- 共用頁不讀代行模式：`scope` 只提供 repo、query key 與能力判斷，模式只給工作區外框；`delegatedCommands` 併入 repo，走店主同一套 API；架構測試擋共用頁 import 代行專用程式。於 B4-6b2b 一起做。
- 結束對話框刪「賣家通知」列；B4-6b2f 完成後顯示摘要通知的實際狀態。

## 理由

取捨：失去寫入前再看一眼差異的機會；換來代行與店主單一流程、確認只出現在真正需要的地方、共用頁不再有兩套路徑。身分提醒由常駐頂部列負責。

## 預期結果

- `rg -n "confirmMutation|OperationConfirmDrawer|delegatedCommands" website` 為 0。
- `features/seller-center`、`features/seller` 不讀代行模式，由架構測試守。

## 後續

- 已移至計畫 B4-6b2a1（刪抽屜、結束對話框）、B4-6b2b（模式分支與 `delegatedCommands`）、B4-6b2d（批次下架數量確認）。

## 撤銷條件

- 條款或法規要求代行每筆寫入前明確同意。

## 相關

- 決策簡報：主 session scratchpad `b4-6b2-brief3.md`，未進版控；要點已摘於本檔
- NN/g Confirmation Dialogs：https://www.nngroup.com/articles/confirmation-dialog/
