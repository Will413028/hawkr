---
description: Regeneration rules after editing CodeMeta documents
paths:
  - "backend/docs/codemeta/**"
---

# CodeMeta

- 改 CodeMeta 的 `.md` 後跑 CI drift 檢查用的旗標 `generate.sh --go --go-media --web --admin`，確認 `git status` 只有本次的變動。`--all` 會帶出 `bizcode.go` 的舊 drift，只留本次的變動。派 agent 改到這個目錄時把這條寫進 prompt。
