# website 部署在 Vercel（function 區域 hnd1），單體部署在 OCI 東京 `oci-a1`；開 Cache Components／PPR

| 項目 | 值 |
|---|---|
| 狀態 | accepted |
| 領域 | frontend |
| 日期 | 2026-11-01 |
| 決定者 | Will（2026-11-01；兩份獨立草稿都建議自架，比對後維持 Vercel） |
| 影響範圍 | website 的部署設定、OpenNext／wrangler 與 Cloudflare 綁定的程式、`next.config.ts` 的渲染模型、website 的登入狀態；單體的部署位置 |
| 上層決策 | `2026-09-24-go-modular-monolith.md`（修訂其「部署目標維持 k8s ＋ Cloudflare」）；`2026-10-30-identity-self-hosted-federated-login.md` |

## 脈絡

- 系統從未上線，website 也從未部署（公司時期的部署 workflow 不在現行範圍）。
- website 現在以 OpenNext 1.20.6 打包成 Cloudflare Workers：R2 存 ISR 快取，3 個 Durable Object；約 40 個檔綁著 Cloudflare（middleware 的 `cf-*` header 與 workers.dev canonical host、CSP、Sentry tag、Apple Pay 關聯檔）。
- `cacheComponents`／PPR 刻意關閉：公司時期 #338 在 OpenNext/Workers 上 PPR 造成正式環境白畫面與 Worker OOM；OpenNext 的快取攔截（命中時不載入 22MB server bundle）也要求沒有 PPR。
- 因此登入狀態只能在瀏覽器探測（每次載入打 GetSession、2.5 秒 gate、約 48 檔依賴 `hydrated` 類旗標）。Will 要求登入狀態改由伺服器端決定，治本不留債。

約束：

- 外部：Vercel Hobby 方案限非商業使用，條款把「向訪客請求或處理付款」列為商業；Pro 每月 20 美元（Vercel Fair Use Guidelines、Pricing，2026-11-01 查）。
- 外部：Next.js 16 的 Cache Components 只支援 Node runtime；`'use cache'` 內不能讀 cookie（Next.js docs: Cache Components）。
- 外部：Vercel function 預設區域是 `iad1`（美東）；動態洞每次請求要打單體，區域要和單體同在東京。
- 外部：`oci-a1`（A1.Flex 4 OCPU／24GB，Always Free）同時跑真錢的交易 bot（homelab ADR `2026-09-26-single-vm-with-workload-boundaries`）。
- 繼承：「部署目標 k8s ＋ Cloudflare」來自公司時期；理由（公司既有叢集）已不存在，不再成立。
- 繼承：#338 與 OpenNext 快取攔截只在 Workers 上成立；換平台即不成立。
- 繼承：約 40 檔 Cloudflare 綁定是自己的程式、從未部署，改寫成本不是外部約束。

## 考慮過的方案

| 方案 | 代價 | 結論 |
|---|---|---|
| A. Vercel（`hnd1`）＋ Cache Components／PPR（業界基準：Next.js 的一級平台，Next.js docs: Deploying、Partial Prerendering） | 綁 Vercel 的快取與部署；開真實付款後每月 20 美元 | 採用 |
| B. 自架 Next `output: "standalone"` 於 `oci-a1`，Cloudflare 當 CDN | 0 元；但反代、TLS、ISR 快取存放、圖片、部署管線、監控都自建；和交易 bot 搶 CPU／記憶體，要硬限制 | 否決 |
| C. 另開一台 OCI Always Free VM 自架 Node（Caddy ＋ Cloudflare） | 0 元、與 bot 隔離；營運項目同 B；需自有網域 | 否決（自架選項中較佳者，見撤銷條件） |
| D. 留在 Cloudflare Workers，不開 PPR，用提示 cookie ＋ client 島 | 平台限制留著：公開頁的身分仍在 client 決定，PPR 等 OpenNext 修好 | 否決 |

## 決定

1. website 部署在 Vercel，function 區域設 `hnd1`（東京）。系統以測試模式金流運作期間用 Hobby。
2. 單體部署在 OCI 東京 `oci-a1`，以容器 CPU／記憶體上限與交易 bot 隔離。
3. 開 `cacheComponents`（PPR）。登入狀態由伺服器端的 DAL（`verifySession()`，讀 `__Host-hk_session` 問單體）決定，以 Suspense 動態洞串流；client 只接收伺服器的初值，不再自己探測。
4. 刪除 OpenNext、wrangler、R2／Durable Object 與 Workers 專屬程式，不留雙平台相容層。

## 理由

- 選 A 而非 B／C：三者渲染模型相同；差別只在營運。A 用每月 0–20 美元與廠商綁定，換掉 CDN、快取、預覽部署、憑證與部署管線的自建與維護；這些不是作品集要展示的重點，自建後每一項都是長期維護成本。
- 選 A 而非 D：D 保留的限制全來自 Workers；換平台後治本做法（伺服器端決定身分）才可行，D 只是治標。
- Hobby 的判斷是推論：測試模式不收真錢、無人獲利，判斷不算商業用途；不確定時依條款問 Vercel Support。
- 單體放 `oci-a1` 而非另開 VM：已有、同區（和 `hnd1` 同在東京）；代價是和 bot 共機，以容器資源上限處理。

## 預期結果

- 公開頁的靜態 shell 從 CDN 送出，登入相關區塊在同一個 response 串流，不再有 2.5 秒 gate 與「檢查中」狀態。
- website 不再含 Cloudflare 專屬程式；#338 類問題在 Vercel 上以回歸測試守住。

## 撤銷條件

- 開真實付款且不想付 Pro → 重評 C。
- 被 Vercel 的計費或限制卡住（function 執行時間、頻寬）→ 重評 C。
- `oci-a1` 上 hawkr 的資源上限影響交易 bot → 單體搬到另一台 VM。

## 後續

- 計畫：平台遷移（行為不變）→ 開 cacheComponents ＋ DAL ＋ 伺服器初值 → client 四態模型（`unknown | guest | signedIn | unavailable`）。
- 單體在 `oci-a1` 的容器資源上限與部署方式，在第一次部署前決定。

## 修訂：身分不以根層 Suspense 包住頁面（2026-11-01，Will 決定）

脈絡：決定 3 原本寫成「根 layout 把 session promise 包在 Suspense 交給 `AuthProvider`」。照這樣實作後，`{children}` 也落在那個 Suspense 裡：`notFound()` 回 200（狀態碼在靜態外殼送出時就定了；SEO 要求 404，屬外部約束），靜態外殼只剩 fallback，各頁的 prerender 錯誤也被它遮住（`next start`＋curl 實測）。讀身分的消費端有 91 個檔案，這是現有程式碼，系統未上線，不構成約束。

考慮過的方案：
- A：`AuthProvider` 收未 await 的 promise，自己不 suspend；結果出來前狀態是 `unknown`，頁首顯示固定尺寸的中性骨架；`{children}` 不在任何根層 Suspense 內，只有真正需要執行期資料的區塊各自包 Suspense（Next.js docs：Authentication、`use`）。（採用）
- B：頁首、頁尾等外框元件各自包 Suspense，children 內的元件在身分未定時先用訪客外觀——登入者會看到「登入」閃一下，且要逐頁加邊界。
- C：保留單一根 Suspense——要接受 404 變 200、外殼沒有內容，PPR 的效益大幅縮小。

決策：採 A。四態 `unknown | guest | signedIn | unavailable` 與骨架因此從原計畫的 client 四態步驟提前到開 cacheComponents 的同一步；原決策段保留歷史。

理由：選 A 而非 C，是因為 C 讓 404 與靜態外殼這兩個開 Cache Components 的主要收益同時消失；選 A 而非 B，是因為 B 的訪客外觀後備就是已否決的「先顯示訪客樣式」，而且邊界散在每一頁。代價是每個消費端都要能處理 `unknown`，以及那些 prerender 會讀執行期資料的頁面要各自加 Suspense。

守門：website `tests/build-output/` 的 not-found-status 與 static-shell（把 children 包回根 Suspense 時失敗）。

撤銷條件：Next 能在串流開始後仍改 HTTP 狀態碼，或 Suspense fallback 之下的錯誤能在 build 時浮出 → 重評 C 的代價。

## 相關

- `2026-09-24-go-modular-monolith.md`（修訂「部署目標」）
- `2026-10-30-identity-self-hosted-federated-login.md`
- `website/next.config.ts`、`website/open-next.config.ts`（#338 的註解）

## 修訂：執行計畫已刪除（2026-11-15）

執行計畫 `2026-11-01-website-server-auth-vercel` 與附件 `spikes.md` 依「完成的計畫不留在 repo」的決定在 2026-11-15 分流後刪除，git 歷史是紀錄。登入狀態由伺服器決定的決定（DAL、受保護區的伺服器端檢查、四態與骨架、整頁導向取代暫時目標態、顯示資料由 `GetSession` 帶、拒絕路徑刪除）在 `2026-10-30-identity-self-hosted-federated-login.md` 的「修訂：web 登入狀態由伺服器決定」與本檔上方「修訂：身分不以根層 Suspense 包住頁面」；訪客 IP 只讀 `x-real-ip`（Vercel 覆寫、`cf-connecting-ip` 會原樣透傳而不可信）與部署設定在 `website/AGENTS.md`；同源反代的 `rewrites().beforeFiles` 在 `website/next.config.ts`。

## 修訂：Postgres 自架在 `oci-a1`（2026-12-23，Will 決定）

原決策段保留歷史。決定 2 只寫了單體部署在 `oci-a1`，資料庫放哪沒有決定。

- 選項：託管 Postgres（業界對團隊的基準：備份、升級、故障切換由服務商負責；每月付費，而且資料庫與單體不同機、多一段網路）；自架在 `oci-a1` 同一台（零成本、同機延遲最低；備份、升級與還原都自己負責，和單體、交易 bot 共用同一台機器的故障）。
- 決定：自架在 `oci-a1`，和單體同一份 compose。附帶義務：每日異地備份，第一次部署前做過一次還原演練並留下程序文件；容器資源上限和單體一起訂。
- 理由：上線初期沒有流量，預算優先；單機故障本來就會同時帶走單體，分開放資料庫換不到可用性。
- 撤銷條件：還原演練失敗或備份連續兩次沒跑成；資料量讓同機的記憶體上限影響交易 bot；需要第二台機器時改用託管服務。
- 執行：`backend/docs/plans/2026-12-23-architecture-review-fixes.md` 步驟 15。
