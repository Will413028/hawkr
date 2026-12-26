---
description: Go module, lint and service-retirement checks for the backend
paths:
  - "backend/**/*.go"
  - "backend/go.mod"
---

# Backend Go

- 改到共用模組（`backend/pkg/`、`backend/api/proto` 生成的 Go）時，本機跑 go.work 每個成員的 gofmt、vet、test，不只單體與 gateway：CI 的 backend-go-checks 動到 pkg 就測全部。
- `make lint-monolith`（`backend/.golangci-version` 與 `.go-version` 經 `go run`）基準是 0 issues：有任何發現就是新問題，推之前修掉。
- 改到 `backend/go.mod`（含 subagent 跑過 `go get`）後，commit 前跑 `GOWORK=off go mod tidy` 確認沒有 diff（CI backend monolith 有 tidy drift 檢查）。
- 刪除一個舊服務時，同一次變更在 `backend/docs/plans/2026-09-24-go-modular-monolith/rpc-servers.csv` 補上它每個 RPC 的 disposition，跑 `python3 backend/scripts/check-migration-inventory.py`（CI `backend migration inventory`）。
- 推之前照 workflow 的範圍跑：backend-monolith 的 gofmt 只掃 `cmd`、`internal`；`backend/pkg` 與 gateway 的 gofmt、vet、test 在 backend-go-checks。
- 測樂觀鎖衝突時送非零且不等於目前的版本（`Version+1`），不用 `Version-1`：版本從 1 開始，0 代表不檢查，測試會在沒碰到檢查的情況下過或錯。
- 送給別的模組或外部服務的命令，在命令所在的那一列記「對方已接受」的時間；補送的定期 job 只掃還沒接受的列（部分索引），不重問全部歷史。
- 讀不到、解析不出來或還不知道的值要有自己的狀態，而且營運看得到；不當成零、沒有或已結束，也不用某個欄位有沒有內容推斷流程走到哪一步。
- 刪除或搬移測試前，先 `rg '<測試名>' mutation/`：指到它的 mutant 守的行為還在的話，斷言要留下或搬到新測試，不能跟著功能一起刪。
- 新增平台或模組 schema、定期 job、事件訂閱時，同一次改自己列清單的測試：`internal/httpapi/httpapitest/modules.go` 的 `Migrations`、各模組 fixture 的 migration 清單、`internal/app/assembly_integration_test.go` 的 job 數量與 kind。這些只在 integration 才會失敗，編譯檢查抓不到。
