// Copyright (c) 2026 Aristarh Ucolov.

package util

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

//go:noinline
func growStack(n int) int {
	var b [256]byte
	b[n%256] = byte(n)
	if n == 0 {
		return int(b[0])
	}
	return growStack(n-1) + int(b[n%256])
}

//go:noinline
func holdStack(c *[700]uint32, gate <-chan struct{}) { <-gate }

// Reads that wait while stacks move must not write into memory that has been
// given to somebody else since (see ReadUDP): with ReadFromUDP and Go 1.26.0
// this fails — or crashes — within the first rounds.
func TestReadUDPLeavesForeignMemoryAlone(t *testing.T) {
	const sockets, rounds, mark = 32, 6, uint32(0xA5A5A5A5)
	var ports []int
	var got, bad atomic.Int64
	var value atomic.Uint32
	for i := 0; i < sockets; i++ {
		c, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
		if err != nil {
			t.Skip("no UDP here: ", err)
		}
		defer c.Close()
		ports = append(ports, c.LocalAddr().(*net.UDPAddr).Port)
		go func() {
			buf := make([]byte, 2048)
			for {
				growStack(60)
				n, err := ReadUDP(c, buf)
				if err != nil {
					return
				}
				if string(buf[:n]) == "hello" {
					got.Add(1)
				}
			}
		}()
	}
	snd, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Skip("no UDP here: ", err)
	}
	defer snd.Close()
	for r := 0; r < rounds; r++ {
		time.Sleep(3 * time.Millisecond)
		runtime.GC() // the waiting readers' stacks shrink: their old memory is free
		gate := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 1500; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var c [700]uint32
				for i := range c {
					c[i] = mark
				}
				holdStack(&c, gate)
				for i := range c {
					if c[i] != mark {
						bad.Add(1)
						value.Store(c[i])
					}
				}
			}()
		}
		time.Sleep(3 * time.Millisecond)
		for _, p := range ports {
			_, _ = snd.WriteToUDP([]byte("hello"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p})
		}
		time.Sleep(3 * time.Millisecond)
		close(gate)
		wg.Wait()
	}
	if n := bad.Load(); n > 0 {
		t.Fatalf("%d places of foreign memory were overwritten (with %d)", n, value.Load())
	}
	for i := 0; i < 100 && got.Load() < sockets; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if got.Load() < sockets {
		t.Fatalf("only %d packets of %d came through", got.Load(), sockets*rounds)
	}
}

// Nothing in the panel reads UDP any other way.
func TestUDPIsReadThroughReadUDP(t *testing.T) {
	re := regexp.MustCompile(`\.(ReadFromUDP|ReadFromUDPAddrPort)\(|net\.PacketConn`)
	for _, dir := range []string{filepath.Join("..", "..", "internal"), filepath.Join("..", "..", "cmd")} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, _ := os.ReadFile(p)
			for i, line := range strings.Split(string(data), "\n") {
				if code, _, _ := strings.Cut(line, "//"); re.MatchString(code) {
					t.Errorf("%s:%d: %s — use util.ReadUDP", p, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
	}
}
