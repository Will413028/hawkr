package post

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestDelegatedCreateRejectsPublish(t *testing.T) {
	s := &Service{}
	_, err := s.Create(context.Background(), seller.Store{}, model.CreatePostInput{Body: "x", Publish: true}, &delegatedactor.Actor{SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009")})
	if err == nil {
		t.Fatal("代行者建立並發布應該被拒絕")
	}
}
