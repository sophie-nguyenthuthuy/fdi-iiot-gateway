# syntax=docker/dockerfile:1.7
FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev COMMIT=unknown BUILD_DATE
WORKDIR /src
COPY common ./common
COPY fleet ./fleet
WORKDIR /src/fleet
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/fleet ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/fleet /usr/local/bin/fleet
USER 65532:65532
EXPOSE 8082 9100
ENTRYPOINT ["/usr/local/bin/fleet"]
