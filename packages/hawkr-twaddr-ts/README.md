# @hawkr/twaddr

內政部 8 碼鄉鎮市區代碼表與查詢（縣市 5 碼、鄉鎮市區 8 碼、郵遞區號），website 與 admin 共用。Go 版是 `backend/internal/platform/twaddr`（ADR `docs/adr/2026-12-16-international-postal-address-model.md`）。

## 內容

| 路徑 | 內容 |
|---|---|
| `src/twaddr.gen.ts` | 資料表（`COUNTIES`、`TOWNS`），由 `backend/internal/platform/twaddr/generate.go` 從 CSV 生成。**不得手改** |
| `src/lookup.ts` | 手寫的型別與查詢：`townByCode`、`countyByCode`、`townsByCounty`、`countyCodeOfTownCode`、`postalCodeByTownCode`、`formatAddress` |
| `src/postal-address.ts` | 依國家（`region_code`）的地址規則與顯示：`hasRegionDataset`（有沒有平台資料集，現在只有 `TW`）、`findAdministrativeArea`、`findLocality`、`areaNames`（行政區與城市的顯示名稱）、`formatArea`、`formatPostalAddress`（整行地址：`TW` 用資料集，其他國家是地址行、城市、行政區、郵遞區號、國家名，逗號分隔）、`regionName`、`DEFAULT_REGION_CODE`（可選國家清單載入前的初始值） |

## 使用

只發佈 TS 原始碼，不 build。消費端在 `next.config.ts` 設 `transpilePackages: ["@hawkr/twaddr"]`。用 subpath import，沒有 barrel index：

```ts
import { townsByCounty } from "@hawkr/twaddr/lookup";
import { formatPostalAddress } from "@hawkr/twaddr/postal-address";
```

## 生成

改 CSV 後，在 `backend/internal/platform/twaddr` 執行 `go run generate.go`（一次輸出 Go、TS 兩份）。CI（`.github/workflows/twaddr-generated-diff.yml`）重新生成並檢查 drift。

## 檢查

```sh
pnpm --filter @hawkr/twaddr lint
pnpm --filter @hawkr/twaddr test
```
