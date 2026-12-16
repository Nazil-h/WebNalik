package auth

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// LoginLimiter restricts failed login attempts per IP within a sliding window.
type LoginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	maxFails int
	window   time.Duration
	now      func() time.Time
}

func NewLoginLimiter(maxFails int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{
		attempts: make(map[string][]time.Time),
		maxFails: maxFails,
		window:   window,
		now:      time.Now,
	}
}

func (l *LoginLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := l.now().Add(-l.window)
	list := pruneTimestamps(l.attempts[ip], cutoff)
	if len(list) == 0 {
		delete(l.attempts, ip)
		return true
	}
	l.attempts[ip] = list
	return len(list) < l.maxFails
}

func (l *LoginLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	cutoff := now.Add(-l.window)
	list := pruneTimestamps(l.attempts[ip], cutoff)
	list = append(list, now)
	l.attempts[ip] = list
}

func (l *LoginLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, ip)
}

func pruneTimestamps(list []time.Time, cutoff time.Time) []time.Time {
	if len(list) == 0 {
		return nil
	}
	n := 0
	for _, ts := range list {
		if ts.After(cutoff) {
			list[n] = ts
			n++
		}
	}
	return list[:n]
}

func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
