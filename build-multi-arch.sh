#!/bin/bash

# Clean old builds
rm -rf dist
mkdir -p dist

echo "Building for multiple architectures..."

# Linux ARM64 (newer MikroTik like RB5009)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/go_sip-linux-arm64 ./cmd/go_sip
echo "✓ Built linux-arm64 (64-bit ARM)"

# Linux ARMv7 (older MikroTik devices)
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/go_sip-linux-armv7 ./cmd/go_sip
echo "✓ Built linux-armv7 (32-bit ARM)"

# Linux MIPS (very old routers)
GOOS=linux GOARCH=mipsle CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/go_sip-linux-mipsle ./cmd/go_sip
echo "✓ Built linux-mipsle (MIPS little-endian)"

# Linux x86_64 (standard servers)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/go_sip-linux-amd64 ./cmd/go_sip
echo "✓ Built linux-amd64 (64-bit x86)"

echo ""
echo "Build complete! Sizes:"
ls -lh dist/
