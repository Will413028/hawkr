# API Proto 定義

## ✅ 這是 Proto 定義的唯一真實來源（Single Source of Truth）

**所有 proto 定義的修改都必須在這裡進行！**

---

## 修改 Proto 後的同步流程

### 1. 修改 Proto 定義（在此目錄）

```bash
# 修改 proto 檔案
vim api/proto/seller/seller.proto
```

### 2. 生成 Go 程式碼

```bash
# 從專案根目錄執行
sh scripts/gen-go-proto.sh

# 生成的 Go 程式碼位於：pkg/proto/
```

---

## 目錄結構

```
api/proto/                              ← 你在這裡！（唯一修改位置）
├── seller/
│   └── seller.proto
├── account/
│   └── account.proto
├── media/
│   └── media.proto
└── ...
```

---

## Proto 選項規範

每個 proto 檔案必須包含以下選項：

```protobuf
syntax = "proto3";

package hawkr.{service};

// Go 生成設定
option go_package = "github.com/Will413028/hawkr/go-pkg/proto/{service}";
```

**注意：**
- `go_package`：統一格式為 `github.com/Will413028/hawkr/go-pkg/proto/{service}`

---

## 使用者

### Go 服務（Gateway）

```go
import pb "github.com/Will413028/hawkr/go-pkg/proto/account"
```

生成流程：
```
api/proto/ → gen-go-proto.sh → pkg/proto/
```

---

## ⚠️ 重要提醒

1. **永遠只修改 `api/proto/`**
2. **不要直接修改 `pkg/proto/`**（那是生成的程式碼）

---

## 完整修改檢查清單

- [ ] 修改 `api/proto/{service}/{service}.proto`
- [ ] 執行 `sh scripts/gen-go-proto.sh` 生成 Go 程式碼
- [ ] 測試 Gateway（Go）是否能正常編譯和使用
- [ ] Commit 變更
