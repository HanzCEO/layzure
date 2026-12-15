FROM golang:1.25-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/layzure ./cmd/layzure

FROM alpine:3.23 AS app
RUN apk add --no-cache ca-certificates
COPY --from=go-build /out/layzure /usr/local/bin/layzure
ENTRYPOINT ["/usr/local/bin/layzure"]

FROM ghcr.io/docker-mailserver/docker-mailserver:17.0.0@sha256:b629a98d116e423cd99439e72f12460f70638206ae5406bd621f55690ddc2e6b AS mail
COPY --from=go-build /out/layzure /usr/local/bin/layzure
COPY deploy/start-mail /usr/local/bin/start-layzure-mail
CMD ["/usr/local/bin/start-layzure-mail"]
