# Quick Guide: Build and Push to GitHub Container Registry

This guide will walk you through building and pushing your go_sip container images to ghcr.io using Podman.

## Prerequisites

1. **Podman 3.0+** (check your version)
   ```bash
   podman --version
   ```

2. **GitHub Personal Access Token**
   - Go to: https://github.com/settings/tokens
   - Click "Generate new token (classic)"
   - Give it a name: `GHCR Push Token`
   - Select scopes:
     - ✅ `write:packages` (to push images)
     - ✅ `read:packages` (to pull images)
     - ✅ `delete:packages` (optional, to delete old images)
   - Click "Generate token"
   - **Copy the token immediately** (you won't see it again!)

3. **Git repository on GitHub**
   - Your repository should be at: `https://github.com/YOUR_USERNAME/go-sip`

## Step-by-Step Instructions

### Step 1: Login to GitHub Container Registry

```bash
# Set your GitHub username
export GITHUB_USERNAME="your-github-username"

# Set your token (paste the token you copied earlier)
export GITHUB_TOKEN="ghp_xxxxxxxxxxxxxxxxxxxx"

# Login
echo $GITHUB_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin
```

You should see: `Login Succeeded`

### Step 2: Update the Image Name

Edit `build-and-push.sh` and change line 6:

```bash
IMAGE_NAME="${GITHUB_REPOSITORY:-YOUR_USERNAME/go-sip}"
```

Replace `YOUR_USERNAME` with your actual GitHub username.

### Step 3: Run the Build Script

```bash
cd go_sip

# Build and push with version tag
./build-and-push.sh v1.0.0

# Or just use "latest"
./build-and-push.sh latest
```

This will:
1. ✅ Create a multi-arch manifest
2. ✅ Build images for AMD64, ARM64, and ARMv7
3. ✅ Push to ghcr.io/YOUR_USERNAME/go-sip:v1.0.0
4. ✅ Also tag as "latest"

**Build time:** 2-5 minutes depending on your internet speed.

### Step 4: Verify the Push

Go to your GitHub repository page:
```
https://github.com/YOUR_USERNAME/go-sip
```

You should see a "Packages" section on the right sidebar with your `go-sip` package.

Or visit directly:
```
https://github.com/YOUR_USERNAME/go-sip/pkgs/container/go-sip
```

### Step 5: Make the Package Public (Optional but Recommended)

By default, packages are private. To make it public:

1. Go to your package page: `https://github.com/YOUR_USERNAME/go-sip/pkgs/container/go-sip`
2. Click "Package settings" (on the right)
3. Scroll down to "Danger Zone"
4. Click "Change visibility"
5. Select "Public"
6. Confirm

Now anyone can pull your image without authentication!

## Testing Your Published Image

### Pull and Run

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
```

### Test on Different Architectures

Podman automatically pulls the correct architecture:

```bash
# On x86_64 machine (Intel/AMD)
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
# → Pulls linux/amd64 image

# On ARM64 machine (Raspberry Pi 4, MikroTik RB5009)
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
# → Pulls linux/arm64 image

# On ARMv7 machine (older Raspberry Pi, MikroTik hEX S)
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
# → Pulls linux/arm/v7 image
```

## Automating with GitHub Actions (Optional)

The repository includes a GitHub Actions workflow that automatically builds and pushes on every commit.

### Enable GitHub Actions

1. Push the workflow file to your repo:
   ```bash
   git add .github/workflows/docker-publish.yml
   git commit -m "Add Docker build workflow"
   git push
   ```

2. Check the "Actions" tab on GitHub to see builds

### Trigger Automatic Build

The workflow automatically runs when you:

**Push to main branch:**
```bash
git push origin main
# → Builds and tags as "latest"
```

**Push a version tag:**
```bash
git tag v1.0.1
git push origin v1.0.1
# → Builds and tags as "v1.0.1", "v1.0", "v1", and "latest"
```

**Manual trigger:**
- Go to Actions tab → "Build and Push Docker Images" → "Run workflow"

## Troubleshooting

### Issue: "Login Succeeded" but push fails with "unauthorized"

**Solution:** Your token might not have the right permissions.
```bash
# Generate a new token with write:packages permission
# Then login again
echo $NEW_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin
```

### Issue: "manifest: command not found"

**Solution:** Update Podman to 3.0+
```bash
# On macOS with Homebrew
brew upgrade podman

# On Ubuntu/Debian
sudo apt-get update && sudo apt-get install podman
```

### Issue: Build fails with "no space left on device"

**Solution:** Clean up Podman
```bash
# Remove unused images
podman image prune -a -f

# Remove build cache
podman system prune -a -f

# Check disk space
df -h
```

### Issue: "denied: permission_denied: write_package"

**Solution:** 
1. Token needs `write:packages` permission
2. Repository name must match: `ghcr.io/YOUR_USERNAME/REPO_NAME`
3. Make sure USERNAME is correct (case-sensitive!)

### Issue: Slow build on ARM architectures

**Solution:** This is normal. Cross-platform builds use QEMU emulation which is slower.
- AMD64 build: ~30 seconds
- ARM64 build: ~2-3 minutes
- ARMv7 build: ~2-3 minutes

Podman handles this automatically. Total build time: 3-5 minutes for all platforms.

## Quick Reference

```bash
# Login
echo $GITHUB_TOKEN | podman login ghcr.io -u $GITHUB_USERNAME --password-stdin

# Build and push
./build-and-push.sh v1.0.0

# Pull and run
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
podman run -d --name sip-server --network host ghcr.io/YOUR_USERNAME/go-sip:latest

# View logs
podman logs -f sip-server

# Update to new version
podman pull ghcr.io/YOUR_USERNAME/go-sip:latest
podman stop sip-server && podman rm sip-server
podman run -d --name sip-server --network host ghcr.io/YOUR_USERNAME/go-sip:latest
```

## Next Steps

1. ✅ Built and pushed your first image
2. ✅ Made it public (optional)
3. ✅ Tested pulling and running
4. → Update DEPLOY.md with your actual GHCR URL
5. → Push to GitHub to trigger automatic builds
6. → Deploy to your MikroTik or other devices!

## Summary

You now have:
- Multi-architecture container images (AMD64, ARM64, ARMv7) built with Podman
- Published to GitHub Container Registry
- Can be pulled by anyone (if public)
- Works with both Podman and Docker
- Automatic builds on every commit (if using GitHub Actions)

**Your image URL:**
```
ghcr.io/YOUR_USERNAME/go-sip:latest
```

Share this URL with others who want to use your SIP/MGCP server!