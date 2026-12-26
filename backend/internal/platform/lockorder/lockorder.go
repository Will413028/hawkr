package lockorder

var Modules = []string{
	"identity",
	"media",
	"payment",
	"buyer",
	"seller",
	"contentmatch",
	"shipping",
	"prospect",
	"catalog",
	"cart",
	"coupon",
	"ordering",
	"review",
	"im",
	"crm",
	"social",
	"content",
	"discovery",
	"procurement",
	"assistant",
	"imageai",
	"accountsuspension",
	"delegation",
	"moderation",
	"reviewqueue",
	"offboarding",
	"notification",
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
