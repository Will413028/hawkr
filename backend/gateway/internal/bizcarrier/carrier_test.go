package bizcarrier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

const (
	methodA = "/hawkr.invoice.InvoiceService/HealthCheckProviderAccountForAdmin"
	methodB = "/hawkr.seller.SellerService/GetSellerSimple"
)

func runWithCarrier(t *testing.T, fn gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Middleware())
	r.GET("/probe", fn)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe", nil))
	return w
}

func TestArmThenEmit(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		if !Arm(c.Request.Context(), methodA, 9331, "憑證驗證失敗") {
			t.Fatal("Arm 在有 carrier 的請求上必須成功")
		}
		code, msg, ok := Emit(c, 0)
		if !ok || code != 9331 || msg != "憑證驗證失敗" {
			t.Fatalf("Emit(0) = (%d, %q, %v), want (9331, 憑證驗證失敗, true)", code, msg, ok)
		}
		if _, _, ok := Emit(c, 0); ok {
			t.Error("Emit 必須是一次性的：第二次不得再回報 armed")
		}
		c.Status(http.StatusOK)
	})
}

func TestEmitPredicateIsTheCodeNotTheCaller(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "x")

		if _, _, ok := Emit(c, 400); ok {
			t.Error("emittedCode=400 不該觸發改寫")
		}
		if got := PendingCodes(c); len(got) != 1 || got[0] != 9331 {
			t.Fatalf("非零出口不得吃掉別碼的 arm，pending=%v", got)
		}

		code, _, ok := Emit(c, 0)
		if !ok || code != 9331 {
			t.Fatalf("emittedCode=0 必須改寫成 9331，得到 (%d,%v)", code, ok)
		}
		c.Status(http.StatusOK)
	})
}

func TestEmitSameCodeConsumesTheArm(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "x")
		if _, _, ok := Emit(c, 9331); ok {
			t.Error("送出同一個碼不是改寫")
		}
		if got := PendingCodes(c); len(got) != 0 {
			t.Errorf("handler 已送出 9331，arm 必須被消化，pending=%v", got)
		}
		c.Status(http.StatusOK)
	})
}

func TestArmWithoutCarrierFailsClosed(t *testing.T) {
	if Arm(context.Background(), methodA, 9331, "x") {
		t.Fatal("沒有 carrier 時 Arm 必須回 false（撤銷特權），不得靜默成功")
	}
	//nolint:staticcheck // 明確斷言 nil context 不 panic：interceptor 收到什麼都不能炸
	if Arm(nil, methodA, 9331, "x") {
		t.Fatal("nil context 上 Arm 必須回 false")
	}
}

func TestArmRejectsZeroCode(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		if Arm(c.Request.Context(), methodA, 0, "success") {
			t.Error("code==0 不得 arm")
		}
		if got := PendingCodes(c); len(got) != 0 {
			t.Errorf("pending=%v，want 空", got)
		}
		c.Status(http.StatusOK)
	})
}

func TestEmitWithoutRequestIsSafe(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if _, _, ok := Emit(c, 0); ok {
		t.Error("沒有 Request 的 context 不該回報 armed")
	}
	EmitNonSuccess(c)
	if Accept(c, 9331) {
		t.Error("沒有 Request 的 context 上 Accept 不該命中")
	}
	if got := PendingCodes(c); got != nil {
		t.Errorf("PendingCodes=%v，want nil", got)
	}
}

func TestDisarmIsScopedToTheSameMethod(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "憑證驗證失敗")

		Disarm(c.Request.Context(), methodB)
		if code, armed := Armed(c); !armed || code != 9331 {
			t.Fatalf("別支 RPC 的成功不得抹掉 9331，得到 (%d, %v)", code, armed)
		}

		Disarm(c.Request.Context(), methodA)
		if _, armed := Armed(c); armed {
			t.Error("同一支 method 回報成功之後，它自己掛的 arm 必須解除")
		}
		c.Status(http.StatusOK)
	})
}

func TestTwoMethodsArmIndependently(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "A 失敗")
		Arm(c.Request.Context(), methodB, 9310, "B 失敗")
		if got := PendingCodes(c); len(got) != 2 || got[0] != 9331 || got[1] != 9310 {
			t.Fatalf("pending=%v，want [9331 9310]", got)
		}
		code, msg, ok := Emit(c, 0)
		if !ok || code != 9331 || msg != "A 失敗" {
			t.Fatalf("改寫必須取最舊那筆，得到 (%d,%q,%v)", code, msg, ok)
		}
		if got := PendingCodes(c); len(got) != 0 {
			t.Errorf("回應已寫出，其餘 arm 也必須清掉，pending=%v", got)
		}
		c.Status(http.StatusOK)
	})
}

func TestSameMethodRearmReplaces(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "第一次")
		Arm(c.Request.Context(), methodA, 9310, "第二次")
		if got := PendingCodes(c); len(got) != 1 || got[0] != 9310 {
			t.Fatalf("pending=%v，want [9310]", got)
		}
		c.Status(http.StatusOK)
	})
}

func TestAcceptIsCodeScoped(t *testing.T) {
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9310, "duplicate")
		if Accept(c, 9331) {
			t.Error("Accept 指名 9331 不得解除 9310 —— 逃生口必須是逐碼的")
		}
		if _, armed := Armed(c); !armed {
			t.Error("不相符的 Accept 之後 carrier 必須仍是 armed")
		}
		if !Accept(c, 9310) {
			t.Error("Accept 指名 9310 必須命中")
		}
		if _, _, ok := Emit(c, 0); ok {
			t.Error("Accept 之後 Emit 不得再回報 armed")
		}
		c.Status(http.StatusOK)
	})
}

func TestEscapeDetectionCountsAndDoesNotRewriteBody(t *testing.T) {
	before := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe"))
	w := runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "憑證驗證失敗")
		c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success"})
	})
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["code"] != float64(0) {
		t.Errorf("偵測層不得改寫 body，得到 code=%v", body["code"])
	}
	if after := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe")); after != before+1 {
		t.Errorf("逃逸計數器 %v → %v，want +1", before, after)
	}
}

func TestEmitSuppressesEscapeDetection(t *testing.T) {
	before := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe"))
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "x")
		Emit(c, 4001)
		c.Status(http.StatusOK)
	})
	if after := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe")); after != before {
		t.Errorf("走過 response 層不該被記成逃逸，%v → %v", before, after)
	}
}

func TestEmitNonSuccessMarksButNeverConsumes(t *testing.T) {
	before := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe"))
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "x")
		EmitNonSuccess(c)
		if got := PendingCodes(c); len(got) != 1 {
			t.Errorf("EmitNonSuccess 不得消化 arm，pending=%v", got)
		}
		c.Status(http.StatusOK)
	})
	if after := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe")); after != before {
		t.Errorf("EmitNonSuccess 之後不該被記成逃逸，%v → %v", before, after)
	}
}

func TestSwallowedCounterIncrementsOnRewrite(t *testing.T) {
	before := testutil.ToFloat64(bizcodeSwallowedTotal.WithLabelValues("9331", "/probe"))
	runWithCarrier(t, func(c *gin.Context) {
		Arm(c.Request.Context(), methodA, 9331, "x")
		Emit(c, 0)
		c.Status(http.StatusOK)
	})
	if after := testutil.ToFloat64(bizcodeSwallowedTotal.WithLabelValues("9331", "/probe")); after != before+1 {
		t.Errorf("swallowed 計數器 %v → %v，want +1", before, after)
	}
}

func TestEscapeDetectionSurvivesPanic(t *testing.T) {
	before := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe"))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(Middleware())
	r.GET("/probe", func(c *gin.Context) {
		if !Arm(c.Request.Context(), "/inv.Invoice/Probe", 9331, "credential invalid") {
			t.Fatal("Arm 失敗——carrier 沒掛上")
		}
		panic("handler exploded after arming")
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe", nil))

	if after := testutil.ToFloat64(bizcodeEscapedTotal.WithLabelValues("9331", "/probe")); after != before+1 {
		t.Fatalf("panic 之後逃逸計數器 %v → %v，want +1"+
			"\n—— 收尾偵測沒有用 defer，handler panic 時它整段不執行", before, after)
	}
}
