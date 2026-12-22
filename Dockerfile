# syntax=docker/dockerfile:1.7
# One image, four entrypoints: api (default), worker, scheduler, mcp-server.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY api ./api
COPY cmd ./cmd
COPY db ./db
COPY internal ./internal
COPY apps/web/i18n ./apps/web/i18n
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/kittithon-p/dream-social/internal/app.Version=${VERSION}" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
USER nonroot:nonroot
EXPOSE 8080 8081 8082 8083
ENTRYPOINT ["/app/api"]
CMD ["serve"]
