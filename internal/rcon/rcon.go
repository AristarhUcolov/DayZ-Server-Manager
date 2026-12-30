// Copyright (c) 2026 Aristarh Ucolov.
//
// BattlEye RCon protocol client (UDP). Pure stdlib.
//
// Protocol recap (from the public BE RCon spec):
//
//	header           = 'B' 'E' crc32(rest) 0xFF
//	login request    = header 0x00 password
//	login response   = header 0x00 0x01(ok)/0x00(fail)
//	command request  = header 0x01 seq cmd
//	command response = header 0x01 seq payload            (single-packet)
//	                 | header 0x01 seq 0x00 count idx payload   (multi-packet)
//	server message   = header 0x02 seq payload            (keep-alive + logs)
//	keep-alive       = header 0x01 seq                     (empty command)
//
// The CRC is little-endian CRC-32/IEEE of everything after the 4-byte CRC
// slot (i.e., starting at 0xFF). The only non-obvious thing: BE expects a
// bitwise-NOT of the IEEE CRC in little-endian — actually it's just the
// standard CRC-32, which is what hash/crc32.ChecksumIEEE returns.
package rcon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"dayzmanager/internal/util"
)

var (
	ErrAuthFailed   = errors.New("rcon: authentication failed")
	ErrTimeout      = errors.New("rcon: timeout")
	ErrNotConnected = errors.New("rcon: not connected")
)

const (
	keepAliveInterval = 30 * time.Second
	readTimeout       = 5 * time.Second
	// If no valid packet (command reply OR keep-alive echo) arrives for this
	// long, the link is silently dead (e.g. the server restarted) — close it so
	// the next command reconnects instead of stalling on a 5 s timeout.
	staleTimeout = 3 * keepAliveInterval
)

// Conn is a live BattlEye RCon connection.
type Conn struct {
	addr  string
	pass  string
	udp   *net.UDPConn // UNCONNECTED socket — see Dial for why
	raddr *net.UDPAddr // server address we send to / expect replies from

	mu       sync.Mutex
	seq      uint32
	pending  map[byte]*pending
	closed   atomic.Bool
	readErr  atomic.Value // error
	lastRecv atomic.Int64 // unixnano of the last valid packet — liveness

	// Multipart response assembly (very rare: >1 response per seq).
	parts map[byte]map[byte][]byte // seq → partIdx → payload

	// Server message callback (logs, chat). Called from the reader goroutine
	// so it must not block.
	OnMessage func(string)
}

type pending struct {
	done chan []byte
}

// Dial connects to addr (host:port), logs in, and starts the keep-alive
// and reader goroutines.
func Dial(addr, password string) (*Conn, error) {
	return dial(addr, password, nil)
}

// dial is Dial with the server-message callback installed before the reader
// goroutine starts, so setting it never races readLoop (and no message that
// arrives right after login is missed).
func dial(addr, password string, onMessage func(string)) (*Conn, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	// IMPORTANT: use an UNCONNECTED socket (ListenUDP + WriteToUDP/ReadUDP)
	// rather than a connected one (DialUDP). On Windows a *connected* UDP socket
	// that received an ICMP "port unreachable" (e.g. a packet sent in the brief
	// window the BattlEye RCon port wasn't listening yet) starts dropping all
	// subsequent valid datagrams — the login is accepted server-side but the
	// client never receives any reply, so every command times out and the panel
	// reconnects in a loop ("RCon admin logged in" every few seconds). An
	// unconnected socket receives from any source and isn't poisoned by that.
	u, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		return nil, err
	}
	disableConnReset(u) // belt-and-suspenders for the same Windows quirk
	c := &Conn{
		addr:    addr,
		pass:    password,
		udp:     u,
		raddr:   udpAddr,
		pending: map[byte]*pending{},
		parts:   map[byte]map[byte][]byte{},

		OnMessage: onMessage,
	}
	c.lastRecv.Store(time.Now().UnixNano())

	// Login.
	if err := c.sendFrame(append([]byte{0x00}, []byte(password)...)); err != nil {
		_ = u.Close()
		return nil, err
	}
	_ = u.SetReadDeadline(time.Now().Add(readTimeout))
	buf := make([]byte, 4096)
	n, err := util.ReadUDP(u, buf)
	_ = u.SetReadDeadline(time.Time{})
	if err != nil {
		_ = u.Close()
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return nil, ErrTimeout
		}
		return nil, err
	}
	pkt, err := parseHeader(buf[:n])
	if err != nil {
		_ = u.Close()
		return nil, err
	}
	if len(pkt) < 2 || pkt[0] != 0x00 {
		_ = u.Close()
		return nil, fmt.Errorf("rcon: unexpected login reply: % x", pkt)
	}
	if pkt[1] != 0x01 {
		_ = u.Close()
		return nil, ErrAuthFailed
	}

	dbg("connected to %s, login ok", addr)
	go func() {
		defer guard("reader", func() { _ = c.Close() })
		c.readLoop()
	}()
	go func() {
		defer guard("keep-alive", func() { _ = c.Close() })
		c.keepAlive()
	}()
	return c, nil
}

// Command sends an RCon command and waits for the server's reply.
func (c *Conn) Command(cmd string) (string, error) {
	if c.closed.Load() {
		return "", ErrNotConnected
	}
	seq := byte(atomic.AddUint32(&c.seq, 1) - 1) // BE spec: sequence starts at 0
	p := &pending{done: make(chan []byte, 4)}
	c.mu.Lock()
	c.pending[seq] = p
	c.mu.Unlock()

	frame := append([]byte{0x01, seq}, []byte(cmd)...)
	dbg("send seq=%d cmd=%q", seq, cmd)
	if err := c.sendFrame(frame); err != nil {
		c.mu.Lock()
		delete(c.pending, seq)
		c.mu.Unlock()
		return "", err
	}

	select {
	case reply, ok := <-p.done:
		if !ok {
			// Close() ran while we waited: the command may never have reached
			// the server — not a success with an empty reply.
			return "", ErrNotConnected
		}
		dbg("reply seq=%d len=%d", seq, len(reply))
		return string(reply), nil
	case <-time.After(readTimeout):
		dbg("TIMEOUT seq=%d cmd=%q (no matching reply in %s)", seq, cmd, readTimeout)
		c.mu.Lock()
		delete(c.pending, seq)
		c.mu.Unlock()
		return "", ErrTimeout
	}
}

// Close tears down the connection.
func (c *Conn) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	err := c.udp.Close()
	c.mu.Lock()
	for _, p := range c.pending {
		close(p.done)
	}
	c.pending = map[byte]*pending{}
	c.mu.Unlock()
	return err
}

// ---------------------------------------------------------------------------

func (c *Conn) sendFrame(payload []byte) error {
	body := append([]byte{0xFF}, payload...)
	crc := crc32.ChecksumIEEE(body)
	out := make([]byte, 0, 6+len(payload)+1)
	out = append(out, 'B', 'E')
	out = binary.LittleEndian.AppendUint32(out, crc)
	out = append(out, body...)
	_, err := c.udp.WriteToUDP(out, c.raddr)
	return err
}

// parseHeader validates and strips the BE header, returning the payload
// (everything after the 0xFF byte).
func parseHeader(b []byte) ([]byte, error) {
	if len(b) < 7 || b[0] != 'B' || b[1] != 'E' {
		return nil, fmt.Errorf("rcon: bad header")
	}
	gotCRC := binary.LittleEndian.Uint32(b[2:6])
	body := b[6:]
	if len(body) < 1 || body[0] != 0xFF {
		return nil, fmt.Errorf("rcon: missing 0xFF")
	}
	if crc32.ChecksumIEEE(body) != gotCRC {
		return nil, fmt.Errorf("rcon: bad crc")
	}
	return body[1:], nil
}

func (c *Conn) readLoop() {
	buf := make([]byte, 8192)
	for {
		if c.closed.Load() {
			return
		}
		n, err := util.ReadUDP(c.udp, buf)
		if err != nil {
			dbg("read error: %v", err)
			c.readErr.Store(err)
			return
		}
		pkt, err := parseHeader(buf[:n])
		if err != nil || len(pkt) < 1 {
			dbg("drop packet (%d bytes): %v", n, err)
			continue
		}
		c.lastRecv.Store(time.Now().UnixNano()) // a valid packet — peer is alive
		// parseHeader returns a slice that aliases the reusable read buffer.
		// handleCommandReply hands the payload to another goroutine (the waiting
		// Command) and stores multipart fragments for later assembly — both
		// outlive this iteration, so the next read would overwrite them.
		// Copy once here so every downstream owner has a private buffer.
		pkt = append([]byte(nil), pkt...)
		dbg("recv pkt type=0x%02x payloadLen=%d", pkt[0], len(pkt))
		switch pkt[0] {
		case 0x01:
			c.handleCommandReply(pkt[1:])
		case 0x02:
			// Server message — ack + forward.
			if len(pkt) >= 2 {
				seq := pkt[1]
				_ = c.sendFrame([]byte{0x02, seq})
				if c.OnMessage != nil {
					c.OnMessage(string(pkt[2:]))
				}
			}
		}
	}
}

func (c *Conn) handleCommandReply(b []byte) {
	if len(b) < 1 {
		return
	}
	seq := b[0]
	rest := b[1:]
	// Multipart: rest[0] == 0x00, rest[1] == total, rest[2] == index.
	if len(rest) >= 3 && rest[0] == 0x00 {
		total := rest[1]
		idx := rest[2]
		payload := rest[3:]
		c.mu.Lock()
		m, ok := c.parts[seq]
		if !ok {
			m = map[byte][]byte{}
			c.parts[seq] = m
		}
		m[idx] = payload
		if byte(len(m)) == total {
			var full []byte
			for i := byte(0); i < total; i++ {
				full = append(full, m[i]...)
			}
			delete(c.parts, seq)
			p := c.pending[seq]
			delete(c.pending, seq)
			c.mu.Unlock()
			if p != nil {
				p.done <- full
			}
			return
		}
		c.mu.Unlock()
		return
	}
	// Single-packet reply.
	c.mu.Lock()
	p := c.pending[seq]
	delete(c.pending, seq)
	c.mu.Unlock()
	dbg("cmdReply seq=%d len=%d pendingMatch=%v", seq, len(rest), p != nil)
	if p != nil {
		p.done <- rest
	}
}

func (c *Conn) keepAlive() {
	t := time.NewTicker(keepAliveInterval)
	defer t.Stop()
	for range t.C {
		if c.closed.Load() {
			return
		}
		// Liveness: the server echoes our keep-alives and command replies, so a
		// gap this long means the peer went away silently (a restart, a dropped
		// route). Close so the manager's next command reconnects cleanly instead
		// of blocking on a 5 s read timeout and then persisting a dead socket.
		if time.Since(time.Unix(0, c.lastRecv.Load())) > staleTimeout {
			dbg("keep-alive: no packet in %s — closing stale connection", staleTimeout)
			_ = c.Close()
			return
		}
		// Skip the keep-alive if a command is in flight. Keep-alive is an empty
		// command packet whose echo comes back on the same 0x01 seq channel; if
		// its seq happened to match a pending command's, the empty echo would
		// resolve that command with a blank reply. Active command traffic keeps
		// the link warm anyway, so a keep-alive is only needed when idle.
		c.mu.Lock()
		busy := len(c.pending) > 0
		c.mu.Unlock()
		if busy {
			continue
		}
		seq := byte(atomic.AddUint32(&c.seq, 1) - 1) // BE spec: sequence starts at 0
		_ = c.sendFrame([]byte{0x01, seq})
	}
}
