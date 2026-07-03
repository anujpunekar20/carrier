FROM golang:1.25-alpine AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -o /scraper ./cmd/scraper


FROM alpine:3.21

RUN apk add --no-cache ca-certificates

COPY --from=builder /api /api
COPY --from=builder /scraper /scraper

CMD ["/api"]
