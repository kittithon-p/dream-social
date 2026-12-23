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
COPY scripts/licences ./scripts/licences
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/kittithon-p/dream-social/internal/app.Version=${VERSION}" -o /out/ ./cmd/...
# Third-party notices; the build fails when a linked module has a licence that is not allowed.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out-licenses && go run ./scripts/licences -out /out-licenses/THIRD_PARTY_NOTICES \
    && cp internal/analytics/fonts/Sarabun-OFL.txt /out-licenses/

# Fonts for PDF export in other scripts (SIL OFL 1.1, licence texts beside them), pinned to one google/fonts commit.
FROM alpine:3.25 AS fonts
ADD --checksum=sha256:bfb7bb691513f12e734dc346c03a03f784912432d7e3fa8e56efcf906fe86b3d \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosans/NotoSans%5Bwdth%2Cwght%5D.ttf /fonts/NotoSans-Regular.ttf
ADD --checksum=sha256:cee9892f9f0cc8fe882c9e9537ee6a89621d86ee7ceaf70b02e2b2b1c25c061a \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosans/OFL.txt /fonts/NotoSans-OFL.txt
ADD --checksum=sha256:14ec4af41f27482216d1c2229f417ff9b1425e1babb014e57d1d40d03229853e \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosansdevanagari/NotoSansDevanagari%5Bwdth%2Cwght%5D.ttf /fonts/NotoSansDevanagari-Regular.ttf
ADD --checksum=sha256:a216f6f8d85c7228093e0ee5e258d9d377e6671f68acb4db1930b29583d0f331 \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosansdevanagari/OFL.txt /fonts/NotoSansDevanagari-OFL.txt
ADD --checksum=sha256:a3041811a78c361b1de50f953c805e0244951c21c5bd412f7232ef0d899af0da \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosanssc/NotoSansSC%5Bwght%5D.ttf /fonts/NotoSansSC-Regular.ttf
ADD --checksum=sha256:1c05c68c34f9708415aada51f17e1b0092d2cea709bf4a94cd38114f9e73d7d9 \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosanssc/OFL.txt /fonts/NotoSansSC-OFL.txt
ADD --checksum=sha256:c2f3b4d463500a2ddcd3849cded1fceeb9fd6d1c32e6cbecd568453ba50fc68f \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosansjp/NotoSansJP%5Bwght%5D.ttf /fonts/NotoSansJP-Regular.ttf
ADD --checksum=sha256:1c05c68c34f9708415aada51f17e1b0092d2cea709bf4a94cd38114f9e73d7d9 \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosansjp/OFL.txt /fonts/NotoSansJP-OFL.txt
ADD --checksum=sha256:194018e6b2b293a7964f037b25c0249ce1418bc9ab3c971060a03aa57861e252 \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosanskr/NotoSansKR%5Bwght%5D.ttf /fonts/NotoSansKR-Regular.ttf
ADD --checksum=sha256:1c05c68c34f9708415aada51f17e1b0092d2cea709bf4a94cd38114f9e73d7d9 \
    https://raw.githubusercontent.com/google/fonts/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl/notosanskr/OFL.txt /fonts/NotoSansKR-OFL.txt
RUN chmod 0444 /fonts/*

# Video conversion only (docker compose --profile video): the same binaries plus ffmpeg (GPL, see NOTICE). The default
# image below stays without it.
FROM alpine:3.25 AS transcoder
RUN apk add --no-cache ffmpeg ca-certificates tzdata
COPY --from=build /out/ /app/
COPY LICENSE.md NOTICE /app/
COPY LICENSE.md NOTICE /licenses/
COPY --from=build /out-licenses/ /licenses/
USER 65532:65532
ENTRYPOINT ["/app/worker"]

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
COPY LICENSE.md NOTICE /app/
COPY LICENSE.md NOTICE /licenses/
COPY --from=build /out-licenses/ /licenses/
COPY --from=fonts /fonts /usr/share/fonts/dreamsocial
COPY --from=fonts /fonts/*-OFL.txt /licenses/
ENV ANALYTICS_FONT_DIR=/usr/share/fonts/dreamsocial
USER nonroot:nonroot
EXPOSE 8080 8081 8082 8083
ENTRYPOINT ["/app/api"]
CMD ["serve"]
