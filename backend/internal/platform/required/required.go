package required

import (
	"maps"
	"slices"
)

func Deps(constructor string, missing map[string]bool) {
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		if missing[name] {
			panic(constructor + "：Deps." + name + " 必填")
		}
	}
}
