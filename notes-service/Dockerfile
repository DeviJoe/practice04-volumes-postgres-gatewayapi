FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /notes-service ./cmd/server

FROM alpine:3.22

WORKDIR /app

COPY --from=builder /notes-service /usr/local/bin/notes-service

EXPOSE 8080

CMD ["notes-service"]
