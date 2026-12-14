# syntax=docker/dockerfile:1

# Cross-compiles on the build machine; only the final stage runs per platform.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine3.25 AS build
ARG TARGETOS TARGETARCH VERSION=0.0.0-dev
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
	-ldflags "-s -w -X github.com/rangertaha/hxe/internal.VERSION=$VERSION" \
	-o /out/hxe ./cmd/hxe

# Programs run with /bin/sh. Build on this image to add what they need.
FROM alpine:3.25
RUN apk add --no-cache tini \
	&& adduser -D -h /var/lib/hxe hxe
COPY --from=build /out/hxe /usr/bin/hxe
COPY packaging/docker.hcl /etc/hxe/agent.hcl
USER hxe
WORKDIR /var/lib/hxe
VOLUME /var/lib/hxe
EXPOSE 3143 9143
# tini reaps the program processes when their shims exit.
ENTRYPOINT ["/sbin/tini", "--", "hxe"]
CMD ["server", "--config", "/etc/hxe/agent.hcl"]
