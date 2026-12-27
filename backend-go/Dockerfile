FROM golang:1.26.10 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/server ./cmd/migrate ./cmd/seed ./cmd/simulator

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tesseract-ocr poppler-utils \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 65532 --home /nonexistent --shell /usr/sbin/nologin nonroot \
    && mkdir -p /data/documents \
    && chown nonroot:nonroot /data/documents
COPY --from=build /out/ /
COPY --from=build /src/migrations /migrations
WORKDIR /
USER nonroot
EXPOSE 8000
ENTRYPOINT ["/server"]
