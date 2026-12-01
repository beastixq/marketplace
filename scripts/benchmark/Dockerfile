FROM golang:1.25.0-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
COPY internal/model/ ./internal/model/
COPY cmd/benchmark/ ./cmd/benchmark/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOTOOLCHAIN=local CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /out/benchmark ./cmd/benchmark

FROM busybox:1.37.0-musl
COPY --from=build /out/benchmark /benchmark
ENV GOMAXPROCS=1
ENTRYPOINT ["/benchmark"]
