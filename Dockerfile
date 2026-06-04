# syntax=docker/dockerfile:1
#
# azdomcp — Azure DevOps Server MCP server.
# Multi-stage: build a static Go binary, run it on a minimal Chainguard Wolfi base.
#
# Build:  docker build -t azdomcp .
# Run:    docker run --rm -p 8080:8080 \
#           -e AZDO_SERVER_URL=https://devops.yildizozan.com \
#           -e AZDO_COLLECTION=DefaultCollection \
#           -e AZDO_PAT=<token> \
#           azdomcp
# (Defaults to HTTP transport on :8080 — see ENV below. Provide the PAT via an
#  env var or a secret; never bake it into the image.)

# ---- build stage (runs on the native builder, cross-compiles to the target) ----
FROM --platform=$BUILDPLATFORM golang:1.26 AS build
WORKDIR /src

# Download modules first for better layer caching.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# Build a static, stripped binary (no CGO) for the requested target platform.
COPY . .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" \
        -o /out/azdomcp ./cmd/azdomcp

# ---- runtime stage: Chainguard Wolfi ----
FROM cgr.dev/chainguard/wolfi-base AS runtime

# CA roots for TLS to the on-prem Azure DevOps Server.
RUN apk add --no-cache ca-certificates-bundle

COPY --from=build /out/azdomcp /usr/local/bin/azdomcp

# Containers fit the HTTP transport (long-running, port-published). Bind all
# interfaces inside the container; publish/proxy it yourself. Override any of
# these at runtime. AZDO_SERVER_URL and AZDO_PAT are required and have no default.
ENV AZDO_TRANSPORT=http \
    AZDO_HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080

# Run unprivileged (numeric uid:gid; no named user needed).
USER 65532:65532

ENTRYPOINT ["/usr/local/bin/azdomcp"]
