package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yourusername/go_sip/internal/mgcp"
	"github.com/yourusername/go_sip/internal/rtp"
	"github.com/yourusername/go_sip/internal/sip"
)

var (
	version   = "0.1.0"
	buildTime = "unknown"
)

func main() {
	// Command line flags
	var (
		sipPort     = flag.Int("sip-port", 5060, "SIP UDP port")
		mgcpPort    = flag.Int("mgcp-port", 2427, "MGCP UDP port")
		rtpPortMin  = flag.Int("rtp-port-min", 20000, "Minimum RTP port")
		rtpPortMax  = flag.Int("rtp-port-max", 20019, "Maximum RTP port")
		sipIP       = flag.String("sip-ip", "0.0.0.0", "SIP bind IP address")
		mgcpIP      = flag.String("mgcp-ip", "0.0.0.0", "MGCP bind IP address")
		verbose     = flag.Bool("verbose", false, "Enable verbose logging")
		showVersion = flag.Bool("version", false, "Show version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("go_sip v%s (built: %s)\n", version, buildTime)
		os.Exit(0)
	}

	fmt.Printf("Starting go_sip v%s\n", version)
	fmt.Printf("SIP:  %s:%d\n", *sipIP, *sipPort)
	fmt.Printf("MGCP: %s:%d\n", *mgcpIP, *mgcpPort)
	fmt.Printf("RTP:  ports %d-%d\n", *rtpPortMin, *rtpPortMax)

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize RTP port allocator
	rtpAllocator := rtp.NewPortAllocator(*rtpPortMin, *rtpPortMax)

	// Start SIP server
	sipServer := sip.NewServer(sip.Config{
		BindIP:       *sipIP,
		Port:         *sipPort,
		Verbose:      *verbose,
		RTPAllocator: rtpAllocator,
	})

	go func() {
		if err := sipServer.Start(ctx); err != nil {
			fmt.Printf("SIP server error: %v\n", err)
		}
	}()

	// Start MGCP server
	mgcpServer := mgcp.NewServer(mgcp.Config{
		BindIP:       *mgcpIP,
		Port:         *mgcpPort,
		Verbose:      *verbose,
		RTPAllocator: rtpAllocator,
	})

	go func() {
		if err := mgcpServer.Start(ctx); err != nil {
			fmt.Printf("MGCP server error: %v\n", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nShutting down gracefully...")

	// Cancel context to stop servers
	cancel()

	// Give servers time to clean up
	time.Sleep(100 * time.Millisecond)

	fmt.Println("Shutdown complete")
}
