FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24 AS builder

ARG TARGETOS
ARG TARGETARCH
ARG GIT_TAG=dev
ENV CGO_ENABLED=0

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${GIT_TAG}" -o /raypulse .

FROM alpine:3.24.4

ARG GIT_TAG=dev
ARG GIT_COMMIT
LABEL org.opencontainers.image.title="RayPulse" \
      org.opencontainers.image.source="https://github.com/Peakora-VPN/RayPulse" \
      org.opencontainers.image.version="${GIT_TAG}" \
      org.opencontainers.image.revision="${GIT_COMMIT}"

RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates curl tzdata && \
    adduser -D -u 1000 appuser && \
    mkdir -p /app/geo && \
    chown -R appuser:appuser /app

WORKDIR /app
COPY --from=builder /raypulse /usr/bin/raypulse
COPY LICENSE ./

USER appuser
ENTRYPOINT ["/usr/bin/raypulse"]
