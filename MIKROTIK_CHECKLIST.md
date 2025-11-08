# MikroTik Deployment Checklist

## Pre-Deployment

### Hardware Requirements
- [ ] MikroTik router with ARM64 architecture (RB5009, CCR2004, CCR2116, etc.)
- [ ] RouterOS version 7.6 or higher installed
- [ ] Minimum 64MB free RAM
- [ ] Minimum 10MB free disk space

### Network Requirements
- [ ] Internet connectivity for pulling container image
- [ ] Static IP address planned for container (e.g., 192.168.88.10/24)
- [ ] DNS servers configured (8.8.8.8, 8.8.4.4, or your preferred)
- [ ] SSH access to router enabled and tested

### Information Gathering
- [ ] Document current network topology
- [ ] Identify which interface(s) will host containers
- [ ] Plan IP addressing for container network
- [ ] List any existing services using ports 5060, 2427, or 20000-20019
- [ ] Document firewall rules to be added

---

## Phase 1: Router Preparation

### Enable Container Support
- [ ] Enable container mode: `/system/device-mode/update container=yes`
- [ ] Router rebooted automatically
- [ ] Router came back online (verify SSH access)
- [ ] Container mode confirmed: `/system/device-mode/print` shows `container: yes`

### Create Container Network
- [ ] Bridge created: `/interface/bridge/add name=dockers`
- [ ] VETH interface created with IP and gateway
- [ ] VETH added to bridge
- [ ] Bridge IP address configured
- [ ] Test connectivity: `/ping 192.168.88.10` (should fail at this point, that's OK)

**Commands Used:**
```
/interface/veth/add name=veth1 address=192.168.88.10/24 gateway=192.168.88.1
/interface/bridge/add name=dockers
/interface/bridge/port add bridge=dockers interface=veth1
/ip/address/add address=192.168.88.1/24 interface=dockers
```

---

## Phase 2: Firewall Configuration

### Add Firewall Rules
- [ ] SIP port (5060/UDP) allowed
- [ ] MGCP port (2427/UDP) allowed
- [ ] RTP ports (20000-20019/UDP) allowed
- [ ] Container network forwarding allowed
- [ ] Rules tested (use `/ip/firewall/filter/print` to verify)

**Commands Used:**
```
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=5060 comment="SIP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=2427 comment="MGCP"
/ip/firewall/filter/add chain=input action=accept protocol=udp dst-port=20000-20019 comment="RTP"
/ip/firewall/filter/add chain=forward action=accept dst-address=192.168.88.0/24 comment="To containers"
```

### Configure NAT (if using bridge mode)
- [ ] DSTNAT rule for SIP (5060/UDP)
- [ ] DSTNAT rule for MGCP (2427/UDP)
- [ ] DSTNAT rule for RTP range (20000-20019/UDP)
- [ ] Rules verified with `/ip/firewall/nat/print`

---

## Phase 3: Container Deployment

### Pull Container Image
- [ ] Container added: `/container/add remote-image=ghcr.io/awksedgreep/go-sip:latest interface=veth1 start-on-boot=yes`
- [ ] Wait for download (check status with `/container/print`)
- [ ] Status shows "running" (not "stopped" or "error")
- [ ] Image size confirmed (~948 KB for ARM64)

### Configure Container (Optional)
- [ ] Environment variables set (if customizing ports/settings)
- [ ] Command-line arguments configured (if needed)
- [ ] Resource limits set (CPU/memory)
- [ ] Start-on-boot enabled

---

## Phase 4: Verification

### Container Health
- [ ] Container status: `/container/print detail` shows "running"
- [ ] Container logs visible: `/container/logs 0`
- [ ] Logs show successful startup:
  ```
  Starting go_sip v0.1.0
  SIP:  0.0.0.0:5060
  MGCP: 0.0.0.0:2427
  RTP:  ports 20000-20019
  SIP server listening on 0.0.0.0:5060
  MGCP server listening on 0.0.0.0:2427
  ```
- [ ] No error messages in logs

### Network Connectivity
- [ ] Ping container from router: `/ping 192.168.88.10` succeeds
- [ ] Ping container from LAN device: `ping 192.168.88.10` succeeds
- [ ] Traceroute shows correct path
- [ ] No packet loss observed

### Port Verification
- [ ] SIP port reachable (test from LAN device or phone)
- [ ] MGCP port reachable (if using EMTA)
- [ ] No conflicts with existing services
- [ ] Packet sniffer confirms traffic: `/tool/sniffer/quick interface=veth1 port=5060`

---

## Phase 5: Client Configuration

### For SIP Phones/ATAs
- [ ] Phone configured with server IP: `192.168.88.10`
- [ ] SIP port set to: `5060`
- [ ] Transport protocol set to: `UDP`
- [ ] Username/password entered (any values work - lab only!)
- [ ] Phone registration attempted
- [ ] Phone shows "Registered" status
- [ ] Check logs for registration: `/container/logs 0`

### For EMTAs (Cable Modems with Voice)
- [ ] DHCP Option 122 configured (if using DHCP provisioning)
- [ ] Or manual call agent set to: `192.168.88.10:2427`
- [ ] EMTA rebooted/provisioned
- [ ] EMTA shows online status
- [ ] Check logs for MGCP registration: `/container/logs 0`

---

## Phase 6: Functional Testing

### SIP Test (if using SIP phone)
- [ ] Phone registered successfully
- [ ] Make a test call (dial any number)
- [ ] Hear dial tone immediately (183 Session Progress)
- [ ] Audio is clear and continuous
- [ ] No choppy or distorted audio
- [ ] Hang up call cleanly
- [ ] No errors in container logs

### MGCP Test (if using EMTA)
- [ ] EMTA registered with MGCP server
- [ ] Analog phone plugged into EMTA
- [ ] Go off-hook
- [ ] Hear dial tone immediately
- [ ] Dial tone is continuous (350Hz + 440Hz dual-tone)
- [ ] Audio is clear
- [ ] Go on-hook
- [ ] Dial tone stops
- [ ] Check logs show session start/end

### RTP Test
- [ ] RTP traffic visible: `/tool/sniffer/quick interface=veth1 port=20000-20019`
- [ ] RTP packets flowing to client IP
- [ ] No packet loss
- [ ] Jitter is minimal
- [ ] Audio quality is good

---

## Phase 7: Monitoring and Maintenance

### Set Up Monitoring
- [ ] Create script to check container status
- [ ] Set up alerts for container failures (optional)
- [ ] Document normal log patterns
- [ ] Create backup of configuration

### Performance Baseline
- [ ] Document CPU usage: `/system/resource/print`
- [ ] Document memory usage
- [ ] Document network throughput
- [ ] Note number of concurrent sessions tested

### Documentation
- [ ] Document container IP address
- [ ] Document any custom ports used
- [ ] Document firewall rules added
- [ ] Document NAT rules (if applicable)
- [ ] Save this checklist with deployment date/notes

---

## Phase 8: Troubleshooting (If Issues Occur)

### Container Issues
- [ ] Review **TROUBLESHOOTING.md** guide
- [ ] Check container logs: `/container/logs 0`
- [ ] Verify container is running: `/container/print`
- [ ] Check system logs: `/log/print where topics~"container"`
- [ ] Verify resource limits not exceeded

### Network Issues
- [ ] Test ping to container
- [ ] Check firewall rules are in correct order
- [ ] Verify NAT rules (if using bridge mode)
- [ ] Check for IP conflicts
- [ ] Test from different VLANs/subnets

### Audio Issues
- [ ] Enable verbose logging: `/container/set 0 cmd="-verbose"`
- [ ] Restart container: `/container/restart 0`
- [ ] Check RTP port range is open
- [ ] Verify codec compatibility (PCMU/G.711)
- [ ] Test with different client device

---

## Success Criteria

All of the following must be true:

- ✅ Container status shows "running"
- ✅ No errors in container logs
- ✅ SIP/MGCP client can register
- ✅ Dial tone is heard on call/off-hook
- ✅ Audio is clear and continuous
- ✅ Container survives router reboot (start-on-boot works)
- ✅ CPU/memory usage is acceptable
- ✅ No firewall or connectivity issues

---

## Post-Deployment Notes

**Deployment Date:** _______________

**Deployed By:** _______________

**Container IP:** _______________

**Custom Configuration:**
```
(Note any custom ports, environment variables, or special settings)
```

**Issues Encountered:**
```
(Document any problems and how they were resolved)
```

**Client Devices:**
- Device 1: _______________ (Type/Model/IP)
- Device 2: _______________ (Type/Model/IP)
- Device 3: _______________ (Type/Model/IP)

**Performance Metrics:**
- CPU Usage: _____ %
- Memory Usage: _____ MB
- Max Concurrent Sessions Tested: _____
- Uptime: _____

---

## Quick Reference Commands

```bash
# View container status
/container/print detail

# View container logs
/container/logs 0

# Restart container
/container/restart 0

# Stop container
/container/stop 0

# Start container
/container/start 0

# Remove container
/container/remove 0

# Monitor traffic
/tool/sniffer/quick interface=veth1 port=5060

# Check firewall
/ip/firewall/filter/print where dst-port~"5060|2427|20000"

# Check resources
/system/resource/print
```

---

## Additional Resources

- **Full Deployment Guide:** MIKROTIK_DEPLOY.md
- **Quick Reference:** MIKROTIK_QUICKREF.md
- **Troubleshooting:** TROUBLESHOOTING.md
- **Project Repository:** https://github.com/awksedgreep/go-sip
- **Container Registry:** https://github.com/awksedgreep/go-sip/pkgs/container/go-sip

---

**Deployment Status:** ☐ Not Started | ☐ In Progress | ☐ Complete | ☐ Issues

**Last Updated:** _______________