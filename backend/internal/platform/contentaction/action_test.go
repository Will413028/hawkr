package contentaction

import (
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestImageChoiceIsRequiredExactlyWhenTheContentHasImages(t *testing.T) {
	first, second := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	available := []ids.AssetID{first, second}
	for name, test := range map[string]struct {
		choice    *ImageChoice
		available []ids.AssetID
		want      error
		chosen    int
	}{
		"no choice for images":       {nil, available, ErrImageChoiceRequired, 0},
		"choice without images":      {&ImageChoice{}, nil, ErrImageChoiceNotAllowed, 0},
		"no choice without images":   {nil, nil, nil, 0},
		"none of the images":         {&ImageChoice{}, available, nil, 0},
		"one image":                  {&ImageChoice{AssetIDs: []ids.AssetID{second}}, available, nil, 1},
		"an image of other content":  {&ImageChoice{AssetIDs: []ids.AssetID{ids.New[ids.AssetID](uuid.NewV7)}}, available, ErrImageNotInContent, 0},
		"the same image named twice": {&ImageChoice{AssetIDs: []ids.AssetID{first, first}}, available, ErrImageRepeated, 0},
	} {
		chosen, err := test.choice.Select(test.available)
		if !errors.Is(err, test.want) || len(chosen) != test.chosen {
			t.Errorf("%s: chosen=%v err=%v", name, chosen, err)
		}
	}
}
