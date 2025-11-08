# MikroTik Quick Reference - go_sip

## One-Line Deploy

```bash
# SSH to MikroTik and run:
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
```

## Essential Commands

### Setup Container Network
```bash
/interface/veth/add name=veth1 address=192.168.88.10/24 gateway=192.168.88.1
/interface/bridge/add name=dockers
/interface/bridge/port add bridge=dockers interface=veth1
/ip/address/add address=192.168.88.1/24 interface=dockers
```

### Pull & Start Container
```bash
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
/container/start 0
```

### View Logs
```bash
/container/logs 0
```

### Check Status
```bash
/container/print detail
```

## Firewall Rules

```bash
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=5060 comment="SIP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427 comment="MGCP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019 comment="RTP"
```

## Environment Variables

```bash
# Create env list
/container/envs/add name=sip_envs key="VERBOSE" value="true"
/container/envs/add name=sip_envs key="SIP_PORT" value="5060"
/container/envs/add name=sip_envs key="MGCP_PORT" value="2427"

# Apply to container
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 envlist=sip_envs start-on-boot=yes
```

## Command-Line Args

```bash
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest \
    interface=veth1 \
    cmd="-sip-port 5060 -mgcp-port 2427 -verbose" \
    start-on-boot=yes
```

## Port Forwarding (if using bridge mode)

```bash
# Forward to container at 192.168.88.10
/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=5060 to-addresses=192.168.88.10 to-ports=5060
/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=2427 to-addresses=192.168.88.10 to-ports=2427
/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=20000-20019 to-addresses=192.168.88.10 to-ports=20000-20019
```

## Configuration Reference

| Parameter | Default | Description |
|-----------|---------|-------------|
| SIP_PORT | 5060 | SIP listening port |
| MGCP_PORT | 2427 | MGCP listening port |
| RTP_PORT_MIN | 20000 | Min RTP port |
| RTP_PORT_MAX | 20019 | Max RTP port (20 ports) |
| VERBOSE | false | Enable verbose logging |

## EMTA Configuration

**DHCP Option 122** (Call Agent):
```bash
/ip/dhcp-server/option/add name=mgcp-ca code=122 value="s'192.168.88.10:2427'"
/ip/dhcp-server/network/set 0 dhcp-option=mgcp-ca
```

**Manual**:
- Call Agent: `192.168.88.10:2427`
- Protocol: MGCP/NCS

## Troubleshooting

### Container won't start
```bash
/system/device-mode/print
/container/print detail
/log/print where topics~"container"
```

### No audio
- Check RTP ports 20000-20019/UDP forwarded
- Verify firewall allows UDP
- Enable verbose: `cmd="-verbose"`

### Monitor traffic
```bash
/tool/sniffer/quick interface=veth1 port=5060
```

## Update Container

```bash
/container/stop 0
/container/remove 0
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
```

## Complete Setup (Copy/Paste)

```bash
# Enable container mode (requires reboot)
/system/device-mode/update container=yes

# After reboot, create network
/interface/veth/add name=veth1 address=192.168.88.10/24 gateway=192.168.88.1
/interface/bridge/add name=dockers
/interface/bridge/port add bridge=dockers interface=veth1
/ip/address/add address=192.168.88.1/24 interface=dockers

# Firewall
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=5060 comment="SIP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427 comment="MGCP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019 comment="RTP"

# Deploy
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes

# Check logs
:delay 30s
/container/logs 0
```

## Testing

**SIP Phone**:
- Server: `192.168.88.10`
- Port: `5060`
- User/Pass: anything (lab only!)

**EMTA**:
- Call Agent: `192.168.88.10:2427`
- Go off-hook → hear dial tone

## Resources

- Full Guide: `MIKROTIK_DEPLOY.md`
- Project: https://github.com/awksedgreep/go-sip
- Container: https://github.com/awksedgreep/go-sip/pkgs/container/go-sip
- Size: 948 KB (ARM64)

⚠️ **LAB USE ONLY** - No security, no authentication!