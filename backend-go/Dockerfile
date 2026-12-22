FROM golang:1.26.10 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/server ./cmd/migrate ./cmd/seed ./cmd/simulator
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /
COPY --from=build /src/migrations /migrations
WORKDIR /
EXPOSE 8000
ENTRYPOINT ["/server"]
