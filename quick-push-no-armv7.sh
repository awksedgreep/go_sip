#!/bin/bash
set -e

# Multi-arch build script for AMD64 and ARM64 only
# ARM/v7 builds are skipped due to emulation issues on macOS
# Note: Requires GitHub token with 'write:packages' scope
# Use: gh auth refresh -h github.com -s write:packages

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${BLUE}╔════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║  Go SIP/MGCP Docker Build & Push to GHCR      ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════╝${NC}"
echo ""

# Check if Podman is installed
if ! command -v podman &> /dev/null; then
    echo -e "${RED}✗ Podman not found. Please install Podman first.${NC}"
    exit 1
fi

# Check if manifest is available
if ! podman manifest --help &>/dev/null; then
    echo -e "${RED}✗ Podman manifest not available. Please update Podman to 3.0+${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Podman with manifest support found${NC}"
echo ""

# Check if gh CLI is available and authenticated
if command -v gh &> /dev/null; then
    if gh auth status &>/dev/null; then
        echo -e "${GREEN}✓ Found gh CLI authentication${NC}"
        GITHUB_USERNAME=$(gh api user -q .login)
        echo -e "${GREEN}✓ Using GitHub user: ${GITHUB_USERNAME}${NC}"
        USE_GH_AUTH=true
    else
        echo -e "${YELLOW}⚠ gh CLI found but not authenticated${NC}"
        USE_GH_AUTH=false
    fi
else
    echo -e "${YELLOW}⚠ gh CLI not found (install with: brew install gh)${NC}"
    USE_GH_AUTH=false
fi

# Get GitHub username if not using gh
if [ -z "$GITHUB_USERNAME" ]; then
    echo -e "${YELLOW}Enter your GitHub username:${NC}"
    read -r GITHUB_USERNAME
    export GITHUB_USERNAME
fi

# Get repository name (default: go-sip)
echo -e "${YELLOW}Enter repository name [default: go-sip]:${NC}"
read -r REPO_NAME
REPO_NAME=${REPO_NAME:-go-sip}

# Full image name
IMAGE_NAME="${GITHUB_USERNAME}/${REPO_NAME}"
REGISTRY="ghcr.io"
FULL_IMAGE="${REGISTRY}/${IMAGE_NAME}"

echo ""
echo -e "${BLUE}Image will be pushed to: ${GREEN}${FULL_IMAGE}${NC}"
echo ""

# Check if already logged in
if podman info 2>/dev/null | grep -q "${REGISTRY}"; then
    echo -e "${GREEN}✓ Already logged in to ${REGISTRY}${NC}"
else
    echo -e "${YELLOW}Not logged in to ${REGISTRY}${NC}"
    echo ""

    # Try to use gh CLI for authentication
    if [ "$USE_GH_AUTH" = true ]; then
        echo "Using gh CLI to get authentication token..."
        echo -e "${YELLOW}Note: Token must have 'write:packages' scope${NC}"
        GITHUB_TOKEN=$(gh auth token)

        if [ -z "$GITHUB_TOKEN" ]; then
            echo -e "${RED}✗ Failed to get token from gh CLI${NC}"
            exit 1
        fi

        echo "Logging in to ${REGISTRY} with gh credentials..."
        if echo "$GITHUB_TOKEN" | podman login ${REGISTRY} -u "${GITHUB_USERNAME}" --password-stdin; then
            echo -e "${GREEN}✓ Login successful${NC}"
        else
            echo -e "${RED}✗ Login failed${NC}"
            exit 1
        fi
    else
        echo "You need a GitHub Personal Access Token with 'write:packages' permission"
        echo "Create one at: https://github.com/settings/tokens"
        echo ""
        echo "Or install and authenticate with gh CLI:"
        echo "  brew install gh"
        echo "  gh auth login"
        echo ""
        echo -e "${YELLOW}Enter your GitHub token (input hidden):${NC}"
        read -rs GITHUB_TOKEN
        echo ""

        if [ -z "$GITHUB_TOKEN" ]; then
            echo -e "${RED}✗ Token cannot be empty${NC}"
            exit 1
        fi

        echo "Logging in to ${REGISTRY}..."
        if echo "$GITHUB_TOKEN" | podman login ${REGISTRY} -u "${GITHUB_USERNAME}" --password-stdin; then
            echo -e "${GREEN}✓ Login successful${NC}"
        else
            echo -e "${RED}✗ Login failed${NC}"
            exit 1
        fi
    fi
fi

echo ""

# Get version tag
echo -e "${YELLOW}Enter version tag [default: latest]:${NC}"
read -r VERSION
VERSION=${VERSION:-latest}

echo ""
echo -e "${BLUE}═══════════════════════════════════════════════${NC}"
echo -e "${BLUE}Build Configuration:${NC}"
echo -e "${BLUE}═══════════════════════════════════════════════${NC}"
echo -e "  Registry:      ${GREEN}${REGISTRY}${NC}"
echo -e "  Image:         ${GREEN}${IMAGE_NAME}${NC}"
echo -e "  Version:       ${GREEN}${VERSION}${NC}"
echo -e "  Full name:     ${GREEN}${FULL_IMAGE}:${VERSION}${NC}"
echo -e "  Platforms:     ${GREEN}linux/amd64, linux/arm64${NC} ${YELLOW}(ARM/v7 skipped due to emulation issues)${NC}"
echo -e "${BLUE}═══════════════════════════════════════════════${NC}"
echo ""

echo -e "${YELLOW}Proceed with build and push? [y/N]:${NC}"
read -r CONFIRM

if [[ ! "$CONFIRM" =~ ^[Yy]$ ]]; then
    echo -e "${YELLOW}Cancelled.${NC}"
    exit 0
fi

echo ""
echo -e "${BLUE}Building multi-arch images with Podman...${NC}"
echo "This may take 3-5 minutes..."
echo ""

# Create manifest
MANIFEST_NAME="${FULL_IMAGE}:${VERSION}"
podman manifest create ${MANIFEST_NAME}

# Build for each platform and add to manifest
echo "Building linux/amd64..."
podman build --platform linux/amd64 --tag ${MANIFEST_NAME}-amd64 .
podman manifest add ${MANIFEST_NAME} ${MANIFEST_NAME}-amd64

echo ""
echo "Building linux/arm64..."
podman build --platform linux/arm64 --tag ${MANIFEST_NAME}-arm64 .
podman manifest add ${MANIFEST_NAME} ${MANIFEST_NAME}-arm64

# Push manifest
echo ""
echo "Pushing manifest..."
podman manifest push ${MANIFEST_NAME} ${MANIFEST_NAME}

# Also tag and push as latest
if [ "${VERSION}" != "latest" ]; then
    podman tag ${MANIFEST_NAME} ${FULL_IMAGE}:latest
    podman push ${FULL_IMAGE}:latest
fi

if [ $? -eq 0 ]; then
    echo ""
    echo -e "${GREEN}╔════════════════════════════════════════════════╗${NC}"
    echo -e "${GREEN}║          Build and Push Successful! 🎉         ║${NC}"
    echo -e "${GREEN}╚════════════════════════════════════════════════╝${NC}"
    echo ""
    echo -e "${BLUE}Images pushed:${NC}"
    echo -e "  • ${GREEN}${FULL_IMAGE}:${VERSION}${NC}"
    if [ "${VERSION}" != "latest" ]; then
        echo -e "  • ${GREEN}${FULL_IMAGE}:latest${NC}"
    fi
    echo ""
    echo -e "${BLUE}Supported architectures:${NC}"
    echo -e "  • ${GREEN}linux/amd64${NC} (x86_64 servers, Intel/AMD CPUs)"
    echo -e "  • ${GREEN}linux/arm64${NC} (ARM 64-bit, MikroTik RB5009, RPi 4+)"
    echo -e "  ${YELLOW}Note: ARM/v7 build skipped due to QEMU emulation exec format errors${NC}"
    echo ""
    echo -e "${BLUE}Pull and run with:${NC}"
    echo -e "${GREEN}  podman pull ${FULL_IMAGE}:${VERSION}${NC}"
    echo -e "${GREEN}  podman run -d --network host ${FULL_IMAGE}:${VERSION}${NC}"
    echo ""
    echo -e "${BLUE}View on GitHub:${NC}"
    echo -e "  https://github.com/${GITHUB_USERNAME}/${REPO_NAME}/pkgs/container/${REPO_NAME}"
    echo ""
    echo -e "${YELLOW}💡 Tip: Make your package public in GitHub settings to allow unauthenticated pulls${NC}"
    echo ""
else
    echo ""
    echo -e "${RED}✗ Build failed. Check the output above for errors.${NC}"
    exit 1
fi
