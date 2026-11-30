package main

import (
	"go/ast"
	"testing"
)

func TestCouponLegacyGRPCAdapterIsMounted(t *testing.T) {
	requireCalls(t, "main.go", "runServe", "newLegacyMux")
	requireCalls(t, "main.go", "newLegacyMux", "couponconnect.NewCouponServiceHandler")
}

func TestCouponBuyerDeletionIsSubscribedForBothRoles(t *testing.T) {
	for _, role := range []string{"runServe", "runWorker"} {
		requireCalls(t, "main.go", role, "subscribeModuleEvents")
	}
	requireRefs(t, "module_events.go", "subscribeModuleEvents", "subscribeCouponEvents")
}

func TestCouponWorkerRunsProjectionConsumerAndExpiryReminder(t *testing.T) {
	requireCalls(t, "main.go", "runWorker", "couponModule.AddWorkers", "couponModule.PeriodicJobs", "couponConsumer.Run")
	bound := false
	ast.Inspect(funcBody(t, "runWorker"), func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		typ, ok := lit.Type.(*ast.SelectorExpr)
		if !ok || typ.Sel.Name != "Consumer" {
			return true
		}
		pkg, ok := typ.X.(*ast.Ident)
		if !ok || pkg.Name != "couponconsumer" {
			return true
		}
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, keyOK := kv.Key.(*ast.Ident)
			value, valueOK := kv.Value.(*ast.Ident)
			if keyOK && valueOK && key.Name == "Coupon" && value.Name == "couponModule" {
				bound = true
			}
		}
		return true
	})
	if !bound {
		t.Error("couponconsumer.Consumer 的 Coupon 依賴必須接到 couponModule")
	}
}
