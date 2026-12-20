package authn

import (
	"strings"
	"sync"
	"time"
)

type limitEntry struct {
	started time.Time
	count   int
}

type LoginLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	maxEntries int
	entries   map[string]limitEntry
}

func NewLoginLimiter(limit int, window time.Duration, maxEntries int) *LoginLimiter {
	if limit < 1 { limit = 10 }
	if window <= 0 { window = 15 * time.Minute }
	if maxEntries < 1 { maxEntries = 10_000 }
	return &LoginLimiter{
		limit: limit,
		window: window,
		maxEntries: maxEntries,
		entries: make(map[string]limitEntry),
	}
}

// Allow applies a bounded fixed-window limit to the source-IP/username pair.
// It counts every attempt, not only failed attempts, and fails closed at capacity.
func (l *LoginLimiter) Allow(ip, username string) bool {
	return l.allowAt(ip, username, time.Now())
}

func (l *LoginLimiter) allowAt(ip, username string, now time.Time) bool {
	if l == nil { return false }
	ip = strings.TrimSpace(ip)
	if ip == "" { ip = "unknown" }
	username = strings.ToLower(strings.TrimSpace(username))
	if len(username) > 64 { username = "[invalid]" }
	key := ip + "\x00" + username

	l.mu.Lock()
	defer l.mu.Unlock()

	for candidate, entry := range l.entries {
		if !now.Before(entry.started.Add(l.window)) {
			delete(l.entries, candidate)
		}
	}
	entry, exists := l.entries[key]
	if !exists {
		if len(l.entries) >= l.maxEntries {
			return false
		}
		entry = limitEntry{started: now}
	}
	if now.Sub(entry.started) >= l.window {
		entry = limitEntry{started: now}
	}
	if entry.count >= l.limit {
		l.entries[key] = entry
		return false
	}
	entry.count++
	l.entries[key] = entry
	return true
}

func (l *LoginLimiter) Reset(ip, username string) {
	if l == nil { return }
	ip = strings.TrimSpace(ip)
	if ip == "" { ip = "unknown" }
	username = strings.ToLower(strings.TrimSpace(username))
	if len(username) > 64 { username = "[invalid]" }
	key := ip + "\x00" + username
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}
