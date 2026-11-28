# Decibel Server in a container. Build from the server/ folder:
#   docker build -t decibel-server .
# Run with tools/docker/compose.yaml (keeps decibel.toml + data in one volume).
# The Go build runs on the build machine and cross-compiles (fast arm64 images for Raspberry Pi).
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
ARG TARGETOS=linux TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o /out/decibel ./cmd/decibel \
 && mkdir -p /out/data

# No shell, no package manager, runs as a normal user (uid 65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/decibel /usr/local/bin/decibel
COPY --from=build --chown=65532:65532 /out/data /srv/decibel
WORKDIR /srv/decibel
ENV DECIBEL_CONTAINER=1
VOLUME /srv/decibel
# One port for everything: HTTPS + WebSocket on TCP, voice on UDP.
EXPOSE 7700/tcp 7700/udp
ENTRYPOINT ["/usr/local/bin/decibel"]
CMD ["--config", "/srv/decibel/decibel.toml", "--data", "/srv/decibel/data"]
