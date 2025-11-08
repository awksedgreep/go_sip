# Podman Quick Start - Build and Push to GHCR

This is a quick guide for building and pushing your go_sip container images to GitHub Container Registry using Podman.

## Prerequisites

```bash
# Check Podman version (need 3.0+)
podman --version

# Should show: podman version 3.x.x or higher
```

If you don't have Podman 3.0+:
```bash
# macOS
brew install podman

# Fedora/RHEL/CentOS
sudo dnf install podman

# Ubuntu/Debian
sudo apt-get install podman
```

## Step 1: Get GitHub Token

1. Go to: https://github.com/settings/tokens
2. Click "Generate new token (classic)"
3. Name it: `GHCR Push Token`
4. Select scopes:
   - ✅ `write:packages`
   - ✅ `read:packages`
5. Click "Generate token"
6. **Copy the token** (starts with `ghp_`)

## Step 2: Login to GHCR

```bash
# Set your GitHub username
export GITHUB_USERNAME="your-github-username"

# Set your token (paste it here)
export GITHUB_TOKEN="ghp_xxxxxxxxxxxxxxxxxxxx"

# Login to GitHub Container Registry
echo $GITHUB_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin
```

You should see: **Login Succeeded**

## Step 3: Build and Push

### Option A: Interactive Script (Easiest)

```bash
cd go_sip
./quick-push.sh
```

This will:
- ✅ Ask for your GitHub username
- ✅ Ask for your token
- ✅ Build for AMD64, ARM64, ARMv7
- ✅ Push to ghcr.io/YOUR_USERNAME/go-sip

**Time:** ~3-5 minutes

### Option B: Manual Script

```bash
cd go_sip

# Build and push with version tag
./build-and-push.sh v1.0.0

# Or just use latest
./build-and-push.sh latest
```

### Option C: Manual Commands

```bash
cd go_sip

# Create manifest
podman manifest create ghcr.io/YOUR_USERNAME/go-sip:latest

# Build for each platform
podman build --platform linux/amd64 --tag ghcr.io/YOUR_USERNAME/go-sip:latest-amd64 .
podman manifest add ghcr.io/YOUR_USERNAME/go-sip:latest ghcr.io/YOUR_USERNAME/go-sip:latest-amd64

podman build --platform linux/arm64 --tag ghcr.io/YOUR_USERNAME/go-sip:latest-arm64 .
podman manifest add ghcr.io/YOUR_USERNAME/go-sip:latest ghcr.io/YOUR_USERNAME/go-sip:latest-arm64

podman build --platform linux/arm/v7 --tag ghcr.io/YOUR_USERNAME/go-sip:latest-armv7 .
podman manifest add ghcr.io/YOUR_USERNAME/go-sip:latest ghcr.io/YOUR_USERNAME/go-sip:latest-armv7

# Push manifest
podman manifest push ghcr.io/YOUR_USERNAME/go-sip:latest
```

## Step 4: Make Package Public

1. Go to: `https://github.com/YOUR_USERNAME/go-sip/pkgs/container/go-sip`
2. Click "Package settings"
3. Scroll to "Danger Zone"
4. Click "Change visibility" → "Public"
5. Confirm

Now anyone can pull without authentication!

## Step 5: Test Your Image

```bash
# Pull the image
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest

# Run it
podman run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/YOUR_USERNAME/go-sip:latest

# Check logs
podman logs -f sip-server

# You should see:
# Starting go_sip v0.1.0
# SIP:  0.0.0.0:5060
# MGCP: 0.0.0.0:2427
# SIP server listening on 0.0.0.0:5060
# MGCP server listening on 0.0.0.0:2427
```

## Troubleshooting

### Issue: "permission denied"

**Solution:** Run Podman in rootless mode or use sudo
```bash
# If needed, start rootless Podman
podman machine init
podman machine start
```

### Issue: "manifest: unknown flag"

**Solution:** Update Podman to 3.0+
```bash
brew upgrade podman  # macOS
sudo dnf upgrade podman  # Fedora/RHEL
```

### Issue: Build is slow

**Solution:** This is normal for cross-platform builds
- AMD64: ~30 seconds
- ARM64: ~2-3 minutes (QEMU emulation)
- ARMv7: ~2-3 minutes (QEMU emulation)
- **Total: 3-5 minutes**

### Issue: "unauthorized: authentication required"

**Solution:** Login again with correct token
```bash
podman logout ghcr.io
echo $GITHUB_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin
```

## What You Built

After completing these steps, you have:

✅ Multi-architecture container images:
  - `linux/amd64` (x86_64)
  - `linux/arm64` (ARM 64-bit)
  - `linux/arm/v7` (ARM 32-bit)

✅ Published to GHCR:
  - `ghcr.io/YOUR_USERNAME/go-sip:latest`

✅ Image size: ~900 KB compressed

✅ Compatible with:
  - Podman
  - Docker
  - MikroTik RouterOS
  - Raspberry Pi
  - Any Linux system

## Deploy on MikroTik

```routeros
# Enable containers
/system/device-mode/update container=yes

# Configure registry
/container/config set registry-url=https://ghcr.io

# Pull and run
/container add remote-image=ghcr.io/YOUR_USERNAME/go-sip:latest
/container/start 0
```

## Deploy on Raspberry Pi

```bash
# Pull image
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest

# Run with systemd
sudo podman run -d \
  --name sip-server \
  --network host \
  --restart always \
  ghcr.io/YOUR_USERNAME/go-sip:latest

# Generate systemd unit
podman generate systemd --name sip-server --files
sudo mv container-sip-server.service /etc/systemd/system/
sudo systemctl enable container-sip-server
sudo systemctl start container-sip-server
```

## Update to New Version

```bash
# Pull latest
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest

# Stop and remove old container
podman stop sip-server
podman rm sip-server

# Run new container
podman run -d --name sip-server --network host ghcr.io/YOUR_USERNAME/go-sip:latest

# Clean up old images
podman image prune -f
```

## Quick Reference Card

```bash
# LOGIN
echo $GITHUB_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin

# BUILD & PUSH (easiest)
./quick-push.sh

# BUILD & PUSH (manual)
./build-and-push.sh v1.0.0

# PULL & RUN
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
podman run -d --name sip-server --network host ghcr.io/YOUR_USERNAME/go-sip:latest

# VIEW LOGS
podman logs -f sip-server

# STOP/START
podman stop sip-server
podman start sip-server

# UPDATE
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest && \
podman stop sip-server && \
podman rm sip-server && \
podman run -d --name sip-server --network host ghcr.io/YOUR_USERNAME/go-sip:latest
```

## Need Help?

- **Build issues:** Check `podman --version` (need 3.0+)
- **Login issues:** Verify token has `write:packages` scope
- **Runtime issues:** Check `podman logs sip-server`
- **More docs:** See `BUILD_AND_PUSH_GUIDE.md` and `DOCKER.md`

---

**Ready to go?** Just run `./quick-push.sh` and follow the prompts! 🚀