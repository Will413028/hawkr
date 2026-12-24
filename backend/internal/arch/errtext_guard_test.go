package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"testing"
)

var errTextAllowed = map[string]ErrTextUsage{
	"backend/internal/app":                                       {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi":                                   {Legacy: 1},
	"backend/internal/httpapi/adminauth":                         {Legacy: 1, Reads: 2},
	"backend/internal/httpapi/assistant":                         {Hardcoded: 12, Legacy: 14, Reads: 2},
	"backend/internal/httpapi/blocks":                            {Hardcoded: 5, Legacy: 5},
	"backend/internal/httpapi/buyer":                             {Hardcoded: 32, Legacy: 34},
	"backend/internal/httpapi/buyerprocurement":                  {Hardcoded: 16, Legacy: 16},
	"backend/internal/httpapi/cart":                              {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi/catalog":                           {Hardcoded: 26, Legacy: 38},
	"backend/internal/httpapi/chat":                              {Hardcoded: 20, Legacy: 21},
	"backend/internal/httpapi/content":                           {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi/coupon":                            {Hardcoded: 29, Legacy: 29},
	"backend/internal/httpapi/crm":                               {Hardcoded: 8, Legacy: 8},
	"backend/internal/httpapi/delegation":                        {Hardcoded: 5, Legacy: 5},
	"backend/internal/httpapi/discovery":                         {Hardcoded: 6, Legacy: 7},
	"backend/internal/httpapi/identity":                          {Hardcoded: 12, Legacy: 13},
	"backend/internal/httpapi/imageai":                           {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi/media":                             {Hardcoded: 3, Legacy: 3},
	"backend/internal/httpapi/moderation":                        {Hardcoded: 2, Legacy: 2},
	"backend/internal/httpapi/notification":                      {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi/ordering":                          {Hardcoded: 7, Legacy: 7},
	"backend/internal/httpapi/payment":                           {Hardcoded: 12, Legacy: 12},
	"backend/internal/httpapi/review":                            {Hardcoded: 3, Legacy: 3},
	"backend/internal/httpapi/reviewqueue":                       {Hardcoded: 1, Legacy: 1},
	"backend/internal/httpapi/rpc":                               {Hardcoded: 29, Legacy: 36, Reads: 4},
	"backend/internal/httpapi/seller":                            {Hardcoded: 50, Legacy: 50, Reads: 1},
	"backend/internal/httpapi/sellerprocurement":                 {Hardcoded: 6, Legacy: 6},
	"backend/internal/httpapi/social":                            {Hardcoded: 14, Legacy: 14},
	"backend/internal/legacy/accountservice":                     {Hardcoded: 1, Legacy: 1},
	"backend/internal/legacy/buyerserver":                        {Hardcoded: 1, Legacy: 1},
	"backend/internal/legacy/sellerserver":                       {Hardcoded: 4, Legacy: 4},
	"backend/internal/modules/offboarding/internal/request":      {Hardcoded: 10, Legacy: 10, Reads: 0},
	"backend/internal/modules/accountsuspension":                 {Legacy: 1},
	"backend/internal/modules/assistant/internal/buyeragent":     {Reads: 1},
	"backend/internal/modules/assistant/internal/turn":           {Reads: 3},
	"backend/internal/modules/buyer/internal/address":            {Hardcoded: 5, Legacy: 8},
	"backend/internal/modules/buyer/internal/block":              {Hardcoded: 4, Legacy: 4},
	"backend/internal/modules/buyer/internal/evidence":           {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/buyer/internal/follow":             {Hardcoded: 3, Legacy: 3},
	"backend/internal/modules/buyer/internal/membership":         {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/buyer/internal/model":              {Hardcoded: 5, Legacy: 5},
	"backend/internal/modules/buyer/internal/profile":            {Hardcoded: 9, Legacy: 12},
	"backend/internal/modules/buyer/internal/restock":            {Hardcoded: 5, Legacy: 5},
	"backend/internal/modules/buyer/internal/stint":              {Hardcoded: 5, Legacy: 5},
	"backend/internal/modules/cart/internal/line":                {Legacy: 16},
	"backend/internal/modules/catalog/internal/product":          {Legacy: 1},
	"backend/internal/modules/coupon/internal/model":             {Legacy: 1},
	"backend/internal/modules/crm/internal/read":                 {Legacy: 4},
	"backend/internal/modules/crm/internal/write":                {Legacy: 8},
	"backend/internal/modules/delegation":                        {Hardcoded: 3, Legacy: 3, Reads: 1},
	"backend/internal/modules/delegation/internal/audit":         {Hardcoded: 9, Legacy: 9},
	"backend/internal/modules/delegation/internal/authorization": {Hardcoded: 22, Legacy: 22},
	"backend/internal/modules/delegation/internal/model":         {Hardcoded: 21, Legacy: 21, Reads: 1},
	"backend/internal/modules/delegation/internal/session":       {Hardcoded: 30, Legacy: 30},
	"backend/internal/modules/discovery/internal/ranking":        {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/identity/internal/account":         {Hardcoded: 12, Legacy: 12},
	"backend/internal/modules/identity/internal/admin":           {Hardcoded: 9, Legacy: 9},
	"backend/internal/modules/identity/internal/login":           {Hardcoded: 6, Legacy: 7},
	"backend/internal/modules/identity/internal/session":         {Hardcoded: 5, Legacy: 5},
	"backend/internal/modules/im":                                {Legacy: 1},
	"backend/internal/modules/im/internal/live":                  {Legacy: 2},
	"backend/internal/modules/im/internal/read":                  {Legacy: 10},
	"backend/internal/modules/im/internal/write":                 {Legacy: 34},
	"backend/internal/modules/imageai/internal/admin":            {Hardcoded: 1, Legacy: 19},
	"backend/internal/modules/imageai/internal/style":            {Legacy: 1},
	"backend/internal/modules/imageai/internal/transform":        {Legacy: 14},
	"backend/internal/modules/media":                             {Hardcoded: 4, Legacy: 6, Reads: 2},
	"backend/internal/modules/media/internal/upload":             {Legacy: 44, Reads: 2},
	"backend/internal/modules/moderation/internal/handle":        {Legacy: 34},
	"backend/internal/modules/moderation/internal/report":        {Legacy: 17},
	"backend/internal/modules/moderation/internal/view":          {Legacy: 3},
	"backend/internal/modules/notification/internal/announce":    {Hardcoded: 8, Legacy: 8},
	"backend/internal/modules/notification/internal/app":         {Legacy: 11},
	"backend/internal/modules/notification/internal/reach":       {Hardcoded: 11, Legacy: 11},
	"backend/internal/modules/notification/internal/registry":    {Reads: 17},
	"backend/internal/modules/notification/internal/stream":      {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/notification/internal/suppress":    {Hardcoded: 4, Legacy: 4},
	"backend/internal/modules/ordering/internal/aftersales":      {Legacy: 30},
	"backend/internal/modules/ordering/internal/checkout":        {Hardcoded: 2, Legacy: 53, Reads: 0},
	"backend/internal/modules/ordering/internal/fulfillment":     {Hardcoded: 3, Legacy: 8, Reads: 0},
	"backend/internal/modules/ordering/internal/lifecycle":       {Legacy: 5},
	"backend/internal/modules/ordering/internal/model":           {Hardcoded: 3, Legacy: 8},
	"backend/internal/modules/ordering/internal/read":            {Legacy: 2},
	"backend/internal/modules/payment/internal/account":          {Hardcoded: 32, Legacy: 32, Reads: 0},
	"backend/internal/modules/payment/internal/charge":           {Hardcoded: 95, Legacy: 96, Reads: 0},
	"backend/internal/modules/payment/internal/model":            {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/procurement/internal/conversation": {Hardcoded: 5, Legacy: 5},
	"backend/internal/modules/procurement/internal/quote":        {Hardcoded: 14, Legacy: 23},
	"backend/internal/modules/procurement/internal/reply":        {Reads: 57},
	"backend/internal/modules/procurement/internal/rfq":          {Hardcoded: 17, Legacy: 25},
	"backend/internal/modules/procurement/internal/run":          {Hardcoded: 13, Legacy: 19},
	"backend/internal/modules/procurement/internal/search":       {Hardcoded: 7, Legacy: 9},
	"backend/internal/modules/procurement/internal/sellerside":   {Hardcoded: 21, Legacy: 31, Reads: 1},
	"backend/internal/modules/procurement/internal/snapshot":     {Hardcoded: 4, Legacy: 4},
	"backend/internal/modules/procurement/internal/turn":         {Hardcoded: 41, Legacy: 44},
	"backend/internal/modules/review":                            {Legacy: 1},
	"backend/internal/modules/review/internal/read":              {Legacy: 5},
	"backend/internal/modules/review/internal/write":             {Legacy: 42},
	"backend/internal/modules/reviewqueue/internal/items":        {Hardcoded: 3, Legacy: 3},
	"backend/internal/modules/seller":                            {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/seller/internal/block":             {Hardcoded: 2, Legacy: 2},
	"backend/internal/modules/seller/internal/closing":           {Hardcoded: 4, Legacy: 4, Reads: 0},
	"backend/internal/modules/seller/internal/governance":        {Hardcoded: 7, Legacy: 31, Reads: 19},
	"backend/internal/modules/seller/internal/kyc":               {Hardcoded: 44, Legacy: 53},
	"backend/internal/modules/seller/internal/measure":           {Hardcoded: 93, Legacy: 118, Reads: 20},
	"backend/internal/modules/seller/internal/model":             {Hardcoded: 47, Legacy: 60, Reads: 7},
	"backend/internal/modules/seller/internal/profile":           {Hardcoded: 14, Legacy: 15, Reads: 0},
	"backend/internal/modules/seller/internal/prospect":          {Hardcoded: 25, Legacy: 30},
	"backend/internal/modules/seller/internal/shipprofile":       {Hardcoded: 2, Legacy: 23, Reads: 2},
	"backend/internal/modules/seller/internal/stint":             {Hardcoded: 4, Legacy: 4},
	"backend/internal/modules/seller/internal/views":             {Hardcoded: 1, Legacy: 1},
	"backend/internal/modules/social":                            {Legacy: 1},
	"backend/internal/modules/social/internal/actor":             {Legacy: 2},
	"backend/internal/modules/social/internal/comment":           {Legacy: 10},
	"backend/internal/modules/social/internal/engage":            {Legacy: 7},
	"backend/internal/modules/social/internal/forum":             {Legacy: 9},
	"backend/internal/modules/social/internal/hashtag":           {Legacy: 4},
	"backend/internal/modules/social/internal/post":              {Hardcoded: 1, Legacy: 25},
	"backend/internal/modules/social/internal/sanction":          {Legacy: 15},
	"backend/internal/modules/social/internal/textcheck":         {Legacy: 4},
	"backend/internal/platform/adminaudit":                       {Hardcoded: 8, Legacy: 8},
	"backend/internal/platform/auditreason":                      {Hardcoded: 3, Legacy: 3},
	"backend/internal/platform/bizcalendar":                      {Hardcoded: 5, Legacy: 5},
	"backend/internal/platform/llm":                              {Hardcoded: 2, Legacy: 2},
	"backend/internal/platform/pagination":                       {Hardcoded: 1, Legacy: 1},
	"backend/internal/platform/preservation":                     {Hardcoded: 5, Legacy: 5},
	"backend/internal/platform/reveal":                           {Hardcoded: 2, Legacy: 2},
	"backend/internal/platform/shipzone":                         {Legacy: 1},
}

func TestUserErrorEntriesOnlyShrink(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	res := AnalyzeErrText(fset, filepath.Dir(root), loadErrTextPackages(t, fset))
	if len(res.Sites) < 1000 || res.Constructs < 1000 {
		t.Fatalf("只掃到 %d 列、%d 個 apperr 建構呼叫：檢查範圍不對", len(res.Sites), res.Constructs)
	}
	usage, forbidden := ErrTextLedger(res)
	for _, f := range forbidden {
		t.Error(f)
	}
	for _, dir := range slices.Sorted(maps.Keys(usage)) {
		got, allowed := usage[dir], errTextAllowed[dir]
		if got.Hardcoded > allowed.Hardcoded || got.Legacy > allowed.Legacy || got.Reads > allowed.Reads {
			t.Errorf("%q: {Hardcoded: %d, Legacy: %d, Reads: %d},（清單是 %+v）：不得增加舊入口、寫死的句子或直接讀取 .Text／.Locale；使用者句用 apperr.ForUser、開發者訊息用 apperr.DeveloperOnly", dir, got.Hardcoded, got.Legacy, got.Reads, allowed)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(errTextAllowed)) {
		got, allowed := usage[dir], errTextAllowed[dir]
		if got.Hardcoded < allowed.Hardcoded || got.Legacy < allowed.Legacy || got.Reads < allowed.Reads {
			t.Errorf("%q: {Hardcoded: %d, Legacy: %d, Reads: %d},（清單是 %+v）：用量減少了，清單跟著調低（整列歸零就刪掉）", dir, got.Hardcoded, got.Legacy, got.Reads, allowed)
		}
	}
}

func analyzeErrTextSource(t *testing.T, dir, body string) (map[string]ErrTextUsage, []string) {
	t.Helper()
	sources := listSources(t)
	fset := token.NewFileSet()
	src := `package x

import (
	"fmt"

	"` + ModulePath + `/internal/httpapi/rpc"
	"` + ModulePath + `/internal/platform/apperr"
	"` + ModulePath + `/internal/platform/uitext"
)

var (
	_ = fmt.Sprintf
	_ = rpc.Error
	_ = apperr.NotFound
	_ uitext.Message
)

` + body
	file, err := parser.ParseFile(fset, "/x/"+dir+"/x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
	if err != nil {
		t.Fatal(err)
	}
	return ErrTextLedger(AnalyzeErrText(fset, "/x", []*ErrTextPackage{{Path: "x", Files: []*ast.File{file}, Info: info, Generated: map[*ast.File]bool{}}}))
}

func TestErrTextLedgerCountsEveryWayToBypassTheCatalog(t *testing.T) {
	cases := []struct {
		name string
		body string
		want ErrTextUsage
	}{
		{"變數先組字", `func f() { s := "甲"; s += "乙"; _ = apperr.NotFound("%s", s) }`, ErrTextUsage{Hardcoded: 2, Legacy: 2}},
		{"包裝函式", `func w(m string) error { return apperr.InvalidInput("%s", m) }; func f() { _ = w("甲") }`, ErrTextUsage{Hardcoded: 2, Legacy: 2}},
		{"Message 字面值", `func f() { _ = apperr.ForUser(apperr.KindNotFound, uitext.Message{Text: "甲", Locale: uitext.ZhTW}) }`, ErrTextUsage{Hardcoded: 1}},
		{"英文寫死在舊入口", `func f() { _ = apperr.NotFound("not found") }`, ErrTextUsage{Hardcoded: 1, Legacy: 1}},
		{"舊入口帶目錄句", `func f(m uitext.Message) { _ = apperr.NotFound("%s", m) }`, ErrTextUsage{Legacy: 1}},
		{"讀 .Text", `func f(m uitext.Message) string { return m.Text }`, ErrTextUsage{Reads: 1}},
		{"讀 .Locale", `func f(m uitext.Message) uitext.Locale { return m.Locale }`, ErrTextUsage{Reads: 1}},
		{"讀出 .Text 再包", `func f(m uitext.Message) { _ = apperr.NotFound("%s", m.Text) }`, ErrTextUsage{Legacy: 1, Reads: 1}},
		{"新入口", `func f(m uitext.Message) { _ = apperr.ForUser(apperr.KindNotFound, m).On("A"); _ = apperr.DeveloperOnly(apperr.KindNotFound, "bad "+fmt.Sprintf("%d", 1)); _ = rpc.DeveloperFieldError("id", "id is invalid") }`, ErrTextUsage{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			usage, forbidden := analyzeErrTextSource(t, "p", c.body)
			if len(forbidden) != 0 {
				t.Errorf("forbidden = %v", forbidden)
			}
			if usage["p"] != c.want {
				t.Errorf("得到 %+v，預期 %+v", usage["p"], c.want)
			}
		})
	}
}

func TestErrTextLedgerForbidsUserSentencesInDeveloperEntries(t *testing.T) {
	cases := map[string]string{
		"漢字字面值":          `func f() { _ = apperr.DeveloperOnly(apperr.KindNotFound, "找不到") }`,
		"變數帶漢字":          `func f() { s := "找不到"; _ = rpc.DeveloperError(1, s) }`,
		"包裝函式帶漢字":        `func w(m string) error { return apperr.DeveloperOnly(apperr.KindNotFound, m) }; func f() { _ = w("找不到") }`,
		"欄位違規帶漢字":        `func f() { _ = apperr.DeveloperViolation("a", "必填") }`,
		"目錄句轉成字串":        `func f(m uitext.Message) { _ = apperr.DeveloperOnly(apperr.KindNotFound, m.String()) }`,
		"讀出 .Text":       `func f(m uitext.Message) { _ = rpc.DeveloperFieldError("a", m.Text) }`,
		"讀出 Message 再轉送": `func f(e *apperr.Error) { _ = apperr.DeveloperOnly(apperr.KindNotFound, e.Message) }`,
		"生產程式自建測試訊息":     `func f() { _ = uitext.TestMessage(uitext.ZhTW, "甲") }`,
		"公告以外建立資料庫訊息":    `func f(s string) { _ = uitext.StoredContent(uitext.ZhTW, s) }`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			_, forbidden := analyzeErrTextSource(t, "p", body)
			if len(forbidden) != 1 {
				t.Errorf("forbidden = %v，預期 1 筆", forbidden)
			}
		})
	}
	const registry = "backend/internal/modules/notification/internal/registry"
	_, forbidden := analyzeErrTextSource(t, registry, `func f(s string) { _ = uitext.StoredContent(uitext.EN, s) }`)
	if len(forbidden) != 0 {
		t.Errorf("公告可以建立：%v", forbidden)
	}
}
