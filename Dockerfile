# Dockerfile - Multi-stage production build for CRM

# Stage 1: Build frontend
FROM node:24-alpine AS frontend-builder

WORKDIR /app/web

# Copy package files
COPY web/package*.json ./

# Install dependencies
RUN npm ci

# Copy frontend source
COPY web/ ./

# Build production assets
RUN npm run build


# Stage 2: Build Go binary
FROM golang:1.27.5-alpine AS go-builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build binary with version info (pure-Go modernc.org/sqlite needs no CGO)
ARG VERSION=dev
ARG BUILD_ID=unknown
ARG GIT_SHA=unknown

ENV CGO_ENABLED=0

RUN go build -ldflags="-X main.version=${VERSION} -X main.buildID=${BUILD_ID} -X main.gitSHA=${GIT_SHA} -s -w" -o /app/crm ./cmd/crm


# Stage 3: Production runtime
FROM alpine:3.20 AS runtime

# Install runtime dependencies
RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    curl \
    && addgroup -g 1000 -S crm \
    && adduser -u 1000 -S crm -G crm

WORKDIR /app

# Copy binary, frontend assets, and changelog (migrations are embedded in binary)
COPY --from=go-builder /app/crm /app/crm
COPY --from=go-builder /app/CHANGELOG.md /app/CHANGELOG.md
COPY --from=frontend-builder /app/web/dist /app/web/dist

# Create writable data/log directories owned by crm; binary and assets stay read-only
RUN mkdir -p /app/data /app/logs && chown -R crm:crm /app/data /app/logs

# Switch to non-root user
USER crm

# Environment variables
ENV CRM_DATABASE_PATH=/app/data/crm.db \
    CRM_HTTP_HOST=0.0.0.0 \
    CRM_HTTP_PORT=8080 \
    CRM_LOG_FORMAT=json \
    CRM_LOG_LEVEL=info \
    CRM_ENV=production \
    CRM_SECURITY_SESSION_COOKIE_SECURE=true \
    CRM_SECURITY_CSRF_ENABLED=true \
    GOMEMLIMIT=400MiB

# Expose port
EXPOSE 8080

# Health check (checks database readiness)
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:8080/ready || exit 1

# Run the application
ENTRYPOINT ["/app/crm"]