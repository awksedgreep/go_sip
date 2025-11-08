package sip

import (
	"crypto/md5"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Client represents a SIP client
// Usage: sip.NewClient("sip:alice@192.168.1.100:5060")
type Client struct {
	LocalAddress *net.UDPAddr
	ServerURL    string
	Username     string
	ServerHost   string
	ServerPort   int
	Password     string
	AuthUser     string
	Realm        string
	Nonce        string
	CallID       string
	conn         *net.UDPConn
	localPort    int
}

// NewClient creates a new SIP client
func NewClient(serverURL, username, password string) (*Client, error) {
	// Parse server URL like "sip:192.168.1.100:5060"
	serverHost, serverPort, err := ExtractHostPort(serverURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server URL: %w", err)
	}

	return &Client{
		ServerURL:  serverURL,
		Username:   username,
		Password:   password,
		ServerHost: serverHost,
		ServerPort: serverPort,
		CallID:     generateCallID(),
		localPort:  0, // Let OS assign
	}, nil
}

// Connect establishes UDP connection to server
func (c *Client) Connect() error {
	// Resolve server address
	serverAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", c.ServerHost, c.ServerPort))
	if err != nil {
		return fmt.Errorf("failed to resolve server address: %w", err)
	}

	// Bind to any available local port
	c.LocalAddress = serverAddr

	// Open UDP socket locally
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: c.localPort})
	if err != nil {
		return fmt.Errorf("failed to bind client socket: %w", err)
	}
	c.conn = conn

	// Get actual bound port
	if c.localPort == 0 {
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		c.localPort = localAddr.Port
	}

	return nil
}

// Register performs SIP registration
func (c *Client) Register() error {
	// Initial REGISTER without credentials
	register1 := c.buildRegister()

	response1, err := c.sendReceive(register1)
	if err != nil {
		return fmt.Errorf("initial register failed: %w", err)
	}

	// Check for 401 Unauthorized
	if response1.StartLine.Code != 401 {
		if response1.StartLine.Code == 200 {
			return nil // Already registered
		}
		return fmt.Errorf("unexpected response %d to initial register", response1.StartLine.Code)
	}

	// Extract authentication challenge
	wwwAuth := response1.Header("www-authenticate")
	if wwwAuth == "" {
		return fmt.Errorf("no authentication header in 401 response")
	}

	// Parse WWW-Authenticate header
	realm, nonce, err := parseWWWAuthenticate(wwwAuth)
	if err != nil {
		return fmt.Errorf("failed to parse auth challenge: %w", err)
	}

	c.Realm = realm
	c.Nonce = nonce

	// Second REGISTER with credentials
	register2 := c.buildRegisterWithAuth()

	response2, err := c.sendReceive(register2)
	if err != nil {
		return fmt.Errorf("auth register failed: %w", err)
	}

	if response2.StartLine.Code != 200 {
		return fmt.Errorf("registration failed with %d", response2.StartLine.Code)
	}

	return nil
}

// Call initiates a call to generate dial tone
func (c *Client) Call() error {
	// Build INVITE request
	invite := c.buildInvite()

	resp, err := c.sendReceive(invite)
	if err != nil {
		return fmt.Errorf("invite failed: %w", err)
	}

	// Expect 183 Session Progress with SDP
	if resp.StartLine.Code == 183 {
		fmt.Println("🎵 Dial tone received! (RTP audio) - Check your SDP parsing")
		// Note: This is where you'd parse the SDP to start receiving RTP
	}

	// Simulate call duration (brief for testing)
	time.Sleep(100 * time.Millisecond)

	// Send BYE to end call
	bye := c.buildBye()
	c.sendReceive(bye)

	return nil
}

// Close terminates client connection
func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// sendReceive sends a request and waits for response
func (c *Client) sendReceive(msg []byte) (*Message, error) {
	if c.conn == nil {
		if err := c.Connect(); err != nil {
			return nil, err
		}
	}

	// Send request to server
	_, err := c.conn.WriteToUDP(msg, c.LocalAddress)
	if err != nil {
		return nil, err
	}

	// Wait for response with timeout
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))

	buf := make([]byte, 4096)
	n, _, err := c.conn.ReadFromUDP(buf)
	if err != nil {
		return nil, err
	}

	// Parse response using existing SIP parser
	return Parse(buf[:n])
}

// buildRegister constructs SIP REGISTER request
func (c *Client) buildRegister() []byte {
	headers := map[string]string{
		"From":           fmt.Sprintf("%s <sips:%s@%s:%d>", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"To":             fmt.Sprintf("%s <sips:%s@%s:%d>", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"Call-ID":        c.CallID,
		"CSeq":           "1 REGISTER",
		"Content-Length": "0",
	}

	return c.buildRequest("REGISTER", fmt.Sprintf("sips:%s:%d", c.ServerHost, c.ServerPort), headers, "")
}

// buildRegisterWithAuth constructs authenticated REGISTER request
func (c *Client) buildRegisterWithAuth() []byte {
	auth := c.buildAuthorization(c.Username, "REGISTER")
	requestURI := fmt.Sprintf("sips:%s:%d", c.ServerHost, c.ServerPort)

	headers := map[string]string{
		"From":           fmt.Sprintf("%s <sips:%s@%s:%d>", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"To":             fmt.Sprintf("%s <sips:%s@%s:%d>", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"Call-ID":        c.CallID,
		"CSeq":           "2 REGISTER",
		"Authorization":  auth,
		"Content-Length": "0",
	}

	return c.buildRequest("REGISTER", requestURI, headers, "")
}

// buildInvite constructs SIP INVITE request
func (c *Client) buildInvite() []byte {
	// Minimal SDP for dial tone
	sdp := fmt.Sprintf(`v=0
o=%s 0 0 IN IP4 %s
s=Phone Call
c=IN IP4 %s
t=0 0
m=audio 50000 RTP/AVP 0
a=rtpmap:0 PCMU/8000
a=recvonly`, c.Username, c.GetLocalIP(), c.GetLocalIP())

	headers := map[string]string{
		"From":           fmt.Sprintf("%s <sips:%s@%s:%d>;tag=client123", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"To":             fmt.Sprintf("\u003csips:1000@%s:%d\u003e", c.ServerHost, c.ServerPort),
		"Call-ID":        c.CallID,
		"CSeq":           "3 INVITE",
		"Content-Type":   "application/sdp",
		"Content-Length": fmt.Sprintf("%d", len(sdp)),
	}

	return c.buildRequest("INVITE", fmt.Sprintf("sips:1000@%s:%d", c.ServerHost, c.ServerPort), headers, sdp)
}

// buildBye constructs SIP BYE request
func (c *Client) buildBye() []byte {
	headers := map[string]string{
		"From":           fmt.Sprintf("%s <sips:%s@%s:%d\u003e;tag=client123", c.Username, c.Username, c.ServerHost, c.ServerPort),
		"To":             fmt.Sprintf("<\u003csips:1000@%s:%d\u003e;tag=srvr", c.ServerHost, c.ServerPort),
		"Call-ID":        c.CallID,
		"CSeq":           "4 BYE",
		"Content-Length": "0",
	}

	return c.buildRequest("BYE", fmt.Sprintf("sips:1000@%s:%d", c.ServerHost, c.ServerPort), headers, "")
}

// buildRequest constructs SIP request
func (c *Client) buildRequest(method, requestURI string, headers map[string]string, body string) []byte {
	var lines []string

	// Request line
	lines = append(lines, fmt.Sprintf("%s %s SIP/2.0", method, requestURI))

	// Via header
	via := fmt.Sprintf("SIP/2.0/UDP %s:%d", c.GetLocalIP(), c.localPort)
	lines = append(lines, "Via: "+via)

	// Add headers
	for k, v := range headers {
		lines = append(lines, fmt.Sprintf("%s: %s", k, v))
	}

	lines = append(lines, "User-Agent: go-sip-client/1.0")

	// Content-Length
	lines = append(lines, fmt.Sprintf("Content-Length: %d", len(body)))

	lines = append(lines, "")

	if body != "" {
		lines = append(lines, body)
	}

	return []byte(strings.Join(lines, "\r\n"))
}

// buildAuthorization constructs Authorization header
func (c *Client) buildAuthorization(username, method string) string {
	if c.Realm == "" || c.Nonce == "" {
		return ""
	}

	nonceCount := "00000001"
	clientNonce := generateClientNonce()
	qop := "auth"
	digestURI := fmt.Sprintf("sips:%s:%d", c.ServerHost, c.ServerPort)

	// Build HA1: MD5(username:realm:password)
	ha1Data := fmt.Sprintf("%s:%s:%s", username, c.Realm, c.Password)
	ha1 := fmt.Sprintf("%x", md5.Sum([]byte(ha1Data)))

	// Build HA2: MD5(method:digestURI)
	ha2Data := fmt.Sprintf("%s:%s", method, digestURI)
	ha2 := fmt.Sprintf("%x", md5.Sum([]byte(ha2Data)))

	// Build response: MD5(HA1:nonce:nc:cnonce:qop:HA2)
	responseData := fmt.Sprintf("%s:%s:%s:%s:%s:%s", ha1, c.Nonce, nonceCount, clientNonce, qop, ha2)
	response := fmt.Sprintf("%x", md5.Sum([]byte(responseData)))

	return fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", algorithm="MD5", qop=%s, nc=%s, cnonce="%s", response="%s"`,
		username, c.Realm, c.Nonce, digestURI, qop, nonceCount, clientNonce, response)
}

// Helper functions

func generateCallID() string {
	return fmt.Sprintf("call-%s", strconv.FormatInt(time.Now().UnixNano(), 16))
}

func generateClientNonce() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func (c *Client) GetLocalIP() string {
	if c.conn != nil {
		localAddr := c.conn.LocalAddr().(*net.UDPAddr)
		ip := localAddr.IP
		// Prefer IPv4
		if ip.To4() != nil {
			return ip.String()
		}
		// If IPv6, try to find an IPv4 address
		addrs, _ := net.InterfaceAddrs()
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				if ipnet.IP.To4() != nil {
					return ipnet.IP.String()
				}
			}
		}
		return "127.0.0.1"
	}

	// Fallback: get first non-loopback IPv4
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

func parseWWWAuthenticate(header string) (realm, nonce string, err error) {
	header = strings.ToLower(header)

	if strings.Contains(header, "digest") {
		// Parse: Digest realm="lab", nonce="12345678", algorithm=MD5
		parts := strings.Split(header, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if strings.Contains(part, "realm=") {
				realm = strings.Trim(strings.Split(part, "=")[1], `"`)
			}
			if strings.Contains(part, "nonce=") {
				nonce = strings.Trim(strings.Split(part, "=")[1], `"`)
			}
		}
	}

	if realm == "" || nonce == "" {
		return "", "", fmt.Errorf("failed to parse realm/nonce from auth header")
	}

	return realm, nonce, nil
}

func ExtractHostPort(sipURL string) (host string, port int, err error) {
	// Handle sip:192.168.1.100:5060 format
	if strings.HasPrefix(sipURL, "sip:") {
		sipURL = sipURL[4:]
	} else if strings.HasPrefix(sipURL, "sips:") {
		sipURL = sipURL[5:]
	}

	// Parse host:port
	parts := strings.Split(sipURL, ":")
	if len(parts) >= 2 {
		host = parts[0]
		port, _ = strconv.Atoi(parts[1])
	} else {
		host = sipURL
		port = 5060 // Default SIP port
	}

	return host, port, nil
}
