package coupon

import (
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/admin"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
)

type StoreFact = qualify.StoreFact

type StoreFacts = qualify.StoreFacts

// Buyers 是「這些買家存在」的 port：後台建立 DESIGNATED 活動與指定發放寫入前檢查名單。Existing 回傳 ids 之中存在的買家。組裝點由 buyer 模組的 `BatchMeta` 接上。
type Buyers = admin.Buyers
