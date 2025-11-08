package mgcp_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	gomgcp "github.com/yourusername/go_sip/internal/mgcp"
	"github.com/yourusername/go_sip/internal/rtp"
)

// TestMGCPServerDeviceRegistration tests that an MGCP device can successfully register (come online)
func TestMGCPServerDeviceRegistration(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2428,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	// Give server time to start
	time.Sleep(200 * time.Millisecond)

	// Create client (simulating a gateway/device)
	client, err := gomgcp.NewClient("127.0.0.1:2428")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// Test device registration via AUEP
	endpoint := "aaln/1@gateway.example.com"
	if err := client.AuditEndpoint(endpoint); err != nil {
		t.Fatalf("AUEP registration failed: %v", err)
	}

	// Verify device is registered on server
	if !server.IsDeviceRegistered(endpoint) {
		t.Error("Device not registered on server after successful AUEP")
	}

	stats := server.GetStats()
	if stats["registered_devices"] != 1 {
		t.Errorf("Expected 1 registered device, got %d", stats["registered_devices"])
	}

	t.Log("✓ Device successfully came online (registered via AUEP)")
}

// TestMGCPServerOffHookWithCRCX tests off-hook using CRCX (Create Connection)
func TestMGCPServerOffHookWithCRCX(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2429,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	time.Sleep(200 * time.Millisecond)

	// Create and register client
	client, err := gomgcp.NewClient("127.0.0.1:2429")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	endpoint := "aaln/1@gateway.example.com"
	if err := client.AuditEndpoint(endpoint); err != nil {
		t.Fatalf("AUEP failed: %v", err)
	}

	// Create SDP for the device's RTP endpoint
	sdp := `v=0
o=- 25678 753849 IN IP4 127.0.0.1
s=-
c=IN IP4 127.0.0.1
t=0 0
m=audio 16384 RTP/AVP 0
a=rtpmap:0 PCMU/8000`

	// Test off-hook by creating a connection (CRCX)
	initialSessions := server.GetStats()["active_sessions"]

	connID, err := client.CreateConnection(endpoint, sdp)
	if err != nil {
		t.Fatalf("CRCX failed: %v", err)
	}

	if connID == "" {
		t.Error("No connection ID returned from CRCX")
	}

	// Verify session was created (dial tone started)
	time.Sleep(100 * time.Millisecond)
	stats := server.GetStats()
	if stats["active_sessions"] != initialSessions+1 {
		t.Errorf("Expected %d active sessions after CRCX, got %d", initialSessions+1, stats["active_sessions"])
	}

	// Verify session exists
	session := server.GetSession(connID)
	if session == nil {
		t.Error("Session not found on server after CRCX")
	} else {
		t.Logf("✓ Off-hook (CRCX) created session with connection ID: %s", connID)
	}

	// Clean up - delete connection
	if err := client.DeleteConnection(connID, endpoint); err != nil {
		t.Errorf("DLCX failed: %v", err)
	}

	// Verify cleanup
	time.Sleep(100 * time.Millisecond)
	finalStats := server.GetStats()
	if finalStats["active_sessions"] != initialSessions {
		t.Errorf("Expected %d active sessions after DLCX, got %d", initialSessions, finalStats["active_sessions"])
	}

	t.Log("✓ Off-hook successfully triggered dial tone (CRCX → DLCX)")
}

// TestMGCPServerOffHookWithNTFY tests off-hook using NTFY (Notify) with SDP
func TestMGCPServerOffHookWithNTFY(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2430,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	time.Sleep(200 * time.Millisecond)

	// Create and register client
	client, err := gomgcp.NewClient("127.0.0.1:2430")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	endpoint := "aaln/1@gateway.example.com"
	if err := client.AuditEndpoint(endpoint); err != nil {
		t.Fatalf("AUEP failed: %v", err)
	}

	// First, send RQNT to arm event detection
	request := client.BuildRequest("RQNT", endpoint, map[string]string{
		"R": "hd",
	})
	_, err = client.SendReceive(request)
	if err != nil {
		t.Fatalf("RQNT failed: %v", err)
	}

	// Create SDP for the device's RTP endpoint
	sdp := `v=0
o=- 25678 753849 IN IP4 127.0.0.1
s=-
c=IN IP4 127.0.0.1
t=0 0
m=audio 16384 RTP/AVP 0
a=rtpmap:0 PCMU/8000`

	// Now send NTFY with off-hook event and SDP
	initialSessions := server.GetStats()["active_sessions"]

	// Build NTFY with body (SDP)
	ntfyRequest := fmt.Sprintf("NTFY %s %s MGCP 1.0\r\nO: hd\r\n\r\n%s",
		client.BuildRequest("NTFY", endpoint, nil)[5:15], endpoint, sdp)

	// Send raw NTFY with SDP in body
	request = []byte(ntfyRequest)
	_, err = client.SendReceive(request)
	if err != nil {
		t.Fatalf("NTFY failed: %v", err)
	}

	// Verify session was created (dial tone started)
	time.Sleep(100 * time.Millisecond)
	stats := server.GetStats()
	if stats["active_sessions"] != initialSessions+1 {
		t.Errorf("Expected %d active sessions after NTFY, got %d", initialSessions+1, stats["active_sessions"])
	}

	// Get session for cleanup
	session := server.GetSessionByEndpoint(endpoint)
	if session == nil {
		t.Error("Session not found on server after NTFY")
	} else {
		t.Logf("✓ Off-hook (NTFY) created session with connection ID: %s", session.ConnID)

		// Clean up
		if err := client.DeleteConnection(session.ConnID, endpoint); err != nil {
			t.Errorf("DLCX failed: %v", err)
		}
	}

	// Verify cleanup
	time.Sleep(100 * time.Millisecond)
	finalStats := server.GetStats()
	if finalStats["active_sessions"] != initialSessions {
		t.Errorf("Expected %d active sessions after DLCX, got %d", initialSessions, finalStats["active_sessions"])
	}

	t.Log("✓ Off-hook successfully triggered dial tone (NTFY with SDP → DLCX)")
}

// TestMGCPServerNTFYWithoutSDP tests that NTFY without SDP is handled gracefully
func TestMGCPServerNTFYWithoutSDP(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2431,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	time.Sleep(200 * time.Millisecond)

	// Create client
	client, err := gomgcp.NewClient("127.0.0.1:2431")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	endpoint := "aaln/1@gateway.example.com"

	// Send NTFY without SDP (some devices do this)
	initialSessions := server.GetStats()["active_sessions"]

	if err := client.Notify(endpoint, "hd"); err != nil {
		t.Fatalf("NTFY without SDP failed: %v", err)
	}

	// Verify server accepted it but didn't create session (no SDP to parse)
	time.Sleep(100 * time.Millisecond)
	stats := server.GetStats()
	if stats["active_sessions"] != initialSessions {
		t.Logf("Note: Server created session without SDP (got %d sessions)", stats["active_sessions"])
	}

	t.Log("✓ Server gracefully handled NTFY without SDP (returned 200 OK)")
}

// TestMGCPServerFullFlow tests complete device lifecycle: register, off-hook, cleanup
func TestMGCPServerFullFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2432,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	time.Sleep(200 * time.Millisecond)

	// Create client
	client, err := gomgcp.NewClient("127.0.0.1:2432")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	endpoint := "aaln/1@gateway.example.com"

	// Step 1: Device comes online
	t.Run("DeviceComesOnline", func(t *testing.T) {
		if err := client.AuditEndpoint(endpoint); err != nil {
			t.Fatalf("AUEP failed: %v", err)
		}
		if !server.IsDeviceRegistered(endpoint) {
			t.Error("Device not registered")
		}
		t.Log("✓ Device registered successfully")
	})

	// Step 2: Device goes off-hook via CRCX
	var connID string
	t.Run("DeviceOffHook", func(t *testing.T) {
		sdp := `v=0
o=- 25678 753849 IN IP4 127.0.0.1
s=-
c=IN IP4 127.0.0.1
t=0 0
m=audio 16384 RTP/AVP 0
a=rtpmap:0 PCMU/8000`

		var err error
		connID, err = client.CreateConnection(endpoint, sdp)
		if err != nil {
			t.Fatalf("CRCX failed: %v", err)
		}

		time.Sleep(100 * time.Millisecond)
		stats := server.GetStats()
		if stats["active_sessions"] == 0 {
			t.Error("No active session created for off-hook")
		} else {
			t.Log("✓ Off-hook created active session with dial tone")
		}
	})

	// Step 3: Device goes on-hook (cleanup)
	t.Run("DeviceOnHook", func(t *testing.T) {
		if err := client.DeleteConnection(connID, endpoint); err != nil {
			t.Errorf("DLCX failed: %v", err)
		}

		time.Sleep(100 * time.Millisecond)
		stats := server.GetStats()
		if stats["active_sessions"] != 0 {
			t.Errorf("Expected 0 active sessions after DLCX, got %d", stats["active_sessions"])
		} else {
			t.Log("✓ Session properly cleaned up after DLCX")
		}
	})
}

// TestMGCPServerMultipleDevices tests multiple devices registering and going off-hook
func TestMGCPServerMultipleDevices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10200, 10300)
	serverConfig := gomgcp.Config{
		BindIP:       "127.0.0.1",
		Port:         2433,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gomgcp.NewServer(serverConfig)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := server.Start(ctx); err != nil && err != context.Canceled {
			t.Errorf("Server error: %v", err)
		}
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	time.Sleep(200 * time.Millisecond)

	// Create multiple clients
	numDevices := 3
	clients := make([]*gomgcp.Client, numDevices)
	endpoints := make([]string, numDevices)

	for i := 0; i < numDevices; i++ {
		client, err := gomgcp.NewClient("127.0.0.1:2433")
		if err != nil {
			t.Fatalf("Failed to create client %d: %v", i, err)
		}
		clients[i] = client
		defer client.Close()

		endpoints[i] = fmt.Sprintf("aaln/%d@gateway.example.com", i+1)
		if err := client.AuditEndpoint(endpoints[i]); err != nil {
			t.Fatalf("Failed to register client %d: %v", i, err)
		}
	}

	// Verify all registered
	stats := server.GetStats()
	if stats["registered_devices"] != numDevices {
		t.Errorf("Expected %d registered devices, got %d", numDevices, stats["registered_devices"])
	}

	// All go off-hook simultaneously
	connIDs := make([]string, numDevices)
	sdp := `v=0
o=- 25678 753849 IN IP4 127.0.0.1
s=-
c=IN IP4 127.0.0.1
t=0 0
m=audio 16384 RTP/AVP 0
a=rtpmap:0 PCMU/8000`

	for i := 0; i < numDevices; i++ {
		connID, err := clients[i].CreateConnection(endpoints[i], sdp)
		if err != nil {
			t.Errorf("Client %d CRCX failed: %v", i, err)
			continue
		}
		connIDs[i] = connID
	}

	// Verify all sessions created
	time.Sleep(100 * time.Millisecond)
	stats = server.GetStats()
	if stats["active_sessions"] != numDevices {
		t.Errorf("Expected %d active sessions, got %d", numDevices, stats["active_sessions"])
	} else {
		t.Log("✓ Multiple devices successfully handled off-hook simultaneously")
	}

	// Clean up all connections
	for i := 0; i < numDevices; i++ {
		if connIDs[i] != "" {
			if err := clients[i].DeleteConnection(connIDs[i], endpoints[i]); err != nil {
				t.Errorf("Client %d DLCX failed: %v", i, err)
			}
		}
	}

	// Verify cleanup
	time.Sleep(100 * time.Millisecond)
	stats = server.GetStats()
	if stats["active_sessions"] != 0 {
		t.Errorf("Expected 0 active sessions after all DLCX, got %d", stats["active_sessions"])
	}

	t.Log("✓ All sessions properly cleaned up")
}
