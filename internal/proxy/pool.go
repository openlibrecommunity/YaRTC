package proxy

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"

	"github.com/xtaci/smux"
)

type streamOpener interface {
	OpenStream() (*smux.Stream, error)
}

// Pool balances smux v2 streams across multiple concurrent call sessions.
type Pool struct {
	mu       sync.RWMutex
	sessions []*smux.Session
	rr       atomic.Uint64
	closed   atomic.Bool
}

func NewPool() *Pool {
	return &Pool{}
}

func (p *Pool) Add(s *smux.Session) int {
	if s == nil || s.IsClosed() {
		return p.Count()
	}
	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		_ = s.Close()
		return 0
	}
	p.sessions = append(p.sessions, s)
	n := len(p.sessions)
	p.mu.Unlock()

	go func() {
		<-s.CloseChan()
		p.Remove(s)
	}()
	return n
}

func (p *Pool) Remove(s *smux.Session) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.sessions[:0]
	for _, cur := range p.sessions {
		if cur != s && !cur.IsClosed() {
			out = append(out, cur)
		}
	}
	p.sessions = out
	return len(p.sessions)
}

func (p *Pool) Count() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	n := 0
	for _, s := range p.sessions {
		if !s.IsClosed() {
			n++
		}
	}
	return n
}

func (p *Pool) Close() {
	if p.closed.Swap(true) {
		return
	}
	p.mu.Lock()
	all := p.sessions
	p.sessions = nil
	p.mu.Unlock()
	for _, s := range all {
		_ = s.Close()
	}
}

func (p *Pool) OpenStream() (*smux.Stream, error) {
	p.mu.RLock()
	candidates := make([]*smux.Session, 0, len(p.sessions))
	for _, s := range p.sessions {
		if !s.IsClosed() {
			candidates = append(candidates, s)
		}
	}
	p.mu.RUnlock()

	if len(candidates) == 0 {
		return nil, errors.New("no active call sessions in pool")
	}

	start := int(p.rr.Add(1)-1) % len(candidates)
	tried := make([]bool, len(candidates))

	for attempt := 0; attempt < len(candidates); attempt++ {
		bestIdx := -1
		bestLoad := int(^uint(0) >> 1)
		for offset := 0; offset < len(candidates); offset++ {
			idx := (start + offset) % len(candidates)
			if tried[idx] {
				continue
			}
			s := candidates[idx]
			if s.IsClosed() {
				tried[idx] = true
				continue
			}
			load := s.NumStreams()
			if load < bestLoad {
				bestLoad = load
				bestIdx = idx
			}
		}
		if bestIdx < 0 {
			break
		}
		tried[bestIdx] = true
		stream, err := candidates[bestIdx].OpenStream()
		if err == nil {
			return stream, nil
		}
		p.Remove(candidates[bestIdx])
	}
	return nil, errors.New("all call sessions failed to open stream")
}

// ServeSOCKSPool listens on loopback and multiplexes SOCKS5 traffic across all sessions in pool.
func ServeSOCKSPool(ctx context.Context, l net.Listener, pool *Pool) error {
	host, _, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("SOCKS listener must be bound to a loopback IP")
	}
	go func() {
		<-ctx.Done()
		_ = l.Close()
		pool.Close()
	}()
	sem := make(chan struct{}, 256)
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer c.Close()
			handleSOCKS(ctx, c, pool)
		}()
	}
}
