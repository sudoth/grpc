FROM golang:1.25.3 AS builder

WORKDIR /app
COPY . .
WORKDIR /app/client
RUN go mod tidy
RUN go build -o blog-client .

FROM debian:12-slim
WORKDIR /app
COPY --from=builder /app/client/blog-client .
CMD ["./blog-client"]
