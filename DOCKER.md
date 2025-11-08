# Docker Deployment Guide

This guide covers building and deploying the go_sip server using Docker containers with support for multiple architectures.

## Quick Start

### Pull and Run Pre-built Image

```bash
# Pull from GitHub Container Registry
docker pull ghcr.io/yourusername/go-sip:latest

# Run with host networking (recommended)
docker run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest
```

### Check Status

```bash
# View logs
docker logs sip-server
docker logs -f sip-server  # Follow logs

# Check if running
docker ps | grep sip-server
```

## Supported Architectures

The Docker images support multiple architectures automatically:

| Architecture | Use Case | Example Devices |
|--------------|----------|-----------------|
| `linux/amd64` | x86_64 servers | Intel/AMD servers, VMs |
| `linux/arm64` | ARM 64-bit | MikroTik RB5009, Raspberry Pi 4+ |
| `linux/arm/v7` | ARM 32-bit | MikroTik hEX S, older RPi |

Docker automatically pulls the correct image for your platform.

## Building Images

### Prerequisites

- Docker 20.10+ with buildx support
- GitHub account (for pushing to GHCR)
- GitHub Personal Access Token with `write:packages` permission

### Local Build

```bash
# Build for your current platform only
docker build -t go-sip:local .

# Run locally built image
docker run -d --network host go-sip:local
```

### Multi-Architecture Build

```bash
# Using the provided script
./build-and-push.sh v1.0.0

# Or manually with buildx
docker buildx build \
  --platform linux/amd64,linux/arm64,linux/arm/v7 \
  --tag ghcr.io/yourusername/go-sip:latest \
  --push \
  .
```

### Login to GitHub Container Registry

```bash
# Create a Personal Access Token at:
# https://github.com/settings/tokens
# Permissions needed: write:packages, read:packages

# Login
echo $GITHUB_TOKEN | docker login ghcr.io -u YOUR_USERNAME --password-stdin
```

## Automated Builds with GitHub Actions

The repository includes a GitHub Actions workflow that automatically builds and pushes images when:

1. **Push to main/master branch** → Builds and tags as `latest`
2. **Push a tag like `v1.0.0`** → Builds and tags as `v1.0.0`, `v1.0`, `v1`, and `latest`
3. **Manual trigger** → Build on demand from GitHub Actions UI

### Setup GitHub Actions

1. No additional setup needed! The workflow uses `GITHUB_TOKEN` automatically
2. Push code or create a tag:
   ```bash
   git tag v1.0.0
   git push origin v1.0.0
   ```
3. Check the Actions tab in GitHub to see the build progress
4. Images will be available at `ghcr.io/YOUR_USERNAME/go-sip`

## Deployment Options

### Option 1: Host Network (Recommended)

Best for routers and simple deployments where the container needs direct access to network ports.

```bash
docker run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest
```

**Advantages:**
- Simple configuration
- No port mapping needed
- Best performance
- Works with UDP/RTP

### Option 2: Port Mapping

For environments where host networking isn't available:

```bash
docker run -d \
  --name sip-server \
  -p 5060:5060/udp \
  -p 2427:2427/udp \
  -p 20000-20019:20000-20019/udp \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest
```

**Note:** This requires many UDP port mappings for RTP and may have performance overhead.

### Option 3: Custom Configuration

Override default ports:

```bash
docker run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest \
  -sip-port 5061 \
  -mgcp-port 2428 \
  -rtp-port-min 30000 \
  -rtp-port-max 30019
```

### Option 4: Docker Compose

Create `docker-compose.yml`:

```yaml
version: '3.8'

services:
  sip-server:
    image: ghcr.io/yourusername/go-sip:latest
    container_name: sip-server
    network_mode: host
    restart: unless-stopped
    environment:
      - TZ=America/New_York
    command:
      - "-verbose"
      - "-sip-port"
      - "5060"
      - "-mgcp-port"
      - "2427"
```

Run with:
```bash
docker compose up -d
docker compose logs -f
docker compose down
```

## Deployment on MikroTik RouterOS

MikroTik RouterOS 7.x includes container support:

### 1. Enable Container Support

```routeros
/system/device-mode/update container=yes
# Router will reboot
```

### 2. Create Virtual Ethernet

```routeros
/interface/veth add name=veth1 address=172.17.0.2/24 gateway=172.17.0.1
/interface/bridge add name=containers
/ip/address add address=172.17.0.1/24 interface=containers
/interface/bridge/port add bridge=containers interface=veth1
```

### 3. Setup NAT for Container Internet Access

```routeros
/ip/firewall/nat add chain=srcnat action=masquerade src-address=172.17.0.0/24
```

### 4. Pull and Run Image

```routeros
# Add container registry
/container/config set registry-url=https://ghcr.io tmpdir=/flash/tmp

# Pull image (may take a few minutes)
/container add remote-image=ghcr.io/yourusername/go-sip:latest interface=veth1 root-dir=flash/containers/go-sip logging=yes

# Start container
/container/start 0

# Check status
/container/print
/log/print where topics~"container"
```

### 5. Access from LAN

The container runs on `172.17.0.2`. Point your SIP devices to:
- SIP: `172.17.0.2:5060`
- MGCP: `172.17.0.2:2427`

Or setup port forwarding to router's main IP:
```routeros
/ip/firewall/nat add chain=dstnat action=dst-nat to-addresses=172.17.0.2 to-ports=5060 protocol=udp dst-port=5060
/ip/firewall/nat add chain=dstnat action=dst-nat to-addresses=172.17.0.2 to-ports=2427 protocol=udp dst-port=2427
```

## Container Management

### View Logs

```bash
# View all logs
docker logs sip-server

# Follow logs in real-time
docker logs -f sip-server

# Last 100 lines
docker logs --tail 100 sip-server

# Logs since timestamp
docker logs --since 2024-01-01T10:00:00 sip-server
```

### Stop/Start/Restart

```bash
# Stop container
docker stop sip-server

# Start container
docker start sip-server

# Restart container
docker restart sip-server

# Remove container
docker rm -f sip-server
```

### Update to Latest Version

```bash
# Pull latest image
docker pull ghcr.io/yourusername/go-sip:latest

# Stop and remove old container
docker stop sip-server
docker rm sip-server

# Run new container
docker run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest

# Clean up old images
docker image prune -f
```

### Inspect Container

```bash
# Show container details
docker inspect sip-server

# Show resource usage
docker stats sip-server

# Execute command in running container
docker exec sip-server ps aux

# Open shell (if available)
docker exec -it sip-server sh
```

## Troubleshooting

### Container Won't Start

```bash
# Check logs
docker logs sip-server

# Check if ports are already in use
netstat -uln | grep -E "5060|2427"
ss -uln | grep -E "5060|2427"

# Try running without restart policy
docker run --rm --network host ghcr.io/yourusername/go-sip:latest -verbose
```

### Wrong Architecture

```bash
# Check image architecture
docker image inspect ghcr.io/yourusername/go-sip:latest | grep Architecture

# Check your system architecture
uname -m

# Force specific platform (if needed)
docker pull --platform linux/arm64 ghcr.io/yourusername/go-sip:latest
```

### Network Issues

```bash
# Test if SIP port is accessible
nc -u -z -v localhost 5060

# Test from another machine
nc -u -z -v ROUTER_IP 5060

# Check container network mode
docker inspect sip-server | grep NetworkMode
```

### Container Exits Immediately

```bash
# Run in foreground to see errors
docker run --rm --network host ghcr.io/yourusername/go-sip:latest

# Check exit code
docker inspect sip-server | grep ExitCode
```

### Permission Denied on MikroTik

```routeros
# Check container storage
/system/resource/print
# Ensure enough free space on /flash

# Check logs
/log/print where topics~"container"

# Try tmpdir on USB if flash is full
/container/config set tmpdir=usb1/tmp
```

## Image Size

The container images are highly optimized:

| Layer | Size | Description |
|-------|------|-------------|
| Base | 0 bytes | `FROM scratch` (no OS) |
| Binary | ~700 KB | Compressed with UPX |
| Certificates | ~200 KB | CA certs for HTTPS |
| **Total** | **~900 KB** | Uncompressed: ~2.3 MB |

Compared to typical Go containers (~50-100 MB), these are 50-100x smaller!

## Security Considerations

⚠️ **WARNING: Lab Environment Only**

This container is designed for LAB USE ONLY and should NOT be exposed to the internet.

**Security Limitations:**
- No authentication (accepts any password)
- No encryption (no TLS/SRTP)
- No rate limiting
- No access control

**For production use, you would need:**
- Proper SIP authentication
- TLS for SIP (port 5061)
- SRTP for encrypted media
- Firewall rules
- Rate limiting
- Access control lists

## Advanced Usage

### Custom Entrypoint

```bash
# Override entrypoint entirely
docker run --rm --network host \
  --entrypoint /bin/sh \
  ghcr.io/yourusername/go-sip:latest

# Run with shell script
docker run --rm --network host \
  -v $(pwd)/custom-start.sh:/start.sh \
  --entrypoint /start.sh \
  ghcr.io/yourusername/go-sip:latest
```

### Health Checks

Add health check to docker-compose.yml:

```yaml
services:
  sip-server:
    image: ghcr.io/yourusername/go-sip:latest
    network_mode: host
    healthcheck:
      test: ["CMD-SHELL", "nc -u -z localhost 5060 || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 10s
```

### Resource Limits

```bash
# Limit memory and CPU
docker run -d \
  --name sip-server \
  --network host \
  --memory=10m \
  --cpus=0.5 \
  --restart unless-stopped \
  ghcr.io/yourusername/go-sip:latest
```

### Persistent Logs

```bash
# Mount log directory
docker run -d \
  --name sip-server \
  --network host \
  -v /var/log/sip:/logs \
  ghcr.io/yourusername/go-sip:latest
```

## CI/CD Integration

The GitHub Actions workflow can be customized for your needs:

### Trigger on Tag Only

Edit `.github/workflows/docker-publish.yml`:

```yaml
on:
  push:
    tags:
      - 'v*'
```

### Add Additional Platforms

Add more architectures (if needed):

```yaml
platforms: linux/amd64,linux/arm64,linux/arm/v7,linux/mips64le
```

### Custom Registry

Use Docker Hub instead of GHCR:

```yaml
env:
  REGISTRY: docker.io
  IMAGE_NAME: yourusername/go-sip
```

## Comparison with Native Binary

| Method | Size | Startup | Isolation | Management |
|--------|------|---------|-----------|------------|
| **Container** | ~900 KB | ~50ms | High | Docker CLI |
| **Native Binary** | ~2.3 MB | <10ms | None | Shell scripts |

**Use Container when:**
- You want easy updates (`docker pull`)
- You need process isolation
- You're already using Docker
- You want automatic restarts

**Use Native Binary when:**
- Flash space is extremely limited
- You need absolute minimum overhead
- Docker isn't available
- You want direct control

## Quick Reference

```bash
# Pull and run
docker pull ghcr.io/yourusername/go-sip:latest
docker run -d --name sip-server --network host ghcr.io/yourusername/go-sip:latest

# Logs
docker logs -f sip-server

# Update
docker pull ghcr.io/yourusername/go-sip:latest && \
docker stop sip-server && \
docker rm sip-server && \
docker run -d --name sip-server --network host ghcr.io/yourusername/go-sip:latest

# Clean up
docker stop sip-server
docker rm sip-server
docker image prune -f
```

## Support

For issues related to:
- **Docker build/push:** Check GitHub Actions logs
- **Container runtime:** Check `docker logs sip-server`
- **Network issues:** Verify firewall and port availability
- **MikroTik containers:** Check `/log print` on RouterOS

---

**Ready to deploy?** Start with the Quick Start section at the top!