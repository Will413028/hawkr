package registry

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
)

func (Registry) All() []Entry { return All() }

func Delivered(entries []Entry, a model.Audience, c model.PrefCategory, ch model.Channel) bool {
	if !model.Delivers(a, c, ch) {
		return false
	}
	return slices.ContainsFunc(entries, func(e Entry) bool {
		s := e.Spec()
		return s.Reaches(a) && s.Category == c && slices.Contains(s.Channels, ch)
	})
}

func TypeNames(entries []Entry, a model.Audience, category *model.PrefCategory) []string {
	names := []string{}
	for _, e := range entries {
		s := e.Spec()
		if s.Reaches(a) && (category == nil || s.Category == *category) {
			names = append(names, s.Name)
		}
	}
	return names
}
