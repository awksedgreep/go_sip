package rtp

import (
	"context"
	"encoding/binary"
	"math"
	"math/rand"
	"net"
	"strconv"
	"sync"
	"time"
)

// ToneGenerator generates RTP packets with dial tone
type ToneGenerator struct {
	conn      *net.UDPConn
	destAddr  *net.UDPAddr
	seq       uint16
	ts        uint32
	ssrc      uint32
	frame     []byte
	done      chan struct{}
	closeOnce sync.Once
}

// NewToneGenerator creates a new RTP tone generator
func NewToneGenerator(destIP string, destPort int) (*ToneGenerator, error) {
	// Resolve destination
	destAddr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(destIP, strconv.Itoa(destPort)))
	if err != nil {
		return nil, err
	}

	// Open UDP socket on any available port
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}

	// Initialize random values
	seq := uint16(rand.Intn(65536))
	ts := rand.Uint32()
	ssrc := rand.Uint32()

	// Pre-compute dial tone frame (350Hz + 440Hz dual tone)
	frame := generateDialTone()

	return &ToneGenerator{
		conn:     conn,
		destAddr: destAddr,
		seq:      seq,
		ts:       ts,
		ssrc:     ssrc,
		frame:    frame,
		done:     make(chan struct{}),
	}, nil
}

// Start begins sending RTP packets
func (t *ToneGenerator) Start(ctx context.Context) {
	ticker := time.NewTicker(20 * time.Millisecond) // 20ms packetization
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			t.closeOnce.Do(func() {
				close(t.done)
			})
			return
		case <-t.done:
			return
		case <-ticker.C:
			t.sendPacket()
		}
	}
}

// Stop stops the tone generator
func (t *ToneGenerator) Stop() {
	t.closeOnce.Do(func() {
		close(t.done)
	})
	if t.conn != nil {
		t.conn.Close()
	}
}

// sendPacket sends a single RTP packet
func (t *ToneGenerator) sendPacket() {
	packet := t.buildRTPPacket()
	t.conn.WriteToUDP(packet, t.destAddr)

	// Increment sequence number and timestamp
	t.seq = (t.seq + 1) & 0xFFFF
	t.ts = (t.ts + 160) & 0xFFFFFFFF // 160 samples for 20ms at 8kHz
}

// buildRTPPacket constructs an RTP packet with tone payload
func (t *ToneGenerator) buildRTPPacket() []byte {
	// RTP header (12 bytes) + payload
	packet := make([]byte, 12+len(t.frame))

	// Version (2), Padding (0), Extension (0), CSRC count (0)
	packet[0] = 0x80 // 10000000

	// Marker (0), Payload type (0 = PCMU/G.711 μ-law)
	packet[1] = 0x00

	// Sequence number
	binary.BigEndian.PutUint16(packet[2:4], t.seq)

	// Timestamp
	binary.BigEndian.PutUint32(packet[4:8], t.ts)

	// SSRC
	binary.BigEndian.PutUint32(packet[8:12], t.ssrc)

	// Payload (tone samples)
	copy(packet[12:], t.frame)

	return packet
}

// generateDialTone creates 20ms of dial tone (350Hz + 440Hz) encoded as μ-law
func generateDialTone() []byte {
	const (
		sampleRate = 8000  // 8kHz
		duration   = 0.020 // 20ms
		samples    = 160   // 20ms * 8000 samples/sec
	)

	frame := make([]byte, samples)

	for i := 0; i < samples; i++ {
		t := float64(i) / sampleRate

		// Dual tone: 350Hz + 440Hz (North American dial tone)
		sample := math.Sin(2*math.Pi*350*t)*0.3 + math.Sin(2*math.Pi*440*t)*0.3

		// Convert to 16-bit PCM
		pcm16 := int16(sample * 32767)

		// Encode as μ-law
		frame[i] = linear2ulaw(pcm16)
	}

	return frame
}

// linear2ulaw converts 16-bit linear PCM to 8-bit μ-law (G.711)
func linear2ulaw(sample int16) byte {
	const (
		bias = 0x84
		clip = 32635
	)

	// Get sign and magnitude
	sign := byte(0)
	if sample < 0 {
		sign = 0x80
		sample = -sample
	}

	// Clip
	if sample > clip {
		sample = clip
	}

	// Add bias
	sample += bias

	// Find exponent
	var exponent byte
	if sample >= 256 {
		exponent = 0
		for sample >= 256 {
			sample >>= 1
			exponent++
		}
	}

	// Find mantissa
	mantissa := byte((sample >> (exponent + 3)) & 0x0F)

	// Combine sign, exponent, and mantissa
	ulaw := sign | (exponent << 4) | mantissa

	// Complement (μ-law standard)
	return ^ulaw
}
