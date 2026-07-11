# syntax=docker/dockerfile:1

# ---- Builder stage ----
FROM golang:1.25-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /api ./cmd/api

# ---- Runtime stage ----
FROM alpine:3.20

RUN addgroup -g 1000 apigroup && adduser -D -u 1000 -G apigroup apiuser

COPY --from=builder /api /api
RUN chmod +x /api

USER apiuser

EXPOSE 8090

ENTRYPOINT ["/api"]
