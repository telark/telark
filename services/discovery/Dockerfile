# syntax=docker/dockerfile:1.7

# Trivy's own release image, by digest only: its project was compromised in March 2026 and its tags moved. A bump takes
# a release that has been public for weeks, checks its signature and advisories, and changes TrivyName with it.
FROM ghcr.io/aquasecurity/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36 AS trivy

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25 AS build

ARG TARGETARCH

WORKDIR /app

RUN apk add --no-cache ca-certificates

# No `go mod download`: go.mod lists every service's dependencies; go build fetches only this one's.
COPY go.mod go.sum ./
COPY internal internal
COPY services/discovery services/discovery
COPY scripts/third-party-notices.sh scripts/

ENV GOEXPERIMENT=jsonv2 \
    GOMAXPROCS=0
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build,id=gobuild-$TARGETARCH \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build \
        -ldflags="-w -s -extldflags '-static'" \
        -trimpath \
        -buildvcs=false \
        -o main ./services/discovery && \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build \
        -ldflags="-w -s -extldflags '-static'" \
        -trimpath \
        -buildvcs=false \
        -o registry-reader ./services/discovery/cmd/registry-reader && \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build \
        -ldflags="-w -s -extldflags '-static'" \
        -trimpath \
        -buildvcs=false \
        -o scanner ./services/discovery/cmd/scanner && \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH sh scripts/third-party-notices.sh ./services/discovery > go-modules.txt

RUN adduser -D -u 10001 discovery

FROM scratch
LABEL org.opencontainers.image.licenses="Apache-2.0"
WORKDIR /app
COPY --from=build /etc/passwd /etc/passwd
# The registry reader and the scanner verify the registries' certificates.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY LICENSE.md THIRD-PARTY-NOTICES.md /licenses/
COPY services/discovery/trivy-LICENSE.txt /licenses/
COPY --from=build /app/go-modules.txt /licenses/
COPY --from=build /app/main .
COPY --from=build /app/registry-reader .
COPY --from=build /app/scanner .
COPY --from=trivy /usr/local/bin/trivy .
USER 10001
ENTRYPOINT ["./main"]