# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS build
ARG VERSION=v1.0.0
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X github.com/pplmx/caelum/internal/app.Version=${VERSION}" \
    -o /out/caelum ./cmd/caelum \
    && mkdir -p /out/data && touch /out/data/.keep

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/caelum /app/caelum
COPY --from=build /src/configs /app/configs
COPY --from=build --chown=65532:65532 /out/data /data
ENV CAELUM_DB_DSN=/data/caelum.db
EXPOSE 8080 9000
USER 65532:65532
ENTRYPOINT ["/app/caelum"]
