# syntax=docker/dockerfile:1.7
ARG GO_VERSION
ARG GO_BASE_IMAGE=golang:${GO_VERSION}-alpine

FROM alpine:3.22@sha256:14358309a308569c32bdc37e2e0e9694be33a9d99e68afb0f5ff33cc1f695dce AS font
RUN apk --no-cache add ca-certificates curl
ARG NOTO_TC_URL=https://raw.githubusercontent.com/google/fonts/main/ofl/notosanstc/NotoSansTC%5Bwght%5D.ttf
ARG NOTO_TC_SHA256=864727d210d54f2537bbe23b3a839436c3992af72de9322af5270897246bd44f
RUN curl -fsSL -o /NotoSansTC.ttf "$NOTO_TC_URL" \
 && echo "$NOTO_TC_SHA256  /NotoSansTC.ttf" | sha256sum -c - \
 && head -c 4 /NotoSansTC.ttf | od -An -tx1 | grep -q '00 01 00 00'

FROM golang:${GO_VERSION}-alpine AS dev
RUN apk add --no-cache git tzdata
RUN go install github.com/air-verse/air@v1.63.0
ENV GOWORK=off
WORKDIR /app
COPY pkg/go.mod pkg/go.sum /app/pkg/
COPY services/invoice-service/go.mod services/invoice-service/go.sum /app/services/invoice-service/
RUN cd /app/services/invoice-service && go mod download
COPY --from=font /NotoSansTC.ttf /app/fonts/NotoSansTC.ttf
ENV RECEIPT_FONT_PATH=/app/fonts/NotoSansTC.ttf
CMD ["air", "-c", "services/invoice-service/.air.toml"]

FROM ${GO_BASE_IMAGE} AS builder
WORKDIR /workspace
COPY pkg ./pkg
COPY services/invoice-service ./services/invoice-service
WORKDIR /workspace/services/invoice-service
ENV GOWORK=off
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-w -s" \
        -o /out/invoice-service ./cmd/invoice-service

FROM alpine:3.22@sha256:14358309a308569c32bdc37e2e0e9694be33a9d99e68afb0f5ff33cc1f695dce AS prod
RUN apk --no-cache add ca-certificates wget tzdata \
 && addgroup -S hawkr && adduser -S hawkr -G hawkr
WORKDIR /app
COPY --from=builder /out/invoice-service .
COPY --from=font /NotoSansTC.ttf /app/fonts/NotoSansTC.ttf
ENV RECEIPT_FONT_PATH=/app/fonts/NotoSansTC.ttf
ENV HTTP_PORT=10040
ENV GRPC_PORT=10041
ENV INVOICE_SERVICE_FILE_PORT=10042
USER hawkr
EXPOSE 10040 10041 10042
CMD ["./invoice-service"]
