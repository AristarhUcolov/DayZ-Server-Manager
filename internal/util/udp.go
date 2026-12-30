// Copyright (c) 2026 Aristarh Ucolov.

package util

import "net"

// ReadUDP reads one packet; who sent it is not reported.
//
// It is not ReadFromUDP on purpose. Built for Windows with Go 1.26.0 or
// 1.26.1, that one gives the system the address of a variable on the
// goroutine's stack and leaves the read waiting. By the time a packet comes,
// the stack may have moved and the memory may belong to something else: Windows
// writes the length of the sender's address over it, and the panel falls over
// somewhere entirely unrelated. ReadMsgUDP keeps its bookkeeping on the heap in
// every version of Go.
func ReadUDP(c *net.UDPConn, buf []byte) (int, error) {
	n, _, _, _, err := c.ReadMsgUDP(buf, nil)
	return n, err
}
