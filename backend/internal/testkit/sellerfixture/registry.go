//go:build integration

package sellerfixture

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
)

func NewRegistry() (*seller.Registry, error) {
	client, err := gcis.New(gcis.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	return seller.NewRegistry(client), nil
}
