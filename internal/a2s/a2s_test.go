// Copyright (c) 2026 Aristarh Ucolov.
package a2s

import (
	"bytes"
	"net"
	"testing"
	"time"
)

// TestQueryWithChallenge runs a fake server that first demands a challenge,
// then answers A2S_INFO like DayZ does.
func TestQueryWithChallenge(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 1500)
		for i := 0; i < 2; i++ {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			req := buf[:n]
			if !bytes.HasSuffix(req, []byte{1, 2, 3, 4}) {
				_, _ = pc.WriteTo([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'A', 1, 2, 3, 4}, addr)
				continue
			}
			var b bytes.Buffer
			b.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'I', 17})
			for _, s := range []string{"My DayZ", "chernarusplus", "dayz", "DayZ"} {
				b.WriteString(s)
				b.WriteByte(0)
			}
			b.Write([]byte{0x2C, 0x03, 7, 60, 0, 'd', 'w', 0, 1})
			b.WriteString("1.26.0")
			b.WriteByte(0)
			_, _ = pc.WriteTo(b.Bytes(), addr)
		}
	}()
	info, err := Query(pc.LocalAddr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "My DayZ" || info.Map != "chernarusplus" || info.Players != 7 || info.MaxPlayers != 60 || info.Version != "1.26.0" {
		t.Fatalf("info = %+v", info)
	}
}

func TestQueryTimeout(t *testing.T) {
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer pc.Close()
	if _, err := Query(pc.LocalAddr().String(), 300*time.Millisecond); err == nil {
		t.Fatal("silent server did not time out")
	}
}

// TestQueryTags: the clock in the game and the queue come with the tags, with
// any of the optional parts in front of them, and never break the rest.
func TestQueryTags(t *testing.T) {
	reply := func(extra byte, parts ...[]byte) []byte {
		var b bytes.Buffer
		b.WriteByte(17)
		for _, s := range []string{"My DayZ", "enoch", "dayz", "DayZ"} {
			b.WriteString(s)
			b.WriteByte(0)
		}
		b.Write([]byte{0x2C, 0x03, 7, 60, 0, 'd', 'w', 0, 1})
		b.WriteString("1.30.164484\x00")
		b.WriteByte(extra)
		for _, p := range parts {
			b.Write(p)
		}
		return b.Bytes()
	}
	port, id, tv := []byte{0xFE, 0x08}, []byte{1, 2, 3, 4, 5, 6, 7, 8}, []byte("\x01\x02spectators\x00")
	tags := func(s string) []byte { return []byte(s + "\x00") }
	for _, c := range []struct {
		name  string
		data  []byte
		clock string
		queue int
	}{
		{"port and tags", reply(0x80|0x20, port, tags("battleye,no3rd,lqs3,etm2.500000,entm4.000000,14:26")), "14:26", 3},
		{"everything", reply(0x80|0x10|0x40|0x20|0x01, port, id, tv, tags("battleye,external,shard,lqs0,05:41"), id), "05:41", 0},
		{"no tags", reply(0x80, port), "", 0},
		{"no clock", reply(0x20, tags("battleye,mod,lqs12")), "", 12},
		{"not a clock", reply(0x20, tags("lqsx,99:99,ab:cd,")), "", 0},
		{"cut short", reply(0x80|0x20, port, []byte("battleye,lqs3")), "", 0},
	} {
		info, err := parseInfo(c.data)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if info.Version != "1.30.164484" || info.Players != 7 || info.Clock != c.clock || info.Queue != c.queue {
			t.Errorf("%s: %+v, want clock %q, queue %d", c.name, info, c.clock, c.queue)
		}
	}
}
