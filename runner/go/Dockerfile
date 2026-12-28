# syntax=docker/dockerfile:1
# Build from the repo root, because the image includes the skills:
#   docker build -f runner/go/Dockerfile -t ai-tooling-runner-go .

# Compile on the build machine's own architecture. Go can target another one,
# such as the ARM64 that AgentCore uses by default.
FROM --platform=$BUILDPLATFORM golang:1.27-trixie AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY runner/go/ .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /runner .

FROM debian:trixie-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home runner
COPY --from=build /runner /usr/local/bin/runner
WORKDIR /app
COPY CLAUDE.md ./
COPY .claude/ .claude/
COPY context/ context/
USER runner
EXPOSE 8080
CMD ["runner"]
