//go:build integration

package discovery

import (
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/home"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/ranking"
)

type (
	Orders      = ranking.Orders
	Products    = ranking.Products
	Reviews     = ranking.Reviews
	Stores      = ranking.Stores
	Collections = home.Collections
)
