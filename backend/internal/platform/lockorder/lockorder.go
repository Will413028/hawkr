package lockorder

var Modules = []string{
	"identity",
	"media",
	"payment",
	"buyer",
	"seller",
	"catalog",
	"invoice",
	"cart",
	"coupon",
	"ordering",
	"aftersales",
	"review",
	"im",
	"crm",
	"finance",
	"social",
	"content",
	"discovery",
	"procurement",
	"assistant",
	"imageai",
	"accountsuspension",
	"moderation",
	"delegation",
	"reviewqueue",
	"accountdeletion",
	"notification",
	"contentmatch",
	"preservation",
}

var ranks = func() map[string]int {
	m := make(map[string]int, len(Modules))
	for i, name := range Modules {
		m[name] = i
	}
	return m
}()

func Rank(schema string) (int, bool) {
	r, ok := ranks[schema]
	return r, ok
}
