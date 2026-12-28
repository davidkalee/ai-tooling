# syntax=docker/dockerfile:1
# Build from the repo root, because the image includes the skills:
#   docker build -f runner/rust/Dockerfile -t ai-tooling-runner .

FROM rust:1.100-slim-trixie AS build
WORKDIR /src
COPY runner/rust/ .
# The cache mounts keep compiled dependencies between builds. They aren't part
# of the image, so the program is copied out of them.
RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/src/target \
    cargo build --release --locked --bin runner \
    && cp target/release/runner /usr/local/bin/runner

FROM debian:trixie-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home runner
COPY --from=build /usr/local/bin/runner /usr/local/bin/runner
WORKDIR /app
COPY CLAUDE.md ./
COPY .claude/ .claude/
COPY context/ context/
USER runner
EXPOSE 8080
CMD ["runner"]
