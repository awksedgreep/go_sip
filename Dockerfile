# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build static binary without CGO
RUN CGO_ENABLED=0 GOOS=linux go build \
    -a \
    -ldflags="-s -w" \
    -trimpath \
    -o go_sip \
    ./cmd/go_sip

# Install UPX for compression
RUN apk add --no-cache upx

# Compress binary (reduces size by 60-70%)
RUN upx --best --lzma go_sip

# Final stage - scratch (absolute minimum)
FROM scratch

WORKDIR /app

# Copy CA certificates for HTTPS (if needed)
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy compressed binary
COPY --from=builder /build/go_sip .

EXPOSE 5060/udp
EXPOSE 2427/udp
EXPOSE 20000-20019/udp

ENTRYPOINT ["./go_sip"]
CMD ["-sip-port", "5060", "-mgcp-port", "2427"]
