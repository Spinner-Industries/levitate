# No `# syntax=` directive: it makes BuildKit start a separate Dockerfile
# frontend for every build, which proved unreliable under parallel builds.
# BuildKit's built-in frontend handles everything used here.
# Build context must be the repository root, not this directory.
# docker-compose.yml sets context: ../.. to ensure this.

FROM golang:1.26-alpine AS builder
WORKDIR /app

# Write the workspace file before any COPY so it's available for dependency resolution
RUN printf 'go 1.26.0\n\nuse (\n\t./auth-kit\n\t./levitate/api\n)\n' > go.work

# Copy go.mod/go.sum first — this layer only invalidates when dependencies change,
# not when source code changes.
COPY auth-kit/go.mod auth-kit/go.sum ./auth-kit/
COPY levitate/api/go.mod levitate/api/go.sum ./levitate/api/

# Download dependencies. The cache mount persists the module cache on the host
# between builds so this is nearly instant when deps haven't changed.
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd levitate/api && go mod download

# Copy source after deps — changes here don't bust the download layer above.
COPY auth-kit/ ./auth-kit/
COPY levitate/api/ ./levitate/api/

WORKDIR /app/levitate/api

# Build. Cache mounts mean only changed packages are recompiled.
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -o /app/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux go build -o /app/load-testset ./cmd/load-testset

# The local stack's test-set loader (docker-compose.yml, `target: testset`).
# It is its own stage so the shipped image, the last stage, never carries a
# binary that writes a test admin into whatever database it is pointed at.
FROM alpine:3.23 AS testset
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/load-testset .
CMD ["./load-testset"]

FROM alpine:3.23
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/migrate .
EXPOSE 8080
CMD ["./server"]
