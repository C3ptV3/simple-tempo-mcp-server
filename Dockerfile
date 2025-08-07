# Multi-stage Dockerfile with security best practices
FROM golang:1.21-alpine AS builder

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates tzdata

# Create build directory
WORKDIR /build

# Copy Go module files
COPY go.mod ./

# Download dependencies
RUN go mod download

# Copy source code
COPY cmd/ ./cmd/

# Build static binary with optimizations
RUN CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=amd64 \
    go build \
    -ldflags='-w -s -extldflags "-static"' \
    -a \
    -o tempo-mcp-server \
    ./cmd/server

# Final image - using Alpine for better compatibility
FROM alpine:3.19

# Install ca-certificates and create non-root user
RUN apk --no-cache add ca-certificates \
    && addgroup -g 1000 appgroup \
    && adduser -u 1000 -G appgroup -s /bin/sh -D appuser

# Copy binary from builder
COPY --from=builder /build/tempo-mcp-server /usr/local/bin/tempo-mcp-server

# Default environment
ENV TEMPO_URL=http://localhost:3200

# Use non-root user
USER appuser

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD pgrep tempo-mcp-server || exit 1

ENTRYPOINT ["/usr/local/bin/tempo-mcp-server"]