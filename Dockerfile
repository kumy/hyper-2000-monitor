# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS builder
WORKDIR /app

ENV CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -ldflags="-s -w" -o /app/hyper2000-monitor ./cmd/hyper2000-monitor

FROM scratch
WORKDIR /
COPY --from=builder /app/hyper2000-monitor /hyper2000-monitor
USER nonroot:nonroot
ENTRYPOINT ["/hyper2000-monitor"]
