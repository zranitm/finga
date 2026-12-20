# syntax=docker/dockerfile:1
# One Dockerfile, from server/, with a stage per image: finga (the game, the default), migrate and testers (docker build --target migrate .).
# Each image holds its binary and its config file at its server/ path, and runs from /app as from server/.
# The build stage runs on the builder's own platform and cross-compiles for the target (docker buildx build --platform linux/arm64), so an arm64 image needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:5f45016684b61f62471a0fb44e9f5db16a4583df2cd2897c8e601123415c124d AS build
WORKDIR /src
COPY go.mod go.sum ./
# No cache mount here: the modules stay in this layer, which the registry cache keeps (a cache mount it doesn't).
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
ARG VERSION=dev
# The three binaries in one build, which every image's stage shares.
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X finga/internal/startup/wiring.version=${VERSION}" \
      -o /out/ ./cmd/finga ./cmd/migrate ./cmd/tools/testers

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime
WORKDIR /app
USER nonroot
ENTRYPOINT ["/app/app"]

FROM runtime AS migrate
COPY --from=build /out/migrate /app/app
COPY --from=build /src/cmd/migrate/config/config.yaml /app/cmd/migrate/config/

FROM runtime AS testers
COPY --from=build /src/cmd/tools/testers/config/config.yaml /app/cmd/tools/testers/config/
COPY data /app/data
COPY --from=build /out/testers /app/app

FROM runtime AS finga
COPY --from=build /src/config/config.yaml /app/config/
COPY data /app/data
COPY --from=build /out/finga /app/app
