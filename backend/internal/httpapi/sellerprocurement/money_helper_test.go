package sellerprocurement

import moneypb "google.golang.org/genproto/googleapis/type/money"

func twd(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "TWD", Units: units} }
