FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS builder

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

RUN apk add --no-cache git ca-certificates

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X github.com/pitaya-md/sync/internal/server.Version=${VERSION}" -o /pitaya-sync ./cmd/server && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.source="https://github.com/pitaya-md/sync" \
	org.opencontainers.image.description="Pitaya sync server" \
	org.opencontainers.image.licenses="AGPL-3.0-or-later"

COPY --from=builder /pitaya-sync /usr/local/bin/pitaya-sync
COPY --from=builder --chown=nonroot:nonroot /data /data
EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/usr/local/bin/pitaya-sync"]
