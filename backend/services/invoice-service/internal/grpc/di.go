package grpc

import (
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	grpclib "google.golang.org/grpc"
)

var Module = fx.Module("grpc",
	fx.Provide(NewInvoiceServer),
	fx.Invoke(func(server *grpclib.Server, handler *InvoiceServer, calendar *usecase.BusinessCalendarMirror) {
		pb.RegisterInvoiceServiceServer(server, handler.WithCalendarMirror(calendar))
	}),
)
