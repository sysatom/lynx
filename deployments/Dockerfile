FROM golang:1.27.5 AS builder

WORKDIR /opt/app

COPY . .

RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags "-X github.com/sysatom/lynx/version.Buildstamp=`date -u '+%Y-%m-%dT%H:%M:%SZ'` -X github.com/sysatom/lynx/version.Buildtags=`git describe --tags --always`" -o lynx github.com/sysatom/lynx/cmd/lynx

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata wget \
    && update-ca-certificates

WORKDIR /opt/app

COPY --from=builder /opt/app/lynx .
COPY --from=builder /opt/app/public ./public

RUN chmod +x lynx

ARG VERSION=dev
ARG BUILD_DATE=unknown
ARG VCS_REF=unknown

LABEL org.opencontainers.image.title="lynx" \
      org.opencontainers.image.description="Event hub for homelab and LAN" \
      org.opencontainers.image.url="https://github.com/sysatom/lynx" \
      org.opencontainers.image.source="https://github.com/sysatom/lynx" \
      org.opencontainers.image.version=${VERSION} \
      org.opencontainers.image.created=${BUILD_DATE} \
      org.opencontainers.image.revision=${VCS_REF}

HEALTHCHECK --interval=10s --timeout=5s --start-period=20s --retries=6 \
  CMD wget -qO- http://127.0.0.1:6123/readyz || exit 1

ENTRYPOINT ["/opt/app/lynx"]
CMD ["--config", "lynx.yaml"]
