package sip_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/yourusername/go_sip/internal/rtp"
	gosip "github.com/yourusername/go_sip/internal/sip"
)

// TestSIPServerDeviceRegistration tests that a SIP device can successfully register (come online)
func TestSIPServerDeviceRegistration(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10000, 10100)
	serverConfig := gosip.Config{
		BindIP:       "127.0.0.1",
		Port:         5070,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gosip.NewServer(serverConfig)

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

	// Create client (simulating a device)
	client, err := gosip.NewClient("sip:127.0.0.1:5070", "testuser", "testpass")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// Test registration
	if err := client.Register(); err != nil {
		t.Fatalf("Registration failed: %v", err)
	}

	// Verify device is registered on server
	if !server.IsUserRegistered("testuser") {
		t.Error("User not registered on server after successful REGISTER")
	}

	stats := server.GetStats()
	if stats["registered_users"] != 1 {
		t.Errorf("Expected 1 registered user, got %d", stats["registered_users"])
	}

	t.Log("✓ Device successfully came online (registered)")
}

// TestSIPServerOffHook tests that off-hook (INVITE) triggers dial tone
func TestSIPServerOffHook(t *testing.T) {
	// Setup server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10000, 10100)
	serverConfig := gosip.Config{
		BindIP:       "127.0.0.1",
		Port:         5071,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gosip.NewServer(serverConfig)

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
	client, err := gosip.NewClient("sip:127.0.0.1:5071", "alice", "password")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	if err := client.Register(); err != nil {
		t.Fatalf("Registration failed: %v", err)
	}

	// Test off-hook by initiating a call
	initialSessions := server.GetStats()["active_sessions"]

	// Start call in goroutine since Call() blocks for 3 seconds
	callDone := make(chan error, 1)
	go func() {
		callDone <- client.Call()
	}()

	// Wait a moment for INVITE to be processed
	time.Sleep(50 * time.Millisecond)

	// Verify session was created (dial tone started)
	stats := server.GetStats()
	if stats["active_sessions"] != initialSessions+1 {
		t.Errorf("Expected %d active sessions after INVITE, got %d", initialSessions+1, stats["active_sessions"])
	}

	// Wait for call to complete (BYE will be sent)
	if err := <-callDone; err != nil {
		t.Errorf("Call failed: %v", err)
	}

	// Verify session was cleaned up after BYE
	time.Sleep(200 * time.Millisecond)
	finalStats := server.GetStats()
	if finalStats["active_sessions"] != initialSessions {
		t.Errorf("Expected %d active sessions after BYE, got %d", initialSessions, finalStats["active_sessions"])
	}

	t.Log("✓ Off-hook successfully triggered dial tone (INVITE → 183 with RTP → BYE)")
}

// TestSIPServerFullFlow tests complete device lifecycle: register, off-hook, cleanup
func TestSIPServerFullFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10000, 10100)
	serverConfig := gosip.Config{
		BindIP:       "127.0.0.1",
		Port:         5072,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gosip.NewServer(serverConfig)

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
	client, err := gosip.NewClient("sip:127.0.0.1:5072", "bob", "secret")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// Step 1: Device comes online
	t.Run("DeviceComesOnline", func(t *testing.T) {
		if err := client.Register(); err != nil {
			t.Fatalf("Registration failed: %v", err)
		}
		if !server.IsUserRegistered("bob") {
			t.Error("Device not registered")
		}
		t.Log("✓ Device registered successfully")
	})

	// Step 2: Device goes off-hook
	t.Run("DeviceOffHook", func(t *testing.T) {
		callDone := make(chan error, 1)
		go func() {
			callDone <- client.Call()
		}()

		time.Sleep(50 * time.Millisecond)
		stats := server.GetStats()
		if stats["active_sessions"] == 0 {
			t.Error("No active session created for off-hook")
		} else {
			t.Log("✓ Off-hook created active session with dial tone")
		}

		// Wait for call to complete
		if err := <-callDone; err != nil {
			t.Errorf("Call failed: %v", err)
		}
	})

	// Step 3: Verify cleanup
	t.Run("VerifyCleanup", func(t *testing.T) {
		time.Sleep(200 * time.Millisecond)
		stats := server.GetStats()
		if stats["active_sessions"] != 0 {
			t.Errorf("Expected 0 active sessions after cleanup, got %d", stats["active_sessions"])
		} else {
			t.Log("✓ Session properly cleaned up after BYE")
		}
	})
}

// TestSIPServerMultipleDevices tests multiple devices registering and going off-hook
func TestSIPServerMultipleDevices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rtpAllocator := rtp.NewPortAllocator(10000, 10100)
	serverConfig := gosip.Config{
		BindIP:       "127.0.0.1",
		Port:         5073,
		Verbose:      true,
		RTPAllocator: rtpAllocator,
	}
	server := gosip.NewServer(serverConfig)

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
	clients := make([]*gosip.Client, 3)
	usernames := []string{"user1", "user2", "user3"}

	for i, username := range usernames {
		client, err := gosip.NewClient("sip:127.0.0.1:5073", username, "pass")
		if err != nil {
			t.Fatalf("Failed to create client %d: %v", i, err)
		}
		clients[i] = client
		defer client.Close()

		if err := client.Register(); err != nil {
			t.Fatalf("Failed to register client %d: %v", i, err)
		}
	}

	// Verify all registered
	stats := server.GetStats()
	if stats["registered_users"] != 3 {
		t.Errorf("Expected 3 registered users, got %d", stats["registered_users"])
	}

	// All go off-hook simultaneously
	var callWg sync.WaitGroup
	for i, client := range clients {
		callWg.Add(1)
		go func(idx int, c *gosip.Client) {
			defer callWg.Done()
			if err := c.Call(); err != nil {
				t.Errorf("Client %d call failed: %v", idx, err)
			}
		}(i, client)
	}

	// Wait for all calls to establish
	time.Sleep(50 * time.Millisecond)
	stats = server.GetStats()
	if stats["active_sessions"] != 3 {
		t.Errorf("Expected 3 active sessions, got %d", stats["active_sessions"])
	} else {
		t.Log("✓ Multiple devices successfully handled off-hook simultaneously")
	}

	// Wait for all calls to complete
	callWg.Wait()

	// Verify cleanup
	time.Sleep(200 * time.Millisecond)
	stats = server.GetStats()
	if stats["active_sessions"] != 0 {
		t.Errorf("Expected 0 active sessions after all calls end, got %d", stats["active_sessions"])
	}

	t.Log("✓ All sessions properly cleaned up")
}
