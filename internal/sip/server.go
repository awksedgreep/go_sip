package sip

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yourusername/go_sip/internal/rtp"
)

// Config holds SIP server configuration
type Config struct {
	BindIP       string
	Port         int
	Verbose      bool
	RTPAllocator *rtp.PortAllocator
}

// Server represents a SIP server
type Server struct {
	config       Config
	conn         *net.UDPConn
	registrar    map[string]string // user -> contact
	sessions     map[string]*Session
	peers        map[string]bool
	mu           sync.RWMutex
	rtpAllocator *rtp.PortAllocator
}

// Session represents an active SIP session
type Session struct {
	CallID     string
	User       string
	RemoteAddr *net.UDPAddr
	RTPPort    int
	ToneGen    *rtp.ToneGenerator
	cancel     context.CancelFunc
}

// NewServer creates a new SIP server
func NewServer(config Config) *Server {
	return &Server{
		config:       config,
		registrar:    make(map[string]string),
		sessions:     make(map[string]*Session),
		peers:        make(map[string]bool),
		rtpAllocator: config.RTPAllocator,
	}
}

// Start starts the SIP server
func (s *Server) Start(ctx context.Context) error {
	addr := net.UDPAddr{
		IP:   net.ParseIP(s.config.BindIP),
		Port: s.config.Port,
	}

	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		return fmt.Errorf("failed to start SIP server: %w", err)
	}
	s.conn = conn

	fmt.Printf("SIP server listening on %s:%d\n", s.config.BindIP, s.config.Port)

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

		msg, err := Parse(buf[:n])
		if err != nil {
			continue
		}

		// Track new peers
		peerKey := remoteAddr.String()
		s.mu.Lock()
		if !s.peers[peerKey] {
			s.peers[peerKey] = true
			user := msg.ExtractUser()
			fmt.Printf("New SIP client %s user=%s\n", peerKey, user)
		}
		s.mu.Unlock()

		// Log request if verbose
		if s.config.Verbose && msg.StartLine.IsRequest() {
			user := msg.ExtractUser()
			callID := msg.GetCallID()
			fmt.Printf("SIP %s from %s user=%s call-id=%s\n",
				msg.StartLine.Method, peerKey, user, callID)
		}

		// Handle message
		s.handleMessage(msg, remoteAddr)
	}
}

// handleMessage routes SIP messages to appropriate handlers
func (s *Server) handleMessage(msg *Message, remoteAddr *net.UDPAddr) {
	if !msg.StartLine.IsRequest() {
		return // Ignore responses
	}

	var response []byte

	switch msg.StartLine.Method {
	case "OPTIONS":
		response = s.buildOptionsResponse(msg)
	case "REGISTER":
		response = s.handleRegister(msg)
	case "INVITE":
		response = s.handleInvite(msg, remoteAddr)
	case "BYE":
		response = s.handleBye(msg)
	case "CANCEL":
		response = s.build200OK(msg)
	case "ACK":
		return // ACK doesn't require response
	default:
		response = s.buildMethodNotAllowed(msg)
	}

	if response != nil {
		s.conn.WriteToUDP(response, remoteAddr)
	}
}

// handleRegister processes REGISTER requests
func (s *Server) handleRegister(msg *Message) []byte {
	user := msg.ExtractUser()
	contact := msg.GetContact()

	// Check for Authorization header
	if msg.GetAuthorization() == "" {
		// First request - send 401 challenge
		return s.build401Challenge(msg)
	}

	// Accept any authorization (lab only!)
	s.mu.Lock()
	s.registrar[user] = contact
	s.mu.Unlock()

	fmt.Printf("SIP registered user=%s contact=%s\n", user, contact)

	return s.build200OK(msg)
}

// handleInvite processes INVITE requests with early media
func (s *Server) handleInvite(msg *Message, remoteAddr *net.UDPAddr) []byte {
	user := msg.ExtractUser()
	callID := msg.GetCallID()

	// Extract RTP info from SDP
	destIP, destPort := s.extractRTPFromSDP(msg.Body)
	if s.config.Verbose {
		fmt.Printf("SIP INVITE SDP parsing: destIP=%s destPort=%d body_len=%d\n", destIP, destPort, len(msg.Body))
	}
	if destIP == "" || destPort == 0 {
		fmt.Printf("SIP INVITE rejected: invalid SDP (destIP=%s destPort=%d)\n", destIP, destPort)
		return s.buildBadRequest(msg, "Invalid SDP")
	}

	// Allocate RTP port for dial tone
	rtpPort, err := s.rtpAllocator.Allocate()
	if err != nil {
		return s.buildServerError(msg, "No RTP ports available")
	}

	// Start RTP tone generator
	toneGen, err := rtp.NewToneGenerator(destIP, destPort)
	if err != nil {
		fmt.Printf("SIP INVITE failed to create tone generator: %v\n", err)
		s.rtpAllocator.Release(rtpPort)
		return s.buildServerError(msg, "Failed to start RTP")
	}

	ctx, cancel := context.WithCancel(context.Background())
	go toneGen.Start(ctx)

	// Store session
	session := &Session{
		CallID:     callID,
		User:       user,
		RemoteAddr: remoteAddr,
		RTPPort:    rtpPort,
		ToneGen:    toneGen,
		cancel:     cancel,
	}

	s.mu.Lock()
	s.sessions[callID] = session
	s.mu.Unlock()

	fmt.Printf("SIP session started user=%s call-id=%s peer=%s\n", user, callID, remoteAddr)

	// Get our local IP
	localIP := s.getLocalIP()

	// Build SDP for 183 Session Progress
	sdp := s.buildSDP(localIP, rtpPort)

	return s.build183SessionProgress(msg, sdp)
}

// handleBye processes BYE requests
func (s *Server) handleBye(msg *Message) []byte {
	callID := msg.GetCallID()

	s.mu.Lock()
	session, exists := s.sessions[callID]
	if exists {
		delete(s.sessions, callID)
	}
	s.mu.Unlock()

	if exists {
		// Stop RTP tone generator
		session.cancel()
		session.ToneGen.Stop()

		// Release RTP port
		s.rtpAllocator.Release(session.RTPPort)

		fmt.Printf("SIP session ended user=%s call-id=%s\n", session.User, callID)
	}

	return s.build200OK(msg)
}

// Response builders

func (s *Server) build200OK(msg *Message) []byte {
	return s.buildResponse(msg, 200, "OK", nil, "")
}

func (s *Server) build183SessionProgress(msg *Message, sdp string) []byte {
	headers := map[string]string{
		"Content-Type": "application/sdp",
	}
	return s.buildResponse(msg, 183, "Session Progress", headers, sdp)
}

func (s *Server) build401Challenge(msg *Message) []byte {
	nonce := fmt.Sprintf("%d", rand.Uint64())
	headers := map[string]string{
		"WWW-Authenticate": fmt.Sprintf(`Digest realm="lab", nonce="%s", algorithm=MD5`, nonce),
	}
	return s.buildResponse(msg, 401, "Unauthorized", headers, "")
}

func (s *Server) buildOptionsResponse(msg *Message) []byte {
	headers := map[string]string{
		"Allow": "INVITE, ACK, CANCEL, BYE, OPTIONS, REGISTER",
	}
	return s.buildResponse(msg, 200, "OK", headers, "")
}

func (s *Server) buildBadRequest(msg *Message, reason string) []byte {
	return s.buildResponse(msg, 400, reason, nil, "")
}

func (s *Server) buildMethodNotAllowed(msg *Message) []byte {
	headers := map[string]string{
		"Allow": "INVITE, ACK, CANCEL, BYE, OPTIONS, REGISTER",
	}
	return s.buildResponse(msg, 405, "Method Not Allowed", headers, "")
}

func (s *Server) buildServerError(msg *Message, reason string) []byte {
	return s.buildResponse(msg, 500, reason, nil, "")
}

// buildResponse constructs a SIP response
func (s *Server) buildResponse(msg *Message, code int, reason string, extraHeaders map[string]string, body string) []byte {
	var lines []string

	// Status line
	lines = append(lines, fmt.Sprintf("SIP/2.0 %d %s", code, reason))

	// Copy required headers from request
	if via := msg.GetVia(); via != "" {
		lines = append(lines, "Via: "+via)
	}

	from := msg.GetFrom()
	lines = append(lines, "From: "+from)

	to := msg.GetTo()
	// Add tag to To header if not present
	if !strings.Contains(to, ";tag=") {
		to += ";tag=srvr"
	}
	lines = append(lines, "To: "+to)

	if callID := msg.GetCallID(); callID != "" {
		lines = append(lines, "Call-ID: "+callID)
	}

	if cseq := msg.GetCSeq(); cseq != "" {
		lines = append(lines, "CSeq: "+cseq)
	}

	// Add Contact header for 200 OK responses
	if code == 200 {
		lines = append(lines, fmt.Sprintf("Contact: <sip:%s:%d>", s.getLocalIP(), s.config.Port))
	}

	// Add extra headers
	for k, v := range extraHeaders {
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

// buildSDP constructs a minimal SDP for dial tone
func (s *Server) buildSDP(ip string, port int) string {
	sessionID := time.Now().Unix()
	return fmt.Sprintf(`v=0
o=- %d %d IN IP4 %s
s=Dial Tone
c=IN IP4 %s
t=0 0
m=audio %d RTP/AVP 0
a=rtpmap:0 PCMU/8000
a=sendonly`, sessionID, sessionID, ip, ip, port)
}

// extractRTPFromSDP extracts destination IP and port from SDP
func (s *Server) extractRTPFromSDP(sdp string) (string, int) {
	if sdp == "" {
		return "", 0
	}

	var ip string
	var port int

	lines := strings.Split(sdp, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Connection line: c=IN IP4 192.168.1.1
		if strings.HasPrefix(line, "c=") {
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

// getLocalIP returns the local IP address
func (s *Server) getLocalIP() string {
	// Try to get the IP we're bound to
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

// GetStats returns current server statistics
func (s *Server) GetStats() map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return map[string]int{
		"registered_users": len(s.registrar),
		"active_sessions":  len(s.sessions),
		"known_peers":      len(s.peers),
	}
}

// GetSession returns a session by CallID (for testing)
func (s *Server) GetSession(callID string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[callID]
}

// IsUserRegistered checks if a user is registered (for testing)
func (s *Server) IsUserRegistered(username string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.registrar[username]
	return exists
}
