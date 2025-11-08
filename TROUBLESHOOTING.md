# Troubleshooting Guide - go_sip on MikroTik

## Container Issues

### Container Won't Start

**Symptom**: Container status shows "stopped" or "error"

**Diagnosis**:
```bash
# Check if container mode is enabled
/system/device-mode/print
# Should show: container: yes

# Check container details
/container/print detail

# Check system logs
/log/print where topics~"container"
```

**Solutions**:

1. **Container mode not enabled**:
```bash
/system/device-mode/update container=yes
# Router will reboot
```

2. **Invalid interface**:
```bash
# Verify VETH exists
/interface/veth/print
# If missing, create it
/interface/veth/add name=veth1 address=192.168.88.10/24 gateway=192.168.88.1
```

3. **Image pull failed**:
```bash
# Remove and re-pull
/container/stop 0
/container/remove 0
/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes
```

4. **Resource limits too low**:
```bash
# Increase memory limit
/container/set 0 memory=64M
```

---

### Container Keeps Restarting

**Symptom**: Container starts then immediately stops

**Diagnosis**:
```bash
# Check logs for errors
/container/logs 0

# Check if binary is crashing
/container/print detail
```

**Solutions**:

1. **Architecture mismatch**:
   - Verify your router is ARM64 (not ARMv7)
   - Check: `/system/resource/print`
   - Use `quick-push-no-armv7.sh` script which only builds ARM64

2. **Port conflict**:
```bash
# Check if ports 5060 or 2427 are in use
/ip/service/print
# Disable conflicting services
/ip/service/disable sip
```

3. **Network configuration**:
```bash
# Verify VETH has gateway
/interface/veth/print detail
# Should show gateway=192.168.88.1
```

---

### Can't Pull Image from GHCR

**Symptom**: "Failed to pull image" or timeout errors

**Diagnosis**:
```bash
# Test internet connectivity
/ping 8.8.8.8 count=5

# Test DNS
/ping ghcr.io count=3

# Check firewall
/ip/firewall/filter/print where chain=output
```

**Solutions**:

1. **No internet access**:
```bash
# Add default route if missing
/ip/route/add gateway=192.168.1.1

# Configure DNS
/ip/dns/set servers=8.8.8.8,8.8.4.4
```

2. **Firewall blocking**:
```bash
# Allow HTTPS for image pull
/ip/firewall/filter/add chain=output action=accept protocol=tcp dst-port=443
```

3. **Private package**:
   - Make package public on GitHub
   - Or use authentication (not covered in basic setup)

---

## Network and Connectivity Issues

### Can't Reach Container

**Symptom**: Can't ping or connect to container IP

**Diagnosis**:
```bash
# Ping container from router
/ping 192.168.88.10 count=5

# Check if VETH is in bridge
/interface/bridge/port/print where interface=veth1

# Check routing
/ip/route/print
```

**Solutions**:

1. **VETH not in bridge**:
```bash
/interface/bridge/port/add bridge=dockers interface=veth1
```

2. **IP address not configured**:
```bash
# Add IP to bridge
/ip/address/add address=192.168.88.1/24 interface=dockers
```

3. **Container has wrong gateway**:
```bash
# Recreate VETH with correct gateway
/interface/veth/remove veth1
/interface/veth/add name=veth1 address=192.168.88.10/24 gateway=192.168.88.1
```

---

### External Devices Can't Connect

**Symptom**: Devices on LAN can't reach SIP/MGCP server

**Diagnosis**:
```bash
# Check firewall rules
/ip/firewall/filter/print

# Check NAT rules if using bridge mode
/ip/firewall/nat/print
```

**Solutions**:

1. **Firewall blocking**:
```bash
# Allow SIP, MGCP, RTP
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=5060 comment="SIP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427 comment="MGCP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019 comment="RTP"

# Allow forwarding to container
/ip/firewall/filter/add chain=forward action=accept dst-address=192.168.88.10
```

2. **Missing NAT rules (bridge mode)**:
```bash
/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=5060 \
    to-addresses=192.168.88.10 to-ports=5060

/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=2427 \
    to-addresses=192.168.88.10 to-ports=2427

/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp dst-port=20000-20019 \
    to-addresses=192.168.88.10 to-ports=20000-20019
```

3. **Wrong interface in NAT rule**:
```bash
# Specify incoming interface
/ip/firewall/nat/set 0 in-interface=ether1
```

---

## SIP Issues

### SIP Registration Fails

**Symptom**: SIP phone can't register

**Diagnosis**:
```bash
# Check container logs
/container/logs 0

# Verify SIP port is listening
/tool/sniffer/quick interface=veth1 port=5060

# Test from router
/tool/fetch url="http://192.168.88.10:5060" mode=tcp
```

**Solutions**:

1. **SIP port not reachable**:
```bash
# Check firewall allows UDP 5060
/ip/firewall/filter/print where dst-port=5060

# Verify container is running
/container/print where status=running
```

2. **Wrong server address on phone**:
   - Use container IP: `192.168.88.10`
   - Use port: `5060`
   - Use UDP transport (not TCP/TLS)

3. **Container not listening**:
```bash
# Check logs for startup errors
/container/logs 0
# Should see: "SIP server listening on 0.0.0.0:5060"
```

4. **Custom port not configured**:
```bash
# If using non-standard port, update container
/container/set 0 cmd="-sip-port 5061"
/container/restart 0
```

---

### SIP Call Connects but No Audio

**Symptom**: Registration works, call connects, but no dial tone

**Diagnosis**:
```bash
# Check RTP ports
/tool/sniffer/quick interface=veth1 port=20000-20019

# Check container logs for RTP info
/container/logs 0 | grep RTP
```

**Solutions**:

1. **RTP ports blocked**:
```bash
# Allow RTP port range
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019

# If bridge mode, add NAT
/ip/firewall/nat/add chain=dstnat action=dst-nat protocol=udp \
    dst-port=20000-20019 to-addresses=192.168.88.10 to-ports=20000-20019
```

2. **RTP ports exhausted**:
```bash
# Increase RTP port range
/container/set 0 cmd="-rtp-port-min 20000 -rtp-port-max 20099"
/container/restart 0
```

3. **Asymmetric routing**:
   - Use host network mode or macvlan instead of bridge
   - Ensure return path is correct

4. **Phone behind NAT**:
   - This server doesn't support NAT traversal
   - Test with phone on same LAN first

---

## MGCP Issues

### EMTA Won't Register

**Symptom**: Cable modem doesn't connect to MGCP server

**Diagnosis**:
```bash
# Check MGCP port
/tool/sniffer/quick interface=veth1 port=2427

# Check container logs
/container/logs 0 | grep MGCP

# Verify EMTA is getting correct call agent
/ip/dhcp-server/lease/print detail
```

**Solutions**:

1. **DHCP Option 122 not set**:
```bash
# Add MGCP call agent option
/ip/dhcp-server/option/add name=mgcp-ca code=122 value="s'192.168.88.10:2427'"
/ip/dhcp-server/network/set 0 dhcp-option=mgcp-ca

# Force EMTA to renew lease
# (power cycle EMTA)
```

2. **MGCP port blocked**:
```bash
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427
```

3. **EMTA manually configured with wrong IP**:
   - Update EMTA config file to point to `192.168.88.10:2427`
   - Or use correct router/container IP

4. **MGCP port in use**:
```bash
# Check what's listening on 2427
/tool/sniffer/quick port=2427

# Change container port if needed
/container/set 0 cmd="-mgcp-port 2428"
```

---

### EMTA Registers but No Dial Tone

**Symptom**: MGCP device registers, off-hook works, but no audio

**Diagnosis**:
```bash
# Enable verbose logging
/container/set 0 cmd="-verbose"
/container/restart 0

# Check logs for RTP info
/container/logs 0

# Verify EMTA is sending RTP destination
/tool/sniffer/quick interface=veth1 port=2427
```

**Solutions**:

1. **RTP not being sent**:
   - Check RTP port range (20000-20019) is open
   - Verify firewall/NAT rules for RTP

2. **Wrong codec**:
   - Server uses PCMU/G.711 μ-law
   - Verify EMTA supports PCMU codec

3. **EMTA not sending SDP**:
   - Check EMTA configuration
   - Enable SDP in NTFY or CRCX messages

4. **Network routing issue**:
```bash
# Test connectivity from container to EMTA
/tool/sniffer/quick interface=veth1 src-address=192.168.88.10
```

---

## Performance Issues

### High CPU Usage

**Symptom**: Router CPU at 100%

**Diagnosis**:
```bash
# Check CPU usage
/system/resource/print

# Check which process
/system/resource/cpu/print

# Check container CPU
/container/print detail
```

**Solutions**:

1. **Too many concurrent sessions**:
   - Default supports 20 concurrent calls (RTP port pool)
   - Increase RTP port range if needed

2. **Logging overhead**:
```bash
# Disable verbose logging
/container/set 0 cmd=""
/container/restart 0
```

3. **Set CPU limit**:
```bash
/container/set 0 cpu=500
# 500 = 0.5 CPU core in millicores
```

---

### Memory Issues

**Symptom**: Container crashes with OOM errors

**Diagnosis**:
```bash
# Check memory usage
/system/resource/print

# Check container memory
/container/print detail
```

**Solutions**:

1. **Increase memory limit**:
```bash
/container/set 0 memory=64M
```

2. **Too many logs**:
   - Disable verbose mode
   - Logs consume memory

---

## Logs and Debugging

### Enable Verbose Logging

```bash
# Set verbose flag
/container/set 0 cmd="-verbose"
/container/restart 0

# View logs
/container/logs 0
```

### Understanding Log Messages

**Normal startup**:
```
Starting go_sip v0.1.0
SIP:  0.0.0.0:5060
MGCP: 0.0.0.0:2427
RTP:  ports 20000-20019
SIP server listening on 0.0.0.0:5060
MGCP server listening on 0.0.0.0:2427
```

**SIP registration**:
```
New SIP client 192.168.1.100:54321 user=alice
SIP registered user=alice contact=<sip:alice@192.168.1.100:5060>
```

**SIP call**:
```
SIP session started user=alice call-id=abc123 peer=192.168.1.100:54321
RTP started to 192.168.1.100:20000
SIP session ended user=alice call-id=abc123
```

**MGCP registration**:
```
New MGCP client 192.168.1.50:49152
MGCP device registered: aaln/1@192.168.1.50
```

**MGCP session**:
```
MGCP session started conn-id=a1b2c3d4 peer=192.168.1.50:49152
RTP started to 192.168.1.50:49152
MGCP session ended conn-id=a1b2c3d4
```

### Packet Capture

```bash
# Capture SIP traffic
/tool/sniffer/quick interface=veth1 port=5060 file-name=sip.pcap

# Capture MGCP traffic
/tool/sniffer/quick interface=veth1 port=2427 file-name=mgcp.pcap

# Download and analyze with Wireshark
```

---

## Common Error Messages

### "bind: address already in use"

**Cause**: Another service is using the same port

**Solution**:
```bash
# Check what's using the port
/ip/service/print

# Disable MikroTik's built-in SIP
/ip/service/disable sip

# Or use different port
/container/set 0 cmd="-sip-port 5061"
```

---

### "no route to host"

**Cause**: Container can't reach destination

**Solution**:
```bash
# Check routing
/ip/route/print

# Add default route for container subnet
/ip/route/add dst-address=0.0.0.0/0 gateway=192.168.88.1
```

---

### "permission denied"

**Cause**: Container can't bind to privileged ports (<1024)

**Solution**: Ports 5060, 2427, and 20000+ are not privileged, so this shouldn't happen. If it does:
```bash
# Check container configuration
/container/print detail

# Ensure not trying to use port < 1024
```

---

## Getting Help

### Information to Provide

When seeking help, provide:

1. **Router model and RouterOS version**:
```bash
/system/resource/print
/system/routerboard/print
```

2. **Container status**:
```bash
/container/print detail
```

3. **Container logs**:
```bash
/container/logs 0
```

4. **Network configuration**:
```bash
/interface/veth/print detail
/interface/bridge/print detail
/ip/address/print
```

5. **Firewall rules**:
```bash
/ip/firewall/filter/print where dst-port~"5060|2427|20000"
/ip/firewall/nat/print
```

6. **What you're trying to do** (SIP phone, EMTA, etc.)

### Resources

- **Project**: https://github.com/awksedgreep/go-sip
- **Issues**: https://github.com/awksedgreep/go-sip/issues
- **MikroTik Docs**: https://help.mikrotik.com/docs/display/ROS/Container

---

## Quick Diagnostics Script

Copy/paste this to get diagnostic info:

```bash
echo "=== System Info ==="
/system/resource/print
echo ""
echo "=== Container Status ==="
/container/print detail
echo ""
echo "=== Container Logs (last 20 lines) ==="
/container/logs 0
echo ""
echo "=== Network Config ==="
/interface/veth/print
/ip/address/print where interface~"veth|docker"
echo ""
echo "=== Firewall Rules ==="
/ip/firewall/filter/print where dst-port~"5060|2427|20000"
/ip/firewall/nat/print where dst-port~"5060|2427|20000"
```

---

**Still having issues?** Open an issue on GitHub with the diagnostic output above!