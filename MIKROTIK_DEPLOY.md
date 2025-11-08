# MikroTik Deployment Guide for go_sip

Complete guide for deploying the go_sip SIP/MGCP server on MikroTik routers with ARM64 architecture.

## Prerequisites

- **MikroTik Router** with ARM64 architecture (e.g., RB5009, CCR2004, etc.)
- **RouterOS v7.6+** with Container support enabled
- **Internet access** for pulling the container image
- **SSH access** to the router

## Supported MikroTik Devices

| Device | Architecture | Status |
|--------|-------------|---------|
| RB5009 | ARM64 | ✅ Supported |
| CCR2004 | ARM64 | ✅ Supported |
| CCR2116 | ARM64 | ✅ Supported |
| hEX S | ARMv7 | ⚠️ Not in current build |
| RB4011 | ARMv7 | ⚠️ Not in current build |

## Quick Start

### 1. Enable Container Support on MikroTik

```bash
# SSH into your MikroTik
ssh admin@192.168.88.1

# Enable container mode
/system/device-mode/update container=yes

# Router will reboot - wait for it to come back online
```

### 2. Configure Bridge and VETH

```bash
# Create a bridge for containers
/interface/bridge/add name=dockers

# Add your LAN interface to the bridge (adjust 'ether2' to your interface)
/interface/bridge/port add bridge=dockers interface=ether2

# Assign IP to bridge
/ip/address/add address=192.168.88.1/24 interface=dockers

# Create VETH pair for container networking
/interface/veth/add name=veth1 address=192.168.88.2/24 gateway=192.168.88.1

# Add VETH to bridge
/interface/bridge/port add bridge=dockers interface=veth1
```

### 3. Pull the Container Image

```bash
# Pull from GitHub Container Registry
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes

# Check download status
/container/print

# Wait for status to show "running"
```

### 4. Start the Container

```bash
# If not auto-started, start manually
/container/start 0

# View container status
/container/print detail

# Check logs
/container/logs 0
```

## Configuration Options

### Environment Variables

The go_sip container can be configured using environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `SIP_PORT` | 5060 | SIP UDP listening port |
| `MGCP_PORT` | 2427 | MGCP UDP listening port |
| `RTP_PORT_MIN` | 20000 | Minimum RTP port for media |
| `RTP_PORT_MAX` | 20019 | Maximum RTP port (20 ports total) |
| `SIP_IP` | 0.0.0.0 | SIP bind IP address |
| `MGCP_IP` | 0.0.0.0 | MGCP bind IP address |
| `VERBOSE` | false | Enable verbose logging |

### Setting Environment Variables on MikroTik

```bash
# Create container with custom environment variables
/container/envs/add name=sip_envs key="SIP_PORT" value="5060"
/container/envs/add name=sip_envs key="MGCP_PORT" value="2427"
/container/envs/add name=sip_envs key="RTP_PORT_MIN" value="20000"
/container/envs/add name=sip_envs key="RTP_PORT_MAX" value="20019"
/container/envs/add name=sip_envs key="VERBOSE" value="true"

# Apply to container
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth1 \
    envlist=sip_envs \
    start-on-boot=yes
```

### Command-Line Arguments (Alternative)

Instead of environment variables, you can pass command-line flags:

```bash
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth1 \
    cmd="-sip-port 5060 -mgcp-port 2427 -verbose" \
    start-on-boot=yes
```

## Network Configuration

### Option 1: Host Network Mode (Recommended for VoIP)

For best compatibility with VoIP/MGCP devices, use host networking:

```bash
# Note: MikroTik containers don't have native --network=host
# Instead, use macvlan or bridge mode with proper port forwarding

# Create macvlan interface
/interface/macvlan/add interface=ether1 name=macvlan1

# Assign IP to macvlan
/ip/address/add address=192.168.1.100/24 interface=macvlan1

# Create container with macvlan
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=macvlan1 \
    start-on-boot=yes
```

### Option 2: Bridge Mode with Port Forwarding

```bash
# Create VETH with specific IP
/interface/veth/add name=veth-sip address=192.168.88.10/24 gateway=192.168.88.1

# Add to bridge
/interface/bridge/port add bridge=dockers interface=veth-sip

# Create container
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth-sip \
    start-on-boot=yes

# Forward UDP ports from router to container
/ip/firewall/nat/add chain=dstnat action=dst-nat \
    protocol=udp dst-port=5060 to-addresses=192.168.88.10 to-ports=5060 \
    comment="SIP to container"

/ip/firewall/nat/add chain=dstnat action=dst-nat \
    protocol=udp dst-port=2427 to-addresses=192.168.88.10 to-ports=2427 \
    comment="MGCP to container"

/ip/firewall/nat/add chain=dstnat action=dst-nat \
    protocol=udp dst-port=20000-20019 to-addresses=192.168.88.10 to-ports=20000-20019 \
    comment="RTP to container"
```

## Firewall Rules

### Allow SIP/MGCP Traffic

```bash
# Allow SIP (5060/UDP)
/ip/firewall/filter/add chain=input action=accept \
    protocol=udp dst-port=5060 \
    comment="Allow SIP"

# Allow MGCP (2427/UDP)
/ip/firewall/filter/add chain=input action=accept \
    protocol=udp dst-port=2427 \
    comment="Allow MGCP"

# Allow RTP (20000-20019/UDP)
/ip/firewall/filter/add chain=input action=accept \
    protocol=udp dst-port=20000-20019 \
    comment="Allow RTP media"

# Allow traffic to container network
/ip/firewall/filter/add chain=forward action=accept \
    dst-address=192.168.88.0/24 \
    comment="Allow to containers"
```

## EMTA/Cable Modem Configuration

If you're using this with cable modems (EMTAs) for testing:

### Configure EMTA to Point to MikroTik

1. **DHCP Option 122** (for EMTA provisioning):

```bash
# Add DHCP option for Call Agent
/ip/dhcp-server/option/add name=mgcp-ca code=122 \
    value="s'192.168.88.10:2427'"

# Add option to DHCP server
/ip/dhcp-server/network/set 0 dhcp-option=mgcp-ca
```

2. **Manual EMTA Configuration**:
   - Call Agent: `192.168.88.10:2427` (or your MikroTik IP)
   - Protocol: MGCP/NCS

## Monitoring and Troubleshooting

### View Container Logs

```bash
# Show all logs
/container/logs 0

# Follow logs in real-time (RouterOS 7.11+)
/container/shell 0
# Then use standard tools if available
```

### Check Container Status

```bash
# View container details
/container/print detail

# Check if container is running
/container/print where status=running
```

### Monitor Network Traffic

```bash
# Monitor SIP traffic
/tool/sniffer/quick interface=veth-sip port=5060

# Monitor MGCP traffic
/tool/sniffer/quick interface=veth-sip port=2427

# Monitor RTP traffic
/tool/sniffer/quick interface=veth-sip port=20000-20019
```

### Common Issues

#### Container Won't Start

```bash
# Check container mode is enabled
/system/device-mode/print

# Verify interface exists
/interface/veth/print

# Check for error messages
/log/print where topics~"container"
```

#### No Audio / RTP Issues

- Verify RTP ports (20000-20019/UDP) are forwarded
- Check firewall rules allow UDP traffic
- Ensure EMTA/ATA can reach the container IP
- Enable verbose logging: `cmd="-verbose"`

#### SIP Registration Fails

- Verify SIP port (5060/UDP) is accessible
- Check firewall rules
- Ensure container has network connectivity
- Review container logs for errors

## Performance Considerations

### Resource Usage

- **RAM**: ~3-5 MB per container
- **CPU**: <1% under normal load
- **Disk**: ~1 MB for container image
- **Network**: Minimal (RTP is main bandwidth user)

### Recommended Settings

```bash
# Set CPU limit (optional, in millicores)
/container/set 0 cpu=500 memory=32M

# Enable automatic restart on failure
/container/set 0 start-on-boot=yes
```

## Production Deployment Checklist

- [ ] Container mode enabled and router rebooted
- [ ] VETH/bridge network configured
- [ ] Container image pulled and running
- [ ] Firewall rules configured for SIP/MGCP/RTP
- [ ] Port forwarding configured (if using bridge mode)
- [ ] EMTA/ATA devices configured to point to server
- [ ] Test call placed and dial tone confirmed
- [ ] Container set to start-on-boot
- [ ] Logs reviewed for errors
- [ ] Performance monitoring enabled

## Example: Complete Setup Script

```bash
# Run this on your MikroTik router via SSH

# 1. Create network infrastructure
/interface/veth/add name=veth-sip address=192.168.88.10/24 gateway=192.168.88.1
/interface/bridge/add name=dockers
/interface/bridge/port add bridge=dockers interface=veth-sip
/ip/address/add address=192.168.88.1/24 interface=dockers

# 2. Configure firewall
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=5060 comment="SIP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427 comment="MGCP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019 comment="RTP"

# 3. Pull and start container
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth-sip \
    cmd="-verbose" \
    start-on-boot=yes

# 4. Wait for download
:delay 30s

# 5. Check status
/container/print detail
/container/logs 0
```

## Advanced Configuration

### Using Custom DNS

```bash
# Set DNS for container
/container/set 0 dns=8.8.8.8,8.8.4.4
```

### Mounting Volumes (for future config file support)

```bash
# Create mount point
/container/mounts/add name=sip-config src=/disk1/sip-config dst=/app/config

# Apply to container
/container/set 0 mounts=sip-config
```

### Running Multiple Instances

```bash
# Create second VETH
/interface/veth/add name=veth-sip2 address=192.168.88.11/24 gateway=192.168.88.1
/interface/bridge/port add bridge=dockers interface=veth-sip2

# Run second instance with different ports
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth-sip2 \
    cmd="-sip-port 5061 -mgcp-port 2428 -rtp-port-min 20020 -rtp-port-max 20039" \
    start-on-boot=yes
```

## Testing Your Deployment

### Test with SIP Phone

1. Configure SIP phone/softphone:
   - Server: `192.168.88.10` (container IP)
   - Port: `5060`
   - Username: `test` (any username works)
   - Password: `test` (any password works)

2. Register the phone
3. Make a call to any number
4. You should hear dial tone immediately

### Test with EMTA

1. Configure EMTA:
   - Call Agent: `192.168.88.10:2427`
   - Protocol: MGCP

2. Plug in analog phone
3. Go off-hook
4. Dial tone should start immediately

### Test with SIPp (from another device)

```bash
# Test REGISTER
sipp -sn uac -s test 192.168.88.10:5060

# Test INVITE with media
sipp -sn uac -m 1 -d 10000 192.168.88.10:5060
```

## Updating the Container

```bash
# Stop container
/container/stop 0

# Remove old container
/container/remove 0

# Pull latest image
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth-sip \
    start-on-boot=yes

# Verify new version
/container/logs 0
```

## Backup and Restore

### Export Configuration

```bash
# Export entire container config
/container/export file=sip-container-backup

# Export to terminal (copy/paste)
/container/print detail
```

### Restore Configuration

```bash
# Import configuration
/import file-name=sip-container-backup.rsc
```

## Support and Resources

- **Project Repository**: https://github.com/awksedgreep/go-sip
- **Container Registry**: https://github.com/awksedgreep/go-sip/pkgs/container/go-sip
- **Image Size**: ~948 KB (ARM64)
- **MikroTik Container Docs**: https://help.mikrotik.com/docs/display/ROS/Container

## Security Notes

⚠️ **This is a LAB-ONLY server!**

- No authentication (accepts any credentials)
- No encryption (no TLS/SRTP)
- No security hardening
- **DO NOT use in production environments**
- **DO NOT expose to the internet**

Perfect for:
- Lab testing of EMTAs
- SIP/MGCP development
- Network troubleshooting
- Dial tone generation for testing

## License

MIT License - See project repository for details.

---

**Questions?** Open an issue on GitHub or check the main README for more details.