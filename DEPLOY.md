# Deployment Guide for go_sip

## Determine Your Router Architecture

### For MikroTik Routers

Check your router model to determine which binary to use:

| Model | Architecture | Binary | Container |
|-------|--------------|--------|-----------|
| RB5009 | ARM64 (aarch64) | go_sip-linux-arm64 | linux/arm64 |
| hEX S, hAP ac² | ARM (32-bit) | go_sip-linux-armv7 | linux/arm/v7 |
| CCR series | x86_64 | go_sip-linux-amd64 | linux/amd64 |
| RB750, RB450G (old) | MIPS | go_sip-linux-mipsle | linux/mipsle |

### Check Architecture via SSH

```bash
ssh admin@<router-ip>
uname -m
```

Output meanings:
- `aarch64` → Use ARM64 binary
- `armv7l` or `armv6l` → Use ARMv7 binary
- `x86_64` → Use AMD64 binary
- `mips` or `mipsel` → Use MIPS binary

Or check RouterOS architecture:
```
/system resource print
```
Look for "architecture-name"

## Binary Sizes

| Architecture | Uncompressed | Compressed (gzip) |
|--------------|--------------|-------------------|
| ARM64 | 2.3 MB | ~900 KB |
| ARMv7 | 2.3 MB | ~900 KB |
| AMD64 | 2.3 MB | ~900 KB |
| MIPS | 2.6 MB | ~1.0 MB |

## Deployment Options

### Option 1: Native Binary (Recommended for Small Flash)

#### 1. Download or Build Binary

```bash
# On your development machine
cd go_sip
./build-multi-arch.sh

# Compress for smaller transfer
cd dist
gzip go_sip-linux-arm64  # Choose your architecture
```

#### 2. Copy to Router

```bash
# Copy compressed binary
scp go_sip-linux-arm64.gz admin@192.168.88.1:/flash/

# SSH to router
ssh admin@192.168.88.1

# Decompress
cd /flash
gunzip go_sip-linux-arm64.gz
chmod +x go_sip-linux-arm64
```

#### 3. Run on Router

```bash
# Test run (foreground)
./go_sip-linux-arm64 -verbose

# Run in background
nohup ./go_sip-linux-arm64 > /var/log/sip.log 2>&1 &

# Or create a script
cat > start_sip.sh << 'EOF'
#!/bin/sh
/flash/go_sip-linux-arm64 -sip-port 5060 -mgcp-port 2427 > /var/log/sip.log 2>&1 &
echo "SIP server started (PID: $!)"
EOF
chmod +x start_sip.sh
```

#### 4. Auto-Start on Boot (RouterOS Script)

```
/system scheduler add \
  name=start-sip \
  on-event="/execute /flash/start_sip.sh" \
  start-time=startup
```

### Option 2: Container (If Podman/Docker Available)

#### Build for Target Architecture

```bash
# On development machine
cd go_sip

# For ARM64 routers
podman build --platform linux/arm64 -t go-sip:arm64 .

# For ARMv7 routers
podman build --platform linux/arm/v7 -t go-sip:armv7 .

# For x86_64
podman build --platform linux/amd64 -t go-sip:amd64 .
```

#### Export and Deploy

```bash
# Export container image
podman save go-sip:arm64 -o go-sip-arm64.tar
gzip go-sip-arm64.tar  # Results in ~400 KB file!

# Copy to router
scp go-sip-arm64.tar.gz admin@192.168.88.1:/tmp/

# On router
ssh admin@192.168.88.1
gunzip /tmp/go-sip-arm64.tar.gz
podman load -i /tmp/go-sip-arm64.tar

# Run container
podman run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  go-sip:arm64
```

#### Container Management

```bash
# Check status
podman ps

# View logs
podman logs sip-server
podman logs -f sip-server  # Follow logs

# Stop/start
podman stop sip-server
podman start sip-server

# Remove
podman rm -f sip-server
```

### Option 3: systemd Service (Linux Routers)

If your router supports systemd:

```bash
# Copy binary to system location
sudo cp go_sip-linux-arm64 /usr/local/bin/go_sip
sudo chmod +x /usr/local/bin/go_sip

# Create systemd service
sudo tee /etc/systemd/system/go-sip.service << 'EOF'
[Unit]
Description=Go SIP/MGCP Server
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/go_sip -sip-port 5060 -mgcp-port 2427
Restart=always
RestartSec=5
User=nobody
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl enable go-sip
sudo systemctl start go-sip

# Check status
sudo systemctl status go-sip
sudo journalctl -u go-sip -f
```

## Network Configuration

### Port Forwarding (if NAT is involved)

Ensure these ports are accessible:
- UDP 5060 (SIP)
- UDP 2427 (MGCP)
- UDP 20000-20019 (RTP)

### Firewall Rules (iptables example)

```bash
# Allow SIP
iptables -A INPUT -p udp --dport 5060 -j ACCEPT

# Allow MGCP
iptables -A INPUT -p udp --dport 2427 -j ACCEPT

# Allow RTP ports
iptables -A INPUT -p udp --dport 20000:20019 -j ACCEPT
```

### RouterOS Firewall

```
/ip firewall filter add \
  chain=input \
  protocol=udp \
  dst-port=5060,2427,20000-20019 \
  action=accept \
  comment="SIP/MGCP/RTP"
```

## Testing Deployment

### 1. Check if Server is Running

```bash
# Check process
ps | grep go_sip

# Check listening ports
netstat -uln | grep -E "5060|2427|20000"

# Or with ss
ss -uln | grep -E "5060|2427|20000"
```

### 2. Test SIP Registration

From a SIP client (softphone):
- Username: `testuser`
- Password: `anything` (any password works)
- Domain: `<router-ip>:5060`
- Transport: UDP

### 3. Test Call (Dial Tone)

1. Make a call to any number (e.g., `1000`)
2. You should hear dial tone immediately
3. Hang up to end the call

### 4. Monitor Logs

```bash
# If running native binary with nohup
tail -f /var/log/sip.log

# If running via container
podman logs -f sip-server

# If running via systemd
journalctl -u go-sip -f
```

Expected log output:
```
Starting go_sip v0.1.0
SIP:  0.0.0.0:5060
MGCP: 0.0.0.0:2427
RTP:  ports 20000-20019
SIP server listening on 0.0.0.0:5060
MGCP server listening on 0.0.0.0:2427
New SIP client 192.168.1.100:54321 user=testuser
SIP registered user=testuser contact=<sip:testuser@192.168.1.100:5060>
SIP session started user=testuser call-id=abc123 peer=192.168.1.100:54321
SIP session ended user=testuser call-id=abc123
```

## Troubleshooting

### Binary won't execute

**Error**: `cannot execute binary file: Exec format error`

**Solution**: Wrong architecture. Re-check with `uname -m` and use correct binary.

### Port already in use

**Error**: `bind: address already in use`

**Solution**: Another service is using port 5060
```bash
# Find what's using the port
netstat -uln | grep 5060
# or
ss -uln | grep 5060

# Kill the process or change go_sip port
./go_sip -sip-port 5061
```

### Permission denied

**Error**: `permission denied` when trying to run binary

**Solution**: Make binary executable
```bash
chmod +x go_sip-linux-arm64
```

### Out of memory

**Error**: Router runs out of memory

**Solution**: go_sip uses ~3-5 MB RAM. If router still runs out:
- Close other applications
- Reduce max RTP ports: `-rtp-port-max 20005` (only 6 ports instead of 20)
- Use container with memory limit: `podman run --memory=10m ...`

### No audio (no dial tone)

**Check**:
1. RTP ports accessible? `netstat -uln | grep 20000`
2. Client's firewall blocking RTP?
3. Check verbose logs: `./go_sip -verbose`

### Container not starting

**Check**:
1. Correct architecture? `podman inspect go-sip:arm64 | grep Architecture`
2. Ports available? Try `--network host`
3. Check logs: `podman logs sip-server`

## Resource Usage

Typical usage on MikroTik RB5009:
- **RAM**: 3-5 MB
- **CPU**: <1% idle, ~5% during active calls
- **Flash**: 2.3 MB (binary) or 927 KB (container)

## Security Considerations

⚠️ **WARNING**: This is a LAB-ONLY server!

**DO NOT expose to the internet!**

Limitations:
- No authentication (accepts any password)
- No encryption (no TLS/SRTP)
- No rate limiting
- No access control lists

**For lab use only!**

## Uninstalling

### Native Binary

```bash
# Kill process
pkill go_sip

# Remove files
rm /flash/go_sip-linux-arm64
rm /flash/start_sip.sh
rm /var/log/sip.log

# Remove scheduler (RouterOS)
/system scheduler remove start-sip
```

### Container

```bash
podman stop sip-server
podman rm sip-server
podman rmi go-sip:arm64
```

### systemd Service

```bash
sudo systemctl stop go-sip
sudo systemctl disable go-sip
sudo rm /etc/systemd/system/go-sip.service
sudo rm /usr/local/bin/go_sip
sudo systemctl daemon-reload
```

## Support

For issues or questions:
1. Check logs first (verbose mode)
2. Verify network/firewall configuration
3. Test with different SIP client
4. Check router resources (RAM, CPU)

## Quick Reference Card

```bash
# Build all architectures
./build-multi-arch.sh

# Deploy to router
scp dist/go_sip-linux-arm64.gz admin@<router-ip>:/flash/

# Run on router
./go_sip-linux-arm64 -verbose

# Check if running
ps | grep go_sip
netstat -uln | grep 5060

# Stop
pkill go_sip
```

That's it! Your router now has a working SIP/MGCP server in less than 3 MB of space.