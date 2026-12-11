# Build Go API + embedded SQL migrations
FROM golang:1.25-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/goshop-api ./cmd/shop

# Minimal runtime image
FROM alpine:3.20

RUN adduser -D -H -u 10001 goshop

COPY --from=builder /out/goshop-api /usr/local/bin/goshop-api

USER goshop
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/goshop-api"]
