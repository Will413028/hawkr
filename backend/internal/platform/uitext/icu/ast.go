package icu

const MaxDepth = 2

type Message struct {
	Nodes []Node
}

type Node interface{ isNode() }

type Text struct{ Value string }

type Arg struct{ Name string }

type Select struct {
	Name     string
	Branches []Branch
}

type Plural struct {
	Name     string
	Branches []Branch
}

type Branch struct {
	Selector string
	Body     []Node
}

func (Text) isNode()   {}
func (Arg) isNode()    {}
func (Select) isNode() {}
func (Plural) isNode() {}

type UseKind int

const (
	UseArg UseKind = iota + 1

	UseSelect

	UsePlural
)

type Use struct {
	Name      string
	Kind      UseKind
	Selectors []string
}

func (m *Message) Uses() (uses []Use, conflict string) {
	index := map[string]int{}
	var walk func(nodes []Node)
	add := func(name string, kind UseKind, selectors []string) {
		i, ok := index[name]
		if !ok {
			index[name] = len(uses)
			uses = append(uses, Use{Name: name, Kind: kind, Selectors: append([]string(nil), selectors...)})
			return
		}
		switch {
		case uses[i].Kind == kind:
		case uses[i].Kind == UsePlural && kind == UseArg:
			return
		case uses[i].Kind == UseArg && kind == UsePlural:
			uses[i].Kind = UsePlural
		default:
			conflict = name
			return
		}
		for _, s := range selectors {
			found := false
			for _, e := range uses[i].Selectors {
				if e == s {
					found = true
					break
				}
			}
			if !found {
				uses[i].Selectors = append(uses[i].Selectors, s)
			}
		}
	}
	walk = func(nodes []Node) {
		for _, n := range nodes {
			switch n := n.(type) {
			case Arg:
				add(n.Name, UseArg, nil)
			case Select:
				add(n.Name, UseSelect, selectorsOf(n.Branches))
				for _, b := range n.Branches {
					walk(b.Body)
				}
			case Plural:
				add(n.Name, UsePlural, selectorsOf(n.Branches))
				for _, b := range n.Branches {
					walk(b.Body)
				}
			}
		}
	}
	walk(m.Nodes)
	return uses, conflict
}

func selectorsOf(bs []Branch) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.Selector
	}
	return out
}
