# syntax=docker/dockerfile:1.7

# Trivy's own release image, by digest only: its project was compromised in March 2026 and its tags moved. A bump takes
# a release that has been public for weeks, checks its signature and advisories, and changes TrivyName with it.
FROM ghcr.io/aquasecurity/trivy:0.76.2@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb AS trivy

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25 AS build

ARG TARGETARCH

WORKDIR /app

RUN apk add --no-cache ca-certificates

# No `go mod download`: go.mod lists every service's dependencies; go build fetches only this one's.
COPY go.mod go.sum ./
COPY internal internal
COPY services/scanner services/scanner
COPY scripts/third-party-notices.sh scripts/

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build,id=gobuild-$TARGETARCH \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags="-w -s" -o main ./services/scanner && \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH sh scripts/third-party-notices.sh ./services/scanner > go-modules.txt && \
    adduser -D -u 10001 scanner

FROM scratch
LABEL org.opencontainers.image.licenses="Elastic-2.0 AND Apache-2.0"

WORKDIR /app

COPY --from=build /etc/passwd /etc/passwd
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY LICENSE.md THIRD-PARTY-NOTICES.md /licenses/
COPY services/scanner/trivy-LICENSE.txt /licenses/
COPY --from=build /app/go-modules.txt /licenses/
COPY --from=trivy /usr/local/bin/trivy .
COPY --from=build /app/main .
USER 10001
ENTRYPOINT ["./main"]
