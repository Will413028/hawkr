package discovery

import (
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/home"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/ranking"
)

type Orders = ranking.Orders

type OrderStats = ranking.OrderStats

type Products = ranking.Products

type Reviews = ranking.Reviews

const MaxRatingBatch = ranking.MaxRatingBatch

type RatingStats = ranking.RatingStats

type Stores = ranking.Stores

type Collections = home.Collections
