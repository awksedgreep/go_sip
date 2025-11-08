package sip

import (
	"fmt"
	"strconv"
	"strings"
)

// Message represents a SIP message
type Message struct {
	StartLine StartLine
	Headers   map[string]string
	Body      string
}

// StartLine represents the first line of a SIP message
type StartLine struct {
	Method  string // For requests: INVITE, REGISTER, etc.
	URI     string // Request URI
	Version string // SIP/2.0
	Code    int    // For responses: 200, 183, etc.
	Reason  string // For responses: OK, Session Progress, etc.
}

// IsRequest returns true if this is a SIP request
func (s StartLine) IsRequest() bool {
	return s.Method != ""
}

// IsResponse returns true if this is a SIP response
func (s StartLine) IsResponse() bool {
	return s.Code > 0
}

// Parse parses a SIP message from raw bytes
func Parse(data []byte) (*Message, error) {
	lines := strings.Split(string(data), "\r\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty message")
	}

	// Parse start line
	startLine, err := parseStartLine(lines[0])
	if err != nil {
		return nil, fmt.Errorf("invalid start line: %w", err)
	}

	// Find empty line that separates headers from body
	headerEnd := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "" {
			headerEnd = i
			break
		}
	}

	if headerEnd == -1 {
		headerEnd = len(lines)
	}

	// Parse headers
	headers := make(map[string]string)
	for i := 1; i < headerEnd; i++ {
		if lines[i] == "" {
			break
		}
		k, v := parseHeader(lines[i])
		if k != "" {
			headers[strings.ToLower(k)] = v
		}
	}

	// Parse body (everything after empty line)
	body := ""
	if headerEnd+1 < len(lines) {
		body = strings.Join(lines[headerEnd+1:], "\r\n")
	}

	return &Message{
		StartLine: startLine,
		Headers:   headers,
		Body:      body,
	}, nil
}

// parseStartLine parses the first line of a SIP message
func parseStartLine(line string) (StartLine, error) {
	parts := strings.Fields(line)
	if len(parts) < 3 {
		return StartLine{}, fmt.Errorf("invalid start line")
	}

	// Check if it's a request (METHOD URI VERSION) or response (VERSION CODE REASON)
	if strings.HasPrefix(parts[0], "SIP/") {
		// Response: SIP/2.0 200 OK
		code, err := strconv.Atoi(parts[1])
		if err != nil {
			return StartLine{}, fmt.Errorf("invalid response code: %w", err)
		}
		reason := strings.Join(parts[2:], " ")
		return StartLine{
			Version: parts[0],
			Code:    code,
			Reason:  reason,
		}, nil
	}

	// Request: INVITE sip:user@host SIP/2.0
	return StartLine{
		Method:  parts[0],
		URI:     parts[1],
		Version: parts[2],
	}, nil
}

// parseHeader parses a single header line
func parseHeader(line string) (string, string) {
	idx := strings.Index(line, ":")
	if idx == -1 {
		return "", ""
	}
	key := strings.TrimSpace(line[:idx])
	value := strings.TrimSpace(line[idx+1:])
	return key, value
}

// Header returns the value of a header (case-insensitive)
func (m *Message) Header(name string) string {
	return m.Headers[strings.ToLower(name)]
}

// GetVia returns the Via header
func (m *Message) GetVia() string {
	if v := m.Header("via"); v != "" {
		return v
	}
	return m.Header("v")
}

// GetFrom returns the From header
func (m *Message) GetFrom() string {
	if v := m.Header("from"); v != "" {
		return v
	}
	return m.Header("f")
}

// GetTo returns the To header
func (m *Message) GetTo() string {
	if v := m.Header("to"); v != "" {
		return v
	}
	return m.Header("t")
}

// GetCallID returns the Call-ID header
func (m *Message) GetCallID() string {
	if v := m.Header("call-id"); v != "" {
		return v
	}
	return m.Header("i")
}

// GetCSeq returns the CSeq header
func (m *Message) GetCSeq() string {
	return m.Header("cseq")
}

// GetCSeqMethod returns just the method from CSeq header
func (m *Message) GetCSeqMethod() string {
	cseq := m.GetCSeq()
	if cseq == "" {
		return ""
	}
	parts := strings.Fields(cseq)
	if len(parts) >= 2 {
		return parts[1]
	}
	return ""
}

// GetContact returns the Contact header
func (m *Message) GetContact() string {
	return m.Header("contact")
}

// GetContentType returns the Content-Type header
func (m *Message) GetContentType() string {
	return m.Header("content-type")
}

// GetContentLength returns the Content-Length as an integer
func (m *Message) GetContentLength() int {
	cl := m.Header("content-length")
	if cl == "" {
		return 0
	}
	n, err := strconv.Atoi(cl)
	if err != nil {
		return 0
	}
	return n
}

// GetAuthorization returns the Authorization header
func (m *Message) GetAuthorization() string {
	return m.Header("authorization")
}

// ExtractUser tries to extract username from various SIP headers
func (m *Message) ExtractUser() string {
	// Try From header first
	from := m.GetFrom()
	if from != "" {
		if user := extractUserFromURI(from); user != "" {
			return user
		}
	}

	// Try To header
	to := m.GetTo()
	if to != "" {
		if user := extractUserFromURI(to); user != "" {
			return user
		}
	}

	// Try Request-URI
	if m.StartLine.IsRequest() {
		if user := extractUserFromURI(m.StartLine.URI); user != "" {
			return user
		}
	}

	return ""
}

// extractUserFromURI extracts username from a SIP URI
// Examples: "sip:alice@example.com" -> "alice"
//
//	"<sip:bob@192.168.1.1:5060>" -> "bob"
//	"Alice <sip:alice@example.com>" -> "alice"
func extractUserFromURI(uri string) string {
	// Remove display name if present
	if idx := strings.Index(uri, "<"); idx != -1 {
		if end := strings.Index(uri, ">"); end != -1 {
			uri = uri[idx+1 : end]
		}
	}

	// Find sip: or sips:
	if idx := strings.Index(uri, "sip:"); idx != -1 {
		uri = uri[idx+4:]
	} else if idx := strings.Index(uri, "sips:"); idx != -1 {
		uri = uri[idx+5:]
	}

	// Extract username (before @)
	if idx := strings.Index(uri, "@"); idx != -1 {
		return uri[:idx]
	}

	return ""
}
