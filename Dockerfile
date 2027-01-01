FROM node:22-alpine AS web

WORKDIR /web

COPY web/app/package.json web/app/package-lock.json web/app/.npmrc ./
RUN npm ci

COPY web/app ./
RUN npm run build


FROM golang:1.26-alpine AS builder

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
COPY --from=web /web/build /web

ENV WEB_DIR=/web

# Neither program writes to disk, so they run as nobody.
USER 65534:65534

CMD ["/api"]
