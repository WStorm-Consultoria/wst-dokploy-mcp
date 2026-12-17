# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /wst-dokploy-mcp ./cmd/wst-dokploy-mcp

# Runtime stage
FROM alpine:3.21

RUN apk add --no-cache ca-certificates

COPY --from=builder /wst-dokploy-mcp /usr/local/bin/wst-dokploy-mcp

ENV MCP_TRANSPORT=http
ENV PORT=8080

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/wst-dokploy-mcp"]
