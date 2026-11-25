package main

// trace.go — traceroute, without root and without the traceroute command: probes with a
// growing TTL, and the ICMP answers of the routers read from the socket's error queue
// (IP_RECVERR, like tracepath does). The probes are pings (unprivileged ICMP sockets,
// allowed by net.ipv4.ping_group_range on Debian): firewalls let them through more often
// than UDP, which is the fallback. IPv4 only.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"sync"
	"syscall"
	"time"
)

const (
	basePort = 33434
	timeout  = 2 * time.Second
)

// Hop is one roof on the way: the router at that TTL.
type Hop struct {
	TTL     int
	IP      string    // "" while nobody answered
	Name    string    // its reverse DNS, when there is one
	RTTs    []float64 // ms
	Lost    int       // probes that never came back
	Final   bool      // the destination itself (or an unreachable: the end of the road)
	Unreach string    // !H, !N, !P, !X: the road is closed
}

// Ready: the sleigh can fly there, we know what's at that roof.
func (h *Hop) Ready(probes int) bool { return len(h.RTTs) > 0 || h.Lost > 0 }

// Silent: nobody answered at all, a snowstorm.
func (h *Hop) Silent() bool { return len(h.RTTs) == 0 && h.Lost > 0 }

// RTT: the best of the probes.
func (h *Hop) RTT() float64 {
	if len(h.RTTs) == 0 {
		return 0
	}
	best := h.RTTs[0]
	for _, r := range h.RTTs[1:] {
		best = min(best, r)
	}
	return best
}

// Trace is a trace in progress, shared between the prober and the screen.
type Trace struct {
	mu       sync.Mutex
	Target   string // what was asked
	Dest     string // its IPv4
	Hops     []*Hop
	Max      int
	Probes   int
	Finished bool   // every probe is back or timed out
	Mode     string // "icmp" or "udp"
	Err      error
	cancel   context.CancelFunc
}

func (t *Trace) Lock()   { t.mu.Lock() }
func (t *Trace) Unlock() { t.mu.Unlock() }
func (t *Trace) Stop() {
	if t.cancel != nil {
		t.cancel()
	}
}

// FinalTTL: the TTL of the destination once it answered, else 0.
func (t *Trace) FinalTTL() int {
	for _, h := range t.Hops {
		if h.Final {
			return h.TTL
		}
	}
	return 0
}

// Visible: the hops worth drawing: up to the destination, or, when it never answers,
// up to a few silent roofs after the last answer (then the sleigh is lost).
func (t *Trace) Visible() []*Hop {
	if f := t.FinalTTL(); f > 0 {
		return t.Hops[:f]
	}
	last := 0
	for _, h := range t.Hops {
		if len(h.RTTs) > 0 {
			last = h.TTL
		}
	}
	n := len(t.Hops)
	if t.Finished {
		n = min(n, last+3)
	}
	return t.Hops[:n]
}

// resolve finds the IPv4 of a destination.
func resolve(target string) (string, error) {
	if ip := net.ParseIP(target); ip != nil {
		if ip.To4() == nil {
			return "", fmt.Errorf("IPv6 : le traîneau ne vole qu'en IPv4")
		}
		return ip.To4().String(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", target)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("adresse inconnue : le Père Noël ne trouve pas %s", target)
	}
	return ips[0].String(), nil
}

// StartTrace resolves the target and starts probing it in the background.
func StartTrace(target string, maxHops, probes int) *Trace {
	ctx, cancel := context.WithCancel(context.Background())
	t := &Trace{Target: target, Max: maxHops, Probes: probes, cancel: cancel}
	for ttl := 1; ttl <= maxHops; ttl++ {
		t.Hops = append(t.Hops, &Hop{TTL: ttl})
	}
	go func() {
		dest, err := resolve(target)
		t.Lock()
		t.Dest, t.Err = dest, err
		t.Unlock()
		if err == nil {
			err = t.probe(ctx)
		}
		t.Lock()
		if err != nil && t.Err == nil {
			t.Err = err
		}
		t.Finished = true
		t.Unlock()
	}()
	return t
}

type sent struct {
	ttl int
	at  time.Time
}

// probe: pings when this user may send them, UDP otherwise.
func (t *Trace) probe(ctx context.Context) error {
	if fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP); err == nil {
		syscall.Close(fd)
		t.Lock()
		t.Mode = "icmp"
		t.Unlock()
		return t.probeICMP(ctx)
	}
	t.Lock()
	t.Mode = "udp"
	t.Unlock()
	return t.probeUDP(ctx)
}

// probeICMP: one ping socket per probe, so that its answer (an echo reply from the
// destination, or a router's error) can only be about that probe.
func (t *Trace) probeICMP(ctx context.Context) error {
	var dst [4]byte
	copy(dst[:], net.ParseIP(t.Dest).To4())
	type probe struct {
		fd, ttl int
		at      time.Time
	}
	var open []probe
	defer func() {
		for _, p := range open {
			syscall.Close(p.fd)
		}
	}()
	seq := 0
	send := func(ttl int) {
		fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP)
		if err != nil {
			return
		}
		syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_RECVERR, 1)
		syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_TTL, ttl)
		seq++
		// echo request: type 8; the kernel sets the id and the checksum
		msg := append([]byte{8, 0, 0, 0, 0, 0, byte(seq >> 8), byte(seq)}, "ho ho ho, traineau-route"...)
		if syscall.Sendto(fd, msg, 0, &syscall.SockaddrInet4{Addr: dst}) != nil {
			syscall.Close(fd)
			return
		}
		open = append(open, probe{fd, ttl, time.Now()})
	}

	buf := make([]byte, 512)
	oob := make([]byte, 512)
	nextWave, wave := time.Now(), 0
	for {
		if ctx.Err() != nil {
			return nil
		}
		now := time.Now()
		if wave < t.Probes && !now.Before(nextWave) {
			t.Lock()
			limit := t.Max
			if f := t.FinalTTL(); f > 0 {
				limit = f
			}
			t.Unlock()
			for ttl := 1; ttl <= limit; ttl++ {
				send(ttl)
			}
			wave, nextWave = wave+1, now.Add(300*time.Millisecond)
		}
		still := open[:0]
		for _, p := range open {
			rtt := float64(time.Since(p.at).Microseconds()) / 1000
			if _, oobn, _, _, err := syscall.Recvmsg(p.fd, buf, oob, syscall.MSG_ERRQUEUE|syscall.MSG_DONTWAIT); err == nil {
				t.answer(p.ttl, rtt, oob[:oobn]) // a router: time exceeded, or unreachable
				syscall.Close(p.fd)
				continue
			}
			if n, _, err := syscall.Recvfrom(p.fd, buf, syscall.MSG_DONTWAIT); err == nil && n > 0 && buf[0] == 0 {
				t.reached(p.ttl, rtt) // the echo reply: the destination itself
				syscall.Close(p.fd)
				continue
			}
			if now.Sub(p.at) > timeout {
				t.Lock()
				t.Hops[p.ttl-1].Lost++
				t.Unlock()
				syscall.Close(p.fd)
				continue
			}
			still = append(still, p)
		}
		open = still
		if wave >= t.Probes && len(open) == 0 {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// reached: the destination answered the probe of that TTL.
func (t *Trace) reached(ttl int, rtt float64) {
	t.Lock()
	defer t.Unlock()
	h := t.Hops[ttl-1]
	if h.IP == "" {
		h.IP = t.Dest
		go t.reverse(h, t.Dest)
	}
	h.RTTs = append(h.RTTs, rtt)
	h.Final = true
}

// probeUDP sends the probes in waves (one per TTL, then again), so that no router gets
// them all at once, and collects the ICMP answers.
func (t *Trace) probeUDP(ctx context.Context) error {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err := syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_RECVERR, 1); err != nil {
		return err
	}
	var dst [4]byte
	copy(dst[:], net.ParseIP(t.Dest).To4())

	out := map[int]sent{} // port → probe
	payload := make([]byte, 32)
	copy(payload, "ho ho ho, traineau-route")
	send := func(ttl, wave int) {
		port := basePort + (wave*t.Max + ttl - 1)
		syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_TTL, ttl)
		if syscall.Sendto(fd, payload, 0, &syscall.SockaddrInet4{Port: port, Addr: dst}) == nil {
			out[port] = sent{ttl, time.Now()}
		}
	}

	buf := make([]byte, 512)
	oob := make([]byte, 512)
	nextWave, wave := time.Now(), 0
	var lastSend time.Time
	for {
		if ctx.Err() != nil {
			return nil
		}
		now := time.Now()
		if wave < t.Probes && !now.Before(nextWave) {
			t.Lock()
			limit := t.Max
			if f := t.FinalTTL(); f > 0 {
				limit = f // no need to go further than the destination
			}
			t.Unlock()
			for ttl := 1; ttl <= limit; ttl++ {
				send(ttl, wave)
			}
			lastSend, wave, nextWave = time.Now(), wave+1, now.Add(300*time.Millisecond)
		}

		n, oobn, _, from, err := syscall.Recvmsg(fd, buf, oob, syscall.MSG_ERRQUEUE|syscall.MSG_DONTWAIT)
		if err != nil {
			if !errors.Is(err, syscall.EAGAIN) {
				return err
			}
			// nothing to read: the probes too old to come back are lost
			t.Lock()
			for port, s := range out {
				if now.Sub(s.at) > timeout {
					t.Hops[s.ttl-1].Lost++
					delete(out, port)
				}
			}
			done := wave >= t.Probes && (len(out) == 0 || now.Sub(lastSend) > timeout)
			t.Unlock()
			if done {
				return nil
			}
			time.Sleep(5 * time.Millisecond)
			continue
		}
		_ = n
		sa, ok := from.(*syscall.SockaddrInet4)
		if !ok {
			continue
		}
		s, ok := out[sa.Port]
		if !ok {
			continue
		}
		delete(out, sa.Port)
		rtt := float64(time.Since(s.at).Microseconds()) / 1000
		t.answer(s.ttl, rtt, oob[:oobn])
	}
}

// answer reads the ICMP error that came back for a probe.
func (t *Trace) answer(ttl int, rtt float64, oob []byte) {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return
	}
	for _, m := range msgs {
		// struct sock_extended_err (16 bytes), then the offender: a sockaddr_in
		if m.Header.Level != syscall.IPPROTO_IP || m.Header.Type != syscall.IP_RECVERR || len(m.Data) < 24 {
			continue
		}
		origin, typ, code := m.Data[4], m.Data[5], m.Data[6]
		if origin != 2 { // SO_EE_ORIGIN_ICMP
			continue
		}
		ip := net.IP(m.Data[20:24]).String()
		if binary.LittleEndian.Uint16(m.Data[16:18]) != syscall.AF_INET {
			ip = t.Dest
		}
		t.Lock()
		h := t.Hops[ttl-1]
		if h.IP == "" {
			h.IP = ip
			go t.reverse(h, ip)
		}
		h.RTTs = append(h.RTTs, rtt)
		if typ == 3 { // unreachable: port unreachable is the destination, saying "nobody here"
			h.Final = true
			switch code {
			case 3:
			case 0:
				h.Unreach = "!N"
			case 1:
				h.Unreach = "!H"
			case 2:
				h.Unreach = "!P"
			default:
				h.Unreach = "!X"
			}
		}
		t.Unlock()
	}
}

// reverse finds the name of a roof, without making anyone wait for it.
func (t *Trace) reverse(h *Hop, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return
	}
	sort.Strings(names)
	name := names[0]
	if len(name) > 0 && name[len(name)-1] == '.' {
		name = name[:len(name)-1]
	}
	t.Lock()
	h.Name = name
	t.Unlock()
}

// ---------------------------------------------------------------- the North Pole

// StartNorthPole: a fake route, to the chimney of Santa himself (also -mock, offline).
func StartNorthPole(target string, probes int) *Trace {
	ctx, cancel := context.WithCancel(context.Background())
	route := []struct {
		name, ip string
		rtt      float64 // 0: a snowstorm
	}{
		{"box.maison", "192.168.1.254", 0.8},
		{"", "", 0},
		{"rudolph.reindeer.np", "10.24.12.1", 6.2},
		{"sapin-1.fra.np", "10.24.12.25", 11.4},
		{"", "", 0},
		{"traineau-core.lapland.fi", "10.24.12.66", 38.9},
		{"lutins-dc1.pole-nord.np", "10.24.12.200", 41.2},
		{"cheminee.pere-noel.np", "10.24.12.24", 42.0},
	}
	t := &Trace{Target: target, Dest: route[len(route)-1].ip, Max: len(route), Probes: probes, cancel: cancel}
	for i := range route {
		t.Hops = append(t.Hops, &Hop{TTL: i + 1})
	}
	go func() {
		start := time.Now()
		for i, r := range route {
			// the answers come back in a few hundred ms, a storm after its timeout
			at := time.Duration(120+i*90) * time.Millisecond
			if r.rtt == 0 {
				at = timeout
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(start.Add(at))):
			}
			t.Lock()
			h := t.Hops[i]
			if r.rtt == 0 {
				h.Lost = probes
			} else {
				h.IP, h.Name = r.ip, r.name
				for p := 0; p < probes; p++ {
					h.RTTs = append(h.RTTs, r.rtt+float64(p)*0.3)
				}
				h.Final = i == len(route)-1
			}
			t.Unlock()
		}
		t.Lock()
		t.Finished = true
		t.Unlock()
	}()
	return t
}
