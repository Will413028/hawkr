package main

import "google.golang.org/protobuf/reflect/protoreflect"

type manifestEnum struct {
	Name        string `json:"name"`
	TSName      string `json:"tsName,omitempty"`
	TSModule    string `json:"tsModule,omitempty"`
	InCatalog   bool   `json:"inCatalog"`
	ServerOwned bool   `json:"serverOwned"`
}

type manifest struct {
	Enums []manifestEnum `json:"enums"`
}

func (m *Model) Manifest() ([]byte, error) {
	inCatalog := map[protoreflect.FullName]bool{}
	for _, f := range m.Funcs {
		if f.Kind == FuncNoun {
			inCatalog[f.Enum.Desc.FullName()] = true
		}
	}
	var out manifest
	out.Enums = []manifestEnum{}
	for _, e := range m.Schema.enums {
		me := manifestEnum{
			Name:        string(e.Desc.FullName()),
			InCatalog:   inCatalog[e.Desc.FullName()],
			ServerOwned: m.Schema.serverOwned[e.Desc.FullName()],
		}
		me.TSName = enumTypeName(e)
		me.TSModule = tsModule(e)
		out.Enums = append(out.Enums, me)
	}
	return marshalJSON(out)
}
