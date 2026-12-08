# syntax=docker/dockerfile:1
FROM golang:1.25.7-alpine@sha256:f6751d823c26342f9506c03797d2527668d095b0a15f1862cddb4d927a7a4ced

ARG PROTOC_VERSION=33.4
ARG PROTOC_GEN_GO_VERSION=1.36.11
ARG PROTOC_GEN_GO_GRPC_VERSION=1.6.1

RUN apk add --no-cache curl unzip ca-certificates

RUN set -eux; \
    case "$(apk --print-arch)" in \
        x86_64)  ARCH="x86_64" ;; \
        aarch64) ARCH="aarch_64" ;; \
        *) echo "Unsupported arch: $(apk --print-arch)"; exit 1 ;; \
    esac; \
    curl -fsSL "https://github.com/protocolbuffers/protobuf/releases/download/v${PROTOC_VERSION}/protoc-${PROTOC_VERSION}-linux-${ARCH}.zip" -o /tmp/protoc.zip; \
    unzip -q /tmp/protoc.zip -d /usr/local; \
    rm /tmp/protoc.zip; \
    chmod +x /usr/local/bin/protoc

RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v${PROTOC_GEN_GO_VERSION} \
 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v${PROTOC_GEN_GO_GRPC_VERSION}

ENV PATH="/root/go/bin:${PATH}"
WORKDIR /work
