# 賣家能力權限層規範

> 適用所有實作賣家面機能的變更。行為規格見 `backend/docs/modules/seller/lifecycle.md` 與 `backend/docs/modules/seller/restrictions.md`。
> 核心原則：「這個賣家能不能做這件事」只有一個推導點——seller 模組的 `CapabilitiesOf`。入口只檢查能力集合的成員，不自己從停權或生命週期推導。

## 一、新入口必宣告能力

- 賣家的 Connect 方法在 `internal/httpapi/seller/declaration.go` 的宣告表（其他模組在自己 `internal/httpapi/<模組>` 的宣告）寫需要的能力，或豁免並附理由；缺宣告或多餘宣告使單體不能啟動。handler 不自己檢查能力，由 interceptor 以 `ActingStore` 檢查並把店家放進 ctx。
- 新增能力：在 seller 模組的 `internal/model/capability.go` 加常數與 `needs` 一列。

## 二、禁止散落判斷

能力與停權的推導只在 seller 模組。handler 與其他模組的 use case 不自行組裝賣家身分或停權判斷。

## 三、停權白名單（deny-by-default）

只有以下四類可在停權時使用（該能力的 `needs` 不含 `NOT_SUSPENDED`）：

- 處理既有已付款訂單（訂單、出貨、售後）。
- 收縮型操作，只減不增（取消出貨、刪自己貼文、撤自己券、關店）。
- 救濟管道（查違規、申訴）。
- 通知與查看自己的狀態。

其餘一律擋下；純唯讀查看（dashboard、CRM、報表、AI 助理）也擋。新賣家機能的設計要寫明停權賣家能不能用、掛哪個能力。

## 四、收斂點不可繞

停權或不可曝光的店家，買家結帳與公開讀取要擋下；重構不得移除或繞過這兩處檢查。

## 五、fail-closed 與狀態來源

- 推導出錯、不認得的能力或停權原因一律拒絕。停權狀態沒有快取，也沒有第二份副本；能力在每個請求由權威資料推導（`seller.effective_restrictions`）。
