package rtp

import (
	"fmt"
	"sync"
)

// PortAllocator manages allocation of RTP ports
type PortAllocator struct {
	minPort   int
	maxPort   int
	allocated map[int]bool
	mu        sync.Mutex
}

// NewPortAllocator creates a new RTP port allocator
func NewPortAllocator(minPort, maxPort int) *PortAllocator {
	return &PortAllocator{
		minPort:   minPort,
		maxPort:   maxPort,
		allocated: make(map[int]bool),
	}
}

// Allocate reserves an available RTP port
func (a *PortAllocator) Allocate() (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	for port := a.minPort; port <= a.maxPort; port++ {
		if !a.allocated[port] {
			a.allocated[port] = true
			return port, nil
		}
	}

	return 0, fmt.Errorf("no RTP ports available")
}

// Release frees an allocated RTP port
func (a *PortAllocator) Release(port int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.allocated, port)
}

// AllocatedCount returns the number of currently allocated ports
func (a *PortAllocator) AllocatedCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.allocated)
}

// AvailableCount returns the number of available ports
func (a *PortAllocator) AvailableCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	total := a.maxPort - a.minPort + 1
	return total - len(a.allocated)
}
