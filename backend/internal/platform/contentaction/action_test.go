package contentaction

import (
	"errors"
	"testing"
	"uuid"
)

func TestImageChoiceIsRequiredExactlyWhenTheContentHasImages(t *testing.T) {
	first, second := uuid.NewV7(), uuid.NewV7()
	available := []uuid.UUID{first, second}
	for name, test := range map[string]struct {
		choice    *ImageChoice
		available []uuid.UUID
		want      error
		chosen    int
	}{
		"no choice for images":       {nil, available, ErrImageChoiceRequired, 0},
		"choice without images":      {&ImageChoice{}, nil, ErrImageChoiceNotAllowed, 0},
		"no choice without images":   {nil, nil, nil, 0},
		"none of the images":         {&ImageChoice{}, available, nil, 0},
		"one image":                  {&ImageChoice{AssetIDs: []uuid.UUID{second}}, available, nil, 1},
		"an image of other content":  {&ImageChoice{AssetIDs: []uuid.UUID{uuid.NewV7()}}, available, ErrImageNotInContent, 0},
		"the same image named twice": {&ImageChoice{AssetIDs: []uuid.UUID{first, first}}, available, ErrImageRepeated, 0},
	} {
		chosen, err := test.choice.Select(test.available)
		if !errors.Is(err, test.want) || len(chosen) != test.chosen {
			t.Errorf("%s: chosen=%v err=%v", name, chosen, err)
		}
	}
}
