---
description: Test runner, build environment and deletion rules for the website
paths:
  - "website/**"
---

# Website

- 改到 website 原始碼就跑完整 `pnpm run test:unit`（node:test，`tests/*.test.ts`）：其中有以字串比對原始碼的契約測試，沒改到測試檔也會紅；vitest `--project unit` 只收 `*.unit.test.ts` 與 `__tests__`，不涵蓋它。派 agent 驗收時照這條寫。
- `pnpm run build` 一律帶 `API_BASE_URL=http://127.0.0.1:9/api/v1` 與同值的 `NEXT_PUBLIC_API_BASE_URL`：dev 預設 `http://localhost:8080`，prerender 會打到本機正在跑的單體；prod flavor 缺值就失敗。派 agent 跑 build 時把這行寫進 prompt。
- 新增或刪除頁面、路由（含刪 CSS）時，同一次變更 `rg` 各元件旁 `*.browser.test.tsx` 的 import 與 `tests/e2e/*-routes.spec.ts` 的手寫計數（`toHaveLength`）；新增受保護頁面另在 `tests/e2e/helpers/mock-gateway.ts` 為它載入時呼叫的 Connect 方法註冊預設回應（沒有的話 route smoke 收到 502）。這些只在 CI 的 `website e2e` 跑，派 agent 新增頁面時把這條寫進 prompt。
- e2e 中用 `domcontentloaded`（含 reload）的導航一律走 `gotoStreamed`／`reloadStreamed`（`tests/e2e/helpers/streamed-navigation.ts`），由 `check-e2e-streamed-goto` 守門；預設 `load` 的導航不在守門範圍。原因：頁面含串流的 Suspense 邊界，`domcontentloaded` 時 `body > div[hidden][id^="S:"]` 的隱藏副本仍與已 hydrate 的頁面並存，locator 會偶發 strict mode 兩個元素。
- e2e 裡 spec 自己的 Connect mock 一律在 `setupGatewayMocks` 與內含它的共用 setup（`setupRfqPriceReview` 等）之後註冊：它的 `mockSocialDefaults` 等預設回應是後註冊的話，Playwright 讓後註冊的 route 優先，會蓋掉 spec 的 mock（頁面變空、斷言找不到元素）。
- 伺服器端（server component、`"use cache"` 包裝、route handler）建立 Connect transport 一律明確傳路由的 locale（沒有路由語系就用 `defaultLocale`）：`activeLocale()` 只在瀏覽器可用，server 端缺 locale 時讀取在送出前就丟錯，被 `prerenderSafe` 吞成空資料，本機 build 與單元測試都是綠的，只有 build log 的 `[cache-fill] … failed` 看得出來。
- 把呼叫端從舊 REST 或舊回應形狀搬到新介面時，同一次變更 `rg` `tests/**/*.spec.ts` 與 `tests/e2e/helpers/` 裡的舊路徑與舊欄位名，改成新方法（`catalogPublicMethod` 等）與新回應形狀：Playwright 只在 CI 跑，本機 lint 與 unit 全綠也抓不到過期的 mock。
- e2e 測 `/cart`、`/orders/…`、`/payment/…` 不要放在掛賣家 session 的 describe：`SellerWorkspaceLock` 會在 hydration 後把 active role 為 seller 的使用者導回賣家中心。其他公開頁（首頁、市集、商品、賣家頁）賣家可以直接看。
- CI 的 e2e 失敗先下載該 shard 的 playwright report artifact，讀 `error-context.md` 的頁面快照與 trace 的 navigation，再提修法；不從 log 推測時機問題而加 `expect.poll`、`scrollIntoViewIfNeeded`。
- 狀態要隨路由或 prop 重設時，把狀態和它所屬的路由或 key 存在一起，不符就不算數；不用 `useEffect` 重設，因為它首次載入也會跑，會蓋掉使用者剛做的操作。
