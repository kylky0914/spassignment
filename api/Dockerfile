# syntax=docker/dockerfile:1

# Builder: full Go toolchain, compiles a static binary. Also the image the
# `test` Compose service runs against (target: build), since it needs the
# toolchain and source tree that the runtime stage discards.
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./cmd/api

# Runtime: nothing but the binary and CA certs, per
# docs/adr/0009-local-container-topology.md.
FROM alpine:3.22 AS run
RUN apk add --no-cache ca-certificates
COPY --from=build /out/api /usr/local/bin/api

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
