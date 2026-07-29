FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY server.go .
RUN CGO_ENABLED=0 GOOS=linux go build -o mock-downstream server.go

FROM alpine:3.18
WORKDIR /root/
COPY --from=builder /app/mock-downstream .
EXPOSE 8081
CMD ["./mock-downstream"]
