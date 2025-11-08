package mgcp

import (
	"fmt"
	"net"
	"strconv" // Added for strconv.Atoi
	"strings"
	"time"
)

// Client represents an MGCP client
type Client struct {
	conn   *net.UDPConn
	local  *net.UDPAddr
	remote *net.UDPAddr
	txID   string
}

// NewClient creates a new MGCP client
func NewClient(serverURL string) (*Client, error) {
	_, host, port, err := ParseURL(serverURL)
	if err != nil {
		return nil, err
	}

	serverAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve server address: %w", err)
	}

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, fmt.Errorf("failed to bind client socket: %w", err)
	}

	localAddr := conn.LocalAddr().(*net.UDPAddr)

	return &Client{
		conn:   conn,
		local:  localAddr,
		remote: serverAddr,
		txID:   generateTXID(),
	}, nil
}

// ParseURL parses an MGCP URL
func ParseURL(url string) (scheme, host string, port int, err error) {
	if !strings.HasPrefix(url, "udp://") {
		scheme = "udp"
		parts := strings.Split(url, ":")
		if len(parts) < 1 {
			return "", "", 0, fmt.Errorf("invalid URL format")
		}
		host = parts[0]
		if len(parts) >= 2 {
			port, err = strconv.Atoi(parts[1])
			if err != nil {
				return "", "", 0, err
			}
		} else {
			port = 2427 // Default MGCP port
		}
	} else {
		// Handle other schemes if needed
		return "", "", 0, fmt.Errorf("unsupported URL scheme")
	}
	return scheme, host, port, nil
}

func generateTXID() string {
	return fmt.Sprintf("tx-%d", time.Now().UnixNano())
}

// AuditEndpoint sends AUEP request to register endpoint
func (c *Client) AuditEndpoint(endpoint string) error {
	request := c.BuildRequest("AUEP", endpoint, nil)
	resp, err := c.SendReceive(request)
	if err != nil {
		return err
	}
	if resp.Code != 200 {
		return fmt.Errorf("audit endpoint failed: %d", resp.Code)
	}
	return nil
}

// CreateConnection sends CRCX request to start a call
func (c *Client) CreateConnection(endpoint, sdp string) (string, error) {
	headers := map[string]string{
		"C": "1",        // Call ID
		"M": "sendrecv", // Mode
	}
	request := c.BuildRequestWithBody("CRCX", endpoint, headers, sdp)
	resp, err := c.SendReceive(request)
	if err != nil {
		return "", err
	}
	if resp.Code != 200 {
		return "", fmt.Errorf("create connection failed: %d", resp.Code)
	}
	connID := resp.Headers["I"]
	if connID == "" {
		return "", fmt.Errorf("no connection ID in response")
	}
	return connID, nil
}

// DeleteConnection sends DLCX request to end a call
func (c *Client) DeleteConnection(connID string, endpoint string) error {
	headers := map[string]string{
		"i": connID,
	}
	request := c.BuildRequest("DLCX", endpoint, headers)
	resp, err := c.SendReceive(request)
	if err != nil {
		return err
	}
	if resp.Code != 200 {
		return fmt.Errorf("delete connection failed: %d", resp.Code)
	}
	return nil
}

// Notify sends an NTFY request to the server, typically reporting an event like off-hook.
func (c *Client) Notify(endpoint, observedEvents string) error {
	headers := map[string]string{
		"O": observedEvents, // Observed Events
	}
	request := c.BuildRequest("NTFY", endpoint, headers)
	resp, err := c.SendReceive(request)
	if err != nil {
		return err
	}
	if resp.Code != 200 {
		return fmt.Errorf("notify failed: %d", resp.Code)
	}
	return nil
}

// BuildRequest constructs an MGCP request
func (c *Client) BuildRequest(verb, endpoint string, headers map[string]string) []byte {
	return c.BuildRequestWithBody(verb, endpoint, headers, "")
}

// BuildRequestWithBody constructs an MGCP request with optional body
func (c *Client) BuildRequestWithBody(verb, endpoint string, headers map[string]string, body string) []byte {
	var lines []string

	// Request line
	lines = append(lines, fmt.Sprintf("%s %s %s MGCP 1.0", verb, c.txID, endpoint))

	// Headers
	for k, v := range headers {
		lines = append(lines, fmt.Sprintf("%s: %s", k, v))
	}

	// Empty line before body
	lines = append(lines, "")

	// Body
	if body != "" {
		lines = append(lines, body)
	}

	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

// SendReceive sends a request and waits for response
func (c *Client) SendReceive(msg []byte) (*Response, error) {
	_, err := c.conn.WriteToUDP(msg, c.remote)
	if err != nil {
		return nil, err
	}

	buf := make([]byte, 4096)

	n, _, err := c.conn.ReadFromUDP(buf)

	if err != nil { // Corrected: if err != nil
		return nil, err
	}

	resp, err := parseResponse(buf[:n])

	if err != nil { // Corrected: if err != nil
		return nil, err
	}

	return resp, nil
}

// Response represents an MGCP response
type Response struct {
	Code int

	Headers map[string]string
}

// parseResponse parses MGCP response
func parseResponse(data []byte) (*Response, error) {
	lines := strings.Split(string(data), "\r\n")

	if len(lines) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	// Parse first line: "200 <txnid> OK"
	firstLine := strings.Fields(lines[0])

	if len(firstLine) < 2 {
		return nil, fmt.Errorf("invalid response line")
	}

	code, err := strconv.Atoi(firstLine[0])
	if err != nil {
		return nil, fmt.Errorf("invalid status code")
	}

	resp := &Response{
		Code:    code,
		Headers: make(map[string]string),
	}

	// Parse headers
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			break
		}

		idx := strings.Index(line, ":")
		if idx == -1 {
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		resp.Headers[key] = value
	}

	return resp, nil
}

// Close closes the client connection
func (c *Client) Close() error {
	return c.conn.Close()
}
