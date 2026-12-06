FROM golang:1.27 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -ldflags="-s -w" -o /core ./cmd/v2

FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S -g 65532 nonroot \
 && adduser -S -u 65532 -G nonroot -H -s /sbin/nologin nonroot
COPY --from=build /core /core
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/core", "api"]
