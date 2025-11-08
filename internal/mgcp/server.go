package mgcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yourusername/go_sip/internal/rtp"
)

// Config holds MGCP server configuration
type Config struct {
	BindIP       string
	Port         int
	Verbose      bool
	RTPAllocator *rtp.PortAllocator
}

// Server represents an MGCP server
type Server struct {
	config    Config
	conn      *net.UDPConn
	devices   map[string]*Device // endpoint -> device
	sessions  map[string]*Session
	peers     map[string]bool
	mu        sync.RWMutex
	allocator *rtp.PortAllocator
}

// Device represents a registered MGCP endpoint
type Device struct {
	Endpoint   string
	IPAddress  net.IP
	Port       int
	LastSeen   time.Time
	RemoteAddr *net.UDPAddr
}

// Session represents an active MGCP call session
type Session struct {
	ConnID     string
	Endpoint   string
	RemoteAddr *net.UDPAddr
	RTPPort    int
	LocalIP    string
	ToneGen    *rtp.ToneGenerator
	cancel     context.CancelFunc
}

// Message represents a parsed MGCP message
type Message struct {
	Verb     string
	TxnID    string
	Endpoint string
	Headers  map[string]string
	Body     string
}

// NewServer creates a new MGCP server
func NewServer(config Config) *Server {
	return &Server{
		config:    config,
		devices:   make(map[string]*Device),
		sessions:  make(map[string]*Session),
		peers:     make(map[string]bool),
		allocator: config.RTPAllocator,
	}
}

// Start starts the MGCP server
func (s *Server) Start(ctx context.Context) error {
	addr := net.UDPAddr{
		IP:   net.ParseIP(s.config.BindIP),
		Port: s.config.Port,
	}

	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		return fmt.Errorf("failed to start MGCP server: %w", err)
	}
	s.conn = conn

	fmt.Printf("MGCP server listening on %s:%d\n", s.config.BindIP, s.config.Port)

	// Handle incoming packets
	go s.handlePackets(ctx)

	<-ctx.Done()
	s.conn.Close()
	return nil
}

// handlePackets processes incoming UDP packets
func (s *Server) handlePackets(ctx context.Context) {
	buf := make([]byte, 4096)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		s.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		n, remoteAddr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			continue
		}

		msg, err := parseMGCPMessage(buf[:n])
		if err != nil {
			continue
		}

		// Track new peers
		peerKey := remoteAddr.String()
		s.mu.Lock()
		if !s.peers[peerKey] {
			s.peers[peerKey] = true
			fmt.Printf("New MGCP client %s\n", peerKey)
		}
		s.mu.Unlock()

		// Log request if verbose
		if s.config.Verbose {
			fmt.Printf("MGCP %s from %s txid=%s\n", msg.Verb, peerKey, msg.TxnID)
		}

		// Handle message
		s.handleMessage(msg, remoteAddr)
	}
}

// handleMessage routes MGCP messages to appropriate handlers
func (s *Server) handleMessage(msg *Message, remoteAddr *net.UDPAddr) {
	var response []byte

	switch msg.Verb {
	case "AUEP": // Audit Endpoint - used for registration
		response = s.handleAUEP(msg, remoteAddr)
	case "AUCX": // Audit Connection - also used for registration
		response = s.handleAUCX(msg, remoteAddr)
	case "RQNT": // Request Notification - arm off-hook detection
		response = s.handleRQNT(msg)
	case "NTFY": // Notify - off-hook event happened
		response = s.handleNTFY(msg, remoteAddr)
	case "CRCX": // Create Connection - start dial tone
		response = s.handleCRCX(msg, remoteAddr)
	case "MDCX": // Modify Connection - update RTP target
		response = s.handleMDCX(msg)
	case "DLCX": // Delete Connection - end call
		response = s.handleDLCX(msg)
	default:
		// Accept unknown commands
		response = s.build200(msg)
	}

	if response != nil {
		s.conn.WriteToUDP(response, remoteAddr)
	}
}

// handleAUEP handles Audit Endpoint requests (registration)
func (s *Server) handleAUEP(msg *Message, remoteAddr *net.UDPAddr) []byte {
	endpoint := msg.Endpoint
	if endpoint == "" {
		endpoint = remoteAddr.String()
	}

	s.mu.Lock()
	s.devices[endpoint] = &Device{
		Endpoint:   endpoint,
		IPAddress:  remoteAddr.IP,
		Port:       remoteAddr.Port,
		LastSeen:   time.Now(),
		RemoteAddr: remoteAddr,
	}
	s.mu.Unlock()

	if s.config.Verbose {
		fmt.Printf("MGCP device registered: %s\n", endpoint)
	}

	return s.build200(msg)
}

// handleAUCX handles Audit Connection requests (also registration)
func (s *Server) handleAUCX(msg *Message, remoteAddr *net.UDPAddr) []byte {
	return s.handleAUEP(msg, remoteAddr)
}

// handleRQNT handles Request Notification (arm off-hook detection)
func (s *Server) handleRQNT(msg *Message) []byte {
	// Client is asking us to notify them of off-hook (hd) events
	// We just acknowledge - the client will send NTFY when it happens
	return s.build200(msg)
}

// handleNTFY handles Notify (off-hook event)
func (s *Server) handleNTFY(msg *Message, remoteAddr *net.UDPAddr) []byte {
	// Check if this is an off-hook notification
	events := msg.Headers["o"]
	if events == "" {
		events = msg.Headers["ob"]
	}

	hasOffHook := strings.Contains(events, "hd")

	if hasOffHook {
		if s.config.Verbose {
			fmt.Printf("MGCP off-hook detected from %s endpoint=%s\n", remoteAddr, msg.Endpoint)
		}

		// Off-hook detected - create session with dial tone
		connID := msg.Headers["i"]
		if connID == "" {
			connID = randomHex(8)
		}

		// Check if session already exists
		s.mu.RLock()
		_, exists := s.sessions[connID]
		s.mu.RUnlock()

		if !exists {
			// Allocate RTP port
			rtpPort, err := s.allocator.Allocate()
			if err != nil {
				fmt.Printf("MGCP failed to allocate RTP port: %v\n", err)
				return s.buildError(msg, 403, "Insufficient Resources")
			}

			localIP := s.getLocalIP()

			// Parse SDP to get RTP target
			destIP, destPort := parseSDP(msg.Body)
			if destIP == "" || destPort == 0 {
				// No SDP provided - log warning but still accept the NTFY
				// Real devices may send NTFY without SDP and expect CRCX/MDCX later
				if s.config.Verbose {
					fmt.Printf("MGCP NTFY without valid SDP, endpoint=%s - will wait for CRCX\n", msg.Endpoint)
				}
				s.allocator.Release(rtpPort)
				return s.build200(msg)
			}

			// Start RTP tone generator
			toneGen, err := rtp.NewToneGenerator(destIP, destPort)
			if err != nil {
				fmt.Printf("MGCP failed to start tone generator: %v\n", err)
				s.allocator.Release(rtpPort)
				return s.buildError(msg, 500, "Internal Server Error")
			}

			ctx, cancel := context.WithCancel(context.Background())
			go toneGen.Start(ctx)

			session := &Session{
				ConnID:     connID,
				Endpoint:   msg.Endpoint,
				RemoteAddr: remoteAddr,
				RTPPort:    rtpPort,
				LocalIP:    localIP,
				ToneGen:    toneGen,
				cancel:     cancel,
			}

			s.mu.Lock()
			s.sessions[connID] = session
			s.mu.Unlock()

			fmt.Printf("MGCP session started conn-id=%s endpoint=%s peer=%s\n", connID, msg.Endpoint, remoteAddr)
		}
	}

	return s.build200(msg)
}

// handleCRCX handles Create Connection (start dial tone)
func (s *Server) handleCRCX(msg *Message, remoteAddr *net.UDPAddr) []byte {
	if s.config.Verbose {
		fmt.Printf("MGCP CRCX processing: endpoint=%s body_len=%d\n", msg.Endpoint, len(msg.Body))
	}

	// Allocate RTP port
	rtpPort, err := s.allocator.Allocate()
	if err != nil {
		fmt.Printf("MGCP CRCX failed to allocate RTP port: %v\n", err)
		return s.buildError(msg, 403, "Insufficient Resources")
	}

	localIP := s.getLocalIP()

	// Generate connection ID
	connID := randomHex(8)

	// Parse SDP to get RTP target
	destIP, destPort := parseSDP(msg.Body)
	if s.config.Verbose {
		fmt.Printf("MGCP CRCX SDP parsing: destIP=%s destPort=%d\n", destIP, destPort)
	}
	if destIP != "" && destPort > 0 {
		// Start RTP tone generator
		toneGen, err := rtp.NewToneGenerator(destIP, destPort)
		if err != nil {
			s.allocator.Release(rtpPort)
			return s.buildError(msg, 500, "Internal Server Error")
		}

		ctx, cancel := context.WithCancel(context.Background())
		go toneGen.Start(ctx)

		session := &Session{
			ConnID:     connID,
			Endpoint:   msg.Endpoint,
			RemoteAddr: remoteAddr,
			RTPPort:    rtpPort,
			LocalIP:    localIP,
			ToneGen:    toneGen,
			cancel:     cancel,
		}

		s.mu.Lock()
		s.sessions[connID] = session
		s.mu.Unlock()

		fmt.Printf("MGCP session started conn-id=%s peer=%s\n", connID, remoteAddr)
	}

	// Build SDP response
	sdp := buildSDP(localIP, rtpPort)

	// Build 200 OK with Connection ID and SDP
	headers := map[string]string{
		"I": connID,
	}

	return s.build200WithHeaders(msg, headers, sdp)
}

// handleMDCX handles Modify Connection (update RTP target)
func (s *Server) handleMDCX(msg *Message) []byte {
	connID := msg.Headers["i"]
	if connID == "" {
		return s.buildError(msg, 400, "Missing Connection ID")
	}

	s.mu.Lock()
	session, exists := s.sessions[connID]
	s.mu.Unlock()

	if !exists {
		return s.buildError(msg, 515, "Unknown Connection ID")
	}

	// Parse new SDP target
	destIP, destPort := parseSDP(msg.Body)
	if destIP != "" && destPort > 0 {
		// Stop old tone generator
		if session.ToneGen != nil {
			session.cancel()
			session.ToneGen.Stop()
		}

		// Start new tone generator with new target
		toneGen, err := rtp.NewToneGenerator(destIP, destPort)
		if err == nil {
			ctx, cancel := context.WithCancel(context.Background())
			go toneGen.Start(ctx)

			s.mu.Lock()
			session.ToneGen = toneGen
			session.cancel = cancel
			s.mu.Unlock()
		}
	}

	return s.build200(msg)
}

// handleDLCX handles Delete Connection (end call)
func (s *Server) handleDLCX(msg *Message) []byte {
	connID := msg.Headers["i"]
	if connID == "" {
		return s.buildError(msg, 400, "Missing Connection ID")
	}

	s.mu.Lock()
	session, exists := s.sessions[connID]
	if exists {
		delete(s.sessions, connID)
	}
	s.mu.Unlock()

	if exists {
		// Stop RTP tone generator
		if session.ToneGen != nil {
			session.cancel()
			session.ToneGen.Stop()
		}

		// Release RTP port
		s.allocator.Release(session.RTPPort)

		fmt.Printf("MGCP session ended conn-id=%s\n", connID)
	}

	return s.build200(msg)
}

// Response builders

func (s *Server) build200(msg *Message) []byte {
	return s.build200WithHeaders(msg, nil, "")
}

func (s *Server) build200WithHeaders(msg *Message, headers map[string]string, body string) []byte {
	var lines []string

	// Status line: "200 <txnid> OK"
	lines = append(lines, fmt.Sprintf("200 %s OK", msg.TxnID))

	// Headers
	for k, v := range headers {
		lines = append(lines, fmt.Sprintf("%s: %s", k, v))
	}

	// Content-Length
	if body != "" {
		lines = append(lines, fmt.Sprintf("Content-Length: %d", len(body)))
	} else {
		lines = append(lines, "Content-Length: 0")
	}

	// Empty line before body
	lines = append(lines, "")

	// Body
	if body != "" {
		lines = append(lines, body)
	}

	return []byte(strings.Join(lines, "\r\n"))
}

func (s *Server) buildError(msg *Message, code int, reason string) []byte {
	return []byte(fmt.Sprintf("%d %s %s\r\n", code, msg.TxnID, reason))
}

// Helper functions

func (s *Server) getLocalIP() string {
	if s.config.BindIP != "0.0.0.0" && s.config.BindIP != "" {
		return s.config.BindIP
	}

	// Get first non-loopback IP
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}

	return "127.0.0.1"
}

func randomHex(n int) string {
	bytes := make([]byte, n)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

// parseMGCPMessage parses an MGCP message from raw bytes
func parseMGCPMessage(data []byte) (*Message, error) {
	lines := strings.Split(string(data), "\r\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty message")
	}

	// Parse first line: "VERB txnid endpoint [MGCP 1.0]"
	parts := strings.Fields(lines[0])
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid first line")
	}

	msg := &Message{
		Verb:     parts[0],
		TxnID:    parts[1],
		Endpoint: parts[2],
		Headers:  make(map[string]string),
	}

	// Find empty line separating headers from body
	bodyStart := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "" {
			bodyStart = i
			break
		}
		// Parse header: "Key: Value"
		idx := strings.Index(lines[i], ":")
		if idx != -1 {
			key := strings.ToLower(strings.TrimSpace(lines[i][:idx]))
			value := strings.TrimSpace(lines[i][idx+1:])
			msg.Headers[key] = value
		}
	}

	// Parse body (SDP)
	if bodyStart != -1 && bodyStart+1 < len(lines) {
		msg.Body = strings.Join(lines[bodyStart+1:], "\r\n")
	}

	return msg, nil
}

// parseSDP extracts IP and port from SDP body
func parseSDP(sdp string) (string, int) {
	if sdp == "" {
		return "", 0
	}

	var ip string
	var port int

	// Handle both \r\n and \n line endings
	sdp = strings.ReplaceAll(sdp, "\r\n", "\n")
	lines := strings.Split(sdp, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Connection line: c=IN IP4 192.168.1.1
		if strings.HasPrefix(line, "c=IN IP4 ") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				ip = parts[2]
			}
		}

		// Media line: m=audio 20000 RTP/AVP 0
		if strings.HasPrefix(line, "m=audio ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				port, _ = strconv.Atoi(parts[1])
			}
		}
	}

	return ip, port
}

// buildSDP constructs SDP for MGCP response
func buildSDP(ip string, port int) string {
	return fmt.Sprintf(`v=0
o=mgcp 0 0 IN IP4 %s
s=-
c=IN IP4 %s
t=0 0
m=audio %d RTP/AVP 0
a=rtpmap:0 PCMU/8000
a=ptime:20`, ip, ip, port)
}

// GetStats returns current server statistics
func (s *Server) GetStats() map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return map[string]int{
		"registered_devices": len(s.devices),
		"active_sessions":    len(s.sessions),
		"known_peers":        len(s.peers),
	}
}

// GetSessionByEndpoint returns a session by endpoint name (for testing)
func (s *Server) GetSessionByEndpoint(endpoint string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, session := range s.sessions {
		if session.Endpoint == endpoint {
			return session
		}
	}
	return nil
}

// GetSession returns a session by connection ID (for testing)
func (s *Server) GetSession(connID string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[connID]
}

// IsDeviceRegistered checks if a device is registered (for testing)
func (s *Server) IsDeviceRegistered(endpoint string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.devices[endpoint]
	return exists
}
