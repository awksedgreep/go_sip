# go_sip

A minimal lab-only SIP/MGCP server for dial-tone testing. Written in Go for maximum portability and minimal size.

## 📚 Documentation

- **[MikroTik Deployment Guide](MIKROTIK_DEPLOY.md)** - Complete guide for ARM64 MikroTik routers
- **[MikroTik Quick Reference](MIKROTIK_QUICKREF.md)** - One-page cheat sheet
- **[Troubleshooting Guide](TROUBLESHOOTING.md)** - Common issues and solutions
- **[Build & Push Guide](BUILD_AND_PUSH_GUIDE.md)** - Building multi-arch images

## Features

- **SIP Server**: UDP-based SIP server supporting REGISTER, INVITE (183 early media), BYE, OPTIONS
- **MGCP Server**: Full MGCP implementation supporting AUEP, AUCX, RQNT, NTFY, CRCX, MDCX, DLCX
- **RTP Dial Tone**: Generates dual-tone (350Hz + 440Hz) dial tone via RTP using PCMU/G.711
- **Off-Hook Detection**: Automatically starts dial tone when EMTA goes off-hook
- **Lab Use Only**: Accepts any credentials, no security, no NAT traversal
- **Tiny**: Container image is **~900 KB** (less than 1 MB!)
- **Multi-Arch**: Supports AMD64, ARM64 (MikroTik RB5009, Raspberry Pi 4+, x86 servers)
- **Pure Go**: No CGO dependencies, fully static binary

## Quick Start

### Pull from GitHub Container Registry (Recommended)

```bash
# Pull pre-built multi-arch image
podman pull ghcr.io/awksedgreep/go-sip:latest

# Run with host networking (recommended)
podman run -d \
  --name sip-server \
  --network host \
  --restart unless-stopped \
  ghcr.io/awksedgreep/go-sip:latest

# View logs
podman logs -f sip-server
```

### Run with Port Mapping

```bash
podman run -d \
  --name sip-server \
  -p 5060:5060/udp \
  -p 2427:2427/udp \
  -p 20000-20019:20000-20019/udp \
  --restart unless-stopped \
  ghcr.io/awksedgreep/go-sip:latest
```

### Deploy on MikroTik Router (ARM64)

```bash
# See MIKROTIK_DEPLOY.md for complete guide
# Quick one-liner:
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
```

### Run Native Binary

```bash
# Build
go build -o go_sip ./cmd/go_sip

# Run with defaults
./go_sip

# Run with custom ports
./go_sip -sip-port 5060 -mgcp-port 2427 -verbose
```

## Building and Publishing

See [BUILD_AND_PUSH_GUIDE.md](BUILD_AND_PUSH_GUIDE.md) for detailed instructions on building and pushing to GitHub Container Registry.

### Quick Build and Push

```bash
# Interactive script
./quick-push.sh

# Or manually
./build-and-push.sh v1.0.0
```

### Multi-Architecture Builds

The container image supports multiple architectures automatically:
- `linux/amd64` - x86_64 servers (Intel/AMD) - 969 KB
- `linux/arm64` - ARM 64-bit (MikroTik RB5009, Raspberry Pi 4+) - 948 KB

**Note**: ARMv7 builds are not included in the current release due to QEMU emulation issues.

Built with Podman, compatible with both Podman and Docker.

## Configuration

Command-line flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-sip-port` | 5060 | SIP UDP port |
| `-mgcp-port` | 2427 | MGCP UDP port |
| `-rtp-port-min` | 20000 | Minimum RTP port |
| `-rtp-port-max` | 20019 | Maximum RTP port (20 ports total) |
| `-sip-ip` | 0.0.0.0 | SIP bind IP address |
| `-mgcp-ip` | 0.0.0.0 | MGCP bind IP address |
| `-verbose` | false | Enable verbose logging |
| `-version` | - | Show version and exit |

## How It Works

### EMTA/MGCP Call Flow (Cable Modems with Voice)

1. **AUEP/AUCX**: EMTA registers endpoint
   - Server accepts and tracks device

2. **RQNT**: EMTA requests notification for off-hook event (hd)
   - Server acknowledges

3. **NTFY**: EMTA notifies off-hook detected
   - Server allocates RTP port
   - Server starts dial tone generator
   - Extracts RTP destination from EMTA's SDP
   - Responds with 200 OK

4. **CRCX**: EMTA creates connection (alternative flow)
   - Server allocates RTP port
   - Server responds with Connection ID and SDP
   - Server starts RTP dial tone to EMTA's IP:port

5. **DLCX**: EMTA deletes connection (on-hook)
   - Server stops RTP tone generator
   - Releases RTP port
   - Responds with 200 OK

### SIP/ATA Call Flow (Standard ATAs)

1. **REGISTER**: Client registers with any username
   - Server sends 401 challenge
   - Client resends with Authorization header
   - Server accepts any credentials (lab only!)

2. **INVITE**: Client initiates call
   - Server extracts RTP destination from SDP
   - Allocates RTP port from pool (20000-20019)
   - Responds with 183 Session Progress + SDP
   - Starts RTP dial tone generator to client's IP:port

3. **BYE**: Client ends call
   - Server stops RTP tone generator
   - Releases RTP port back to pool
   - Responds with 200 OK

### RTP Dial Tone

- **Format**: PCMU/G.711 μ-law
- **Sample Rate**: 8 kHz
- **Packet Size**: 160 samples (20ms)
- **Tones**: 350Hz + 440Hz (North American dial tone)
- **Codec**: μ-law (G.711) encoding

## Testing with EMTA (MGCP)

### Cable Modems with Voice (Arris TM series, etc.)

1. Configure EMTA to point to your server:
   - Call Agent: `<server-ip>:2427`
   - Protocol: MGCP

2. Boot EMTA - it will register automatically

3. Plug in phone and go off-hook

4. You should hear dial tone immediately

5. Hang up (on-hook) to end session

### Expected MGCP Log Output

```
MGCP server listening on 0.0.0.0:2427
New MGCP client 192.168.1.50:49152
MGCP device registered: aaln/1@192.168.1.50
MGCP session started conn-id=a1b2c3d4 peer=192.168.1.50:49152
MGCP session ended conn-id=a1b2c3d4
```

## Testing with ATA (SIP)

### Using SIPp

```bash
# Basic registration test
sipp -sn uac -s lab 127.0.0.1:5060

# INVITE with media
sipp -sn uac -m 1 -d 10000 127.0.0.1:5060
```

### Using softphone (e.g., Linphone, Zoiper)

1. Configure account:
   - Username: anything (e.g., `lab`)
   - Password: anything
   - Domain: `<server-ip>:5060`
   - Transport: UDP

2. Make a call to any number
3. You should hear dial tone immediately (183 early media)
4. Hang up to end the call

## Container Size Comparison

| Project | Size | Description |
|---------|------|-------------|
| **go_sip** | **969 KB** | This project - pure Go, full MGCP |
| firmware-upgrader (Go) | 3.29 MB | With SQLite, web UI, etc. |
| simple_sip (Elixir) | 50 MB | Original Elixir version |

## Architecture

```
go_sip
├── cmd/go_sip/
│   └── main.go          # Entry point
├── internal/
│   ├── sip/
│   │   ├── parser.go    # SIP message parser
│   │   └── server.go    # SIP server & session manager
│   ├── mgcp/
│   │   └── server.go    # Full MGCP implementation
│   └── rtp/
│       ├── allocator.go # RTP port allocation
│       └── tone.go      # Dial tone generator
└── Dockerfile           # Tiny container build
```

## Build Container

```bash
# Build tiny image (927 KB)
podman build -t go-sip:tiny .

# Export for deployment
podman save go-sip:tiny -o go-sip.tar
gzip go-sip.tar  # ~400 KB compressed!
```

## Deployment to MikroTik Router

See **[MIKROTIK_DEPLOY.md](MIKROTIK_DEPLOY.md)** for complete deployment guide including:
- Environment variables
- Network configuration
- Firewall rules
- EMTA/Cable modem setup
- Troubleshooting

**Quick Deploy**:
```bash
# SSH to MikroTik (RouterOS 7.6+ with container support)
ssh admin@192.168.88.1

# Pull and run
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
```

**Troubleshooting?** See **[TROUBLESHOOTING.md](TROUBLESHOOTING.md)**

## Logging

Server logs:
- New SIP clients (IP:port, username)
- Registrations
- Session start/end (INVITE/BYE)
- Verbose mode shows all SIP messages

Example output:
```
Starting go_sip v0.1.0
SIP:  0.0.0.0:5060
MGCP: 0.0.0.0:2427
RTP:  ports 20000-20019
SIP server listening on 0.0.0.0:5060
MGCP server listening on 0.0.0.0:2427
New SIP client 192.168.1.100:54321 user=alice
SIP registered user=alice contact=<sip:alice@192.168.1.100:5060>
SIP session started user=alice call-id=abc123 peer=192.168.1.100:54321
SIP session ended user=alice call-id=abc123
```

## Limitations

⚠️ **Lab Use Only** - Not for production!

- No authentication (accepts any credentials)
- No TLS/SRTP encryption
- No NAT traversal
- No call routing between users
- No voicemail, conferencing, etc.
- IPv4 only
- UDP only (no TCP/TLS for SIP)

## Use Cases

✅ **Perfect for:**
- **EMTA testing in cable labs** (primary use case)
- VoIP lab testing
- Dial tone generation for testing
- SIP/MGCP client development
- Network troubleshooting
- Embedded systems (routers, IoT devices)

## Future Enhancements

- [x] Complete MGCP implementation ✅
- [ ] SIP client mode (originate calls)
- [ ] Multiple tone types (busy, ring, etc.)
- [ ] TCP transport support
- [ ] Basic call routing between registered users
- [ ] Prometheus metrics endpoint

## Performance

Tested on:
- **RAM Usage**: ~3-5 MB
- **CPU**: Negligible (<1%)
- **Max Concurrent Sessions**: 20 (limited by RTP port pool)

Perfect for resource-constrained environments!

## License

MIT License

## Credits

Ported from [simple_sip](https://github.com/yourusername/simple_sip) (Elixir) to Go for better portability and smaller footprint.