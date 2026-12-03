# Keep in sync with the toolchain in go.mod, otherwise the build downloads that toolchain.
# The build stage runs on the build host and cross-compiles, so no emulation is needed.
FROM --platform=$BUILDPLATFORM golang:1.27.1 AS build

ARG VERSION=dev
ARG COMMIT_HASH=unknown
ARG TARGETOS
ARG TARGETARCH

WORKDIR /src
COPY . .

# Same flags as the release binaries built with the Makefile.
RUN GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    make compile VERSION="${VERSION}" COMMIT_HASH="${COMMIT_HASH}" OUTPUT=/tunnelguard


FROM alpine:3.24.1

LABEL maintainer="soerenschneider"
# wg and wg-quick manage the interface; wg-quick needs iproute2 and iptables for
# routes and PostUp/PreDown hooks.
RUN apk add --no-cache wireguard-tools iproute2 iptables
COPY --from=build /tunnelguard /tunnelguard

# No USER: managing the WireGuard interface requires root or CAP_NET_ADMIN.
ENTRYPOINT ["/tunnelguard"]
