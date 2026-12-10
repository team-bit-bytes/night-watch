# syntax=docker/dockerfile:1

FROM golang:alpine AS builder
WORKDIR /src

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/night-watch ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /out/night-watch /usr/local/bin/night-watch

ENV PORT=8080
EXPOSE 8080

USER nobody
ENTRYPOINT ["/usr/local/bin/night-watch"]
