package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/config"
	"go.uber.org/fx"
)

var Module = fx.Module("handler",
	fx.Provide(NewHolder),
)

func NewHolder(cfg *config.Config) *Holder {
	return &Holder{Docs: NewDocs(cfg.Docs)}
}
