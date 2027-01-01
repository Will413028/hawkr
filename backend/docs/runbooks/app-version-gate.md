# App 版本門檻 Runbook

行為規格：後端 `backend/docs/modules/content.md` §5，App 端（Flutter 版，已刪除）`git show flutter-freeze-2026-12-06:packages/hawkr_app_update/docs/spec.md`。本文只放出事時的排查，以及版本分佈的讀法與舊版 App 的放行判準。

## 1. 排查

| 症狀 | 排查順序 |
|---|---|
| 強更沒生效（改了設定，App 照樣進得去） | ① 直接呼叫 `CheckAppVersion` 確認 `update_required` ② 確認 App 送的 `client_version` 是 bare semver（`1.0.3`），不是顯示字串 `1.0.3(7)`：格式不對時後端放行，強更靜默不觸發 ③ 確認該 `app_type` 真的有一組設定：沒有設定時放行 ④ 確認 App 端的節流：回到前景距上次成功的檢查不滿 10 分鐘不會重檢，切到背景 10 分鐘以上再回來，或冷啟動 ⑤ 確認該來源 IP 沒有被限流（429）：被限流屬於檢查失敗，App 放行，兩端都看不出差別；同一個出口 IP 下的其他使用者也會用掉同一個配額，不限於自家流量 |
| 所有人被鎖在更新畫面外 | ① 後台立即把 `minimum_version` 改回目前已發布的版本（設定即時生效，不需部署）② 確認商店上真的有該版本 |
| App 卡在啟動畫面不動 | 檢查 bootstrap 內版本檢查外面的 try/catch 是否被移除：例外冒到 `BrandStartupGate` 不會解除啟動畫面 |
| `http.request` 沒有 `client_version` | ① `client=invalid` 是送了但格式不符（見 `backend/docs/modules/observability.md` §5.2）② 兩欄都沒有時，確認是不是本來就不帶的請求：瀏覽器導覽、webhook、健康檢查、不是自家 client 的呼叫 ③ 確認該 client 的共用連線層有沒有漏：串流也要帶 |

## 2. 版本分佈

後端把每個請求的 `client` 與 `client_version` 記在 `http.request`（`backend/docs/modules/observability.md` §5.2），版本分佈從 log 查（母體是請求數）。例如近 7 天 iOS 各版本的請求數（串流選擇器的 label 依部署的收集端調整）：

```logql
sum by (client_version) (count_over_time({service_name=~".+"} | json | service="hawkr-serve" | msg="http.request" | client="ios" [7d]))
```

破壞性的契約變更（例如移除舊欄位）前，先以它確認舊版已退場；查詢範圍受收集端的保留期限限制。要看安裝數的分佈改看 App Store Connect。

## 3. minimum_version 的維護

`minimum_version` 必須是已在商店發布的版本，每次 App 送審通過或放量後回後台更新。漏做不會報錯，只會讓 gate 停在舊版本而形同不存在；填了尚未上架的版本會把所有使用者鎖在更新畫面外。
