FROM golang:1.22-alpine AS builder

# Install gcc/musl-dev for CGO (required by go-sqlcipher)
RUN apk add --no-cache gcc musl-dev

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build with CGO enabled
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o waw-router .

# Stage 2: Minimal runtime image
FROM alpine:3.19

RUN apk add --no-cache tzdata ca-certificates

WORKDIR /app
COPY --from=builder /app/waw-router .
# Create data dir for SQLite
RUN mkdir -p /app/data

EXPOSE 38600

CMD ["/app/waw-router"]
