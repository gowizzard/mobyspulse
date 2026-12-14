# syntax=docker/dockerfile:1

# Dockerfile for the Moby's Pulse application.
# The binary is compiled statically in the build stage and copied into an empty image, so the production image
# contains nothing but the application itself.

########################################################################################################################

# This phase compiles the source code natively on the build platform and cross-compiles for the target platform.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/mobyspulse ./cmd/mobyspulse

########################################################################################################################

# The production image has no shell and no package manager. The process runs as an unprivileged user, the health
# check is performed by the binary itself.
FROM scratch AS production
ENV TZ="Europe/Berlin"
COPY --from=build /out/mobyspulse /app/mobyspulse
USER 65532:65532
EXPOSE 3000
ENTRYPOINT ["/app/mobyspulse"]
HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD ["/app/mobyspulse", "healthcheck"]
