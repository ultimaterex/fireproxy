package enroll

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

const DefaultTTL = 15 * time.Minute

// CodeStore holds at most one outstanding enroll code.
type CodeStore struct {
	mu      sync.Mutex
	current *ticket
}

type ticketState int

const (
	ticketUnused ticketState = iota
	ticketClaimed
	ticketUsed
)

type ticket struct {
	Code      string
	BaseURL   string
	ExpiresAt time.Time
	State     ticketState
}

// Mint creates a new code bound to baseURL; invalidates any prior unused code.
func (s *CodeStore) Mint(baseURL string, now time.Time, ttl time.Duration) (code string, expires time.Time, err error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", time.Time{}, fmt.Errorf("public base URL required")
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	code = hex.EncodeToString(b)
	expires = now.Add(ttl)
	s.mu.Lock()
	s.current = &ticket{Code: code, BaseURL: baseURL, ExpiresAt: expires, State: ticketUnused}
	s.mu.Unlock()
	return code, expires, nil
}

// Claim reserves a valid unused code for a two-phase enroll exchange.
// Call Commit on success or Release if downstream credential minting fails.
func (s *CodeStore) Claim(code string, now time.Time) (baseURL string, err error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", fmt.Errorf("code required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.current
	if t == nil || t.Code != code {
		return "", fmt.Errorf("invalid code")
	}
	switch t.State {
	case ticketUsed:
		return "", fmt.Errorf("code already used")
	case ticketClaimed:
		return "", fmt.Errorf("code already in use")
	}
	if !now.Before(t.ExpiresAt) {
		return "", fmt.Errorf("code expired")
	}
	t.State = ticketClaimed
	return t.BaseURL, nil
}

// Commit marks a previously claimed code as permanently used.
func (s *CodeStore) Commit(code string) {
	code = strings.TrimSpace(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.Code == code && s.current.State == ticketClaimed {
		s.current.State = ticketUsed
	}
}

// Release returns a previously claimed code to unused so a failed enroll can be retried.
func (s *CodeStore) Release(code string) {
	code = strings.TrimSpace(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.Code == code && s.current.State == ticketClaimed {
		s.current.State = ticketUnused
	}
}

// Exchange consumes a valid unused code in one step and returns its bound base URL.
func (s *CodeStore) Exchange(code string, now time.Time) (baseURL string, err error) {
	baseURL, err = s.Claim(code, now)
	if err != nil {
		return "", err
	}
	s.Commit(code)
	return baseURL, nil
}
