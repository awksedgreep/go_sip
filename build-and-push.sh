#!/bin/bash
set -e

# Configuration
REGISTRY="ghcr.io"
IMAGE_NAME="${GITHUB_REPOSITORY:-yourusername/go-sip}"
VERSION="${1:-latest}"

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}Building and pushing multi-arch images to ${REGISTRY}${NC}"
echo "Image: ${REGISTRY}/${IMAGE_NAME}:${VERSION}"
echo ""

# Check if logged in to GHCR
if ! podman info 2>/dev/null | grep -q "ghcr.io"; then
    echo -e "${YELLOW}Not logged in to GHCR. Attempting login...${NC}"
    if [ -n "${GITHUB_TOKEN}" ]; then
        echo "${GITHUB_TOKEN}" | podman login ghcr.io -u "${GITHUB_ACTOR:-${USER}}" --password-stdin
    else
        echo -e "${RED}ERROR: GITHUB_TOKEN not set. Please login manually:${NC}"
        echo "  echo \$GITHUB_TOKEN | podman login ghcr.io -u USERNAME --password-stdin"
        exit 1
    fi
fi

# Check if buildx/manifest is available
if ! podman manifest --help &>/dev/null; then
    echo -e "${RED}ERROR: podman manifest not available. Please update Podman to 3.0+${NC}"
    exit 1
fi

# Build and push multi-arch image
echo ""
echo -e "${GREEN}Building for multiple architectures...${NC}"
echo "Platforms: linux/amd64, linux/arm64, linux/arm/v7"
echo ""

# Create manifest
MANIFEST_NAME="${REGISTRY}/${IMAGE_NAME}:${VERSION}"
podman manifest create ${MANIFEST_NAME}

# Build for each platform and add to manifest
echo "Building linux/amd64..."
podman build --platform linux/amd64 --tag ${MANIFEST_NAME}-amd64 .
podman manifest add ${MANIFEST_NAME} ${MANIFEST_NAME}-amd64

echo "Building linux/arm64..."
podman build --platform linux/arm64 --tag ${MANIFEST_NAME}-arm64 .
podman manifest add ${MANIFEST_NAME} ${MANIFEST_NAME}-arm64

echo "Building linux/arm/v7..."
podman build --platform linux/arm/v7 --tag ${MANIFEST_NAME}-armv7 .
podman manifest add ${MANIFEST_NAME} ${MANIFEST_NAME}-armv7

# Push manifest
echo "Pushing manifest..."
podman manifest push ${MANIFEST_NAME} ${MANIFEST_NAME}

# Also tag as latest
if [ "${VERSION}" != "latest" ]; then
    podman tag ${MANIFEST_NAME} ${REGISTRY}/${IMAGE_NAME}:latest
    podman push ${REGISTRY}/${IMAGE_NAME}:latest
fi

echo ""
echo -e "${GREEN}✓ Build and push complete!${NC}"
echo ""
echo "Images pushed:"
echo "  ${REGISTRY}/${IMAGE_NAME}:${VERSION}"
echo "  ${REGISTRY}/${IMAGE_NAME}:latest"
echo ""
echo "Pull with:"
echo "  podman pull ${REGISTRY}/${IMAGE_NAME}:${VERSION}"
echo ""
echo "Run with:"
echo "  podman run -d --network host ${REGISTRY}/${IMAGE_NAME}:${VERSION}"
echo ""
echo "Supported architectures:"
echo "  - linux/amd64 (x86_64 servers, Intel/AMD CPUs)"
echo "  - linux/arm64 (ARM64, MikroTik RB5009, Raspberry Pi 4)"
echo "  - linux/arm/v7 (ARM 32-bit, MikroTik hEX S, older RPi)"
