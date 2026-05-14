# syntax=docker/dockerfile:1.7

# ---- Build stage ----------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE

WORKDIR /src
RUN apk add --no-cache git ca-certificates

# Cache deps
COPY go.mod go.sum* ./

# Build (run `go mod tidy` to populate go.sum from go.mod when absent)
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
      -o /out/fdi-edge ./cmd/gateway

# ---- Runtime stage --------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot AS runtime

# Tini for proper signal forwarding
COPY --from=build /out/fdi-edge /usr/local/bin/fdi-edge

USER 65532:65532
WORKDIR /var/lib/fdi

EXPOSE 9090 9100
ENTRYPOINT ["/usr/local/bin/fdi-edge"]
CMD ["--config", "/etc/fdi/gateway.yaml"]
