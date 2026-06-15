# Stage 1: build
FROM golang:1.26-alpine3.23 AS builder
WORKDIR /app

COPY go.mod go.sum ./

RUN go mod download

COPY main.go .

RUN go build -o edgebuilder main.go

# Stage 2: run
FROM node:20-alpine AS runner

WORKDIR /app

RUN apk --no-cache add ca-certificates

RUN npm install -g wrangler

COPY --from=builder /app/edgebuilder .
ENV BOT_TOKEN=""

CMD ["./edgebuilder"]
