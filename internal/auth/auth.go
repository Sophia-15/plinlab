package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	CookieName      = "plinlab_session"
	sessionDuration = 7 * 24 * time.Hour
	maxAttempts     = 5
	rateWindow      = 1 * time.Minute
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrRateLimited  = errors.New("too many login attempts, try again later")
)

type Manager struct {
	tokenHash    [32]byte
	signingKey   []byte
	secureCookie bool

	mu       sync.Mutex
	attempts map[string][]time.Time
	nowFunc  func() time.Time
}

func NewManager(token string, secureCookie bool) (*Manager, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("token must not be empty")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate session signing key: %w", err)
	}
	return &Manager{
		tokenHash:    sha256.Sum256([]byte(token)),
		signingKey:   key,
		secureCookie: secureCookie,
		attempts:     make(map[string][]time.Time),
		nowFunc:      time.Now,
	}, nil
}

// VerifyToken checks the provided token using constant-time comparison and
// enforces per-IP rate limiting on failed attempts.
func (m *Manager) VerifyToken(ip, candidate string) error {
	now := m.nowFunc()
	if m.isRateLimited(ip, now) {
		return ErrRateLimited
	}

	candHash := sha256.Sum256([]byte(candidate))
	if subtle.ConstantTimeCompare(m.tokenHash[:], candHash[:]) != 1 {
		m.recordFailure(ip, now)
		return ErrInvalidToken
	}

	m.clearFailures(ip)
	return nil
}

func (m *Manager) isRateLimited(ip string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	cutoff := now.Add(-rateWindow)
	recent := pruneTimes(m.attempts[ip], cutoff)
	if len(recent) == 0 {
		delete(m.attempts, ip)
		return false
	}
	m.attempts[ip] = recent
	return len(recent) >= maxAttempts
}

func (m *Manager) recordFailure(ip string, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cutoff := now.Add(-rateWindow)
	recent := pruneTimes(m.attempts[ip], cutoff)
	m.attempts[ip] = append(recent, now)

	// Periodic cleanup to keep memory bounded on long-running instances.
	if len(m.attempts) > 1024 {
		for k, v := range m.attempts {
			p := pruneTimes(v, cutoff)
			if len(p) == 0 {
				delete(m.attempts, k)
			} else {
				m.attempts[k] = p
			}
		}
	}
}

func (m *Manager) clearFailures(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.attempts, ip)
}

func pruneTimes(ts []time.Time, cutoff time.Time) []time.Time {
	if len(ts) == 0 {
		return nil
	}
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

// SetSessionCookie writes a signed HttpOnly SameSite=Strict session cookie.
func (m *Manager) SetSessionCookie(w http.ResponseWriter) {
	exp := m.nowFunc().Add(sessionDuration).Unix()
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	payload := fmt.Sprintf("%d.%s", exp, base64.RawURLEncoding.EncodeToString(nonce))
	sig := m.sign(payload)
	value := payload + "." + base64.RawURLEncoding.EncodeToString(sig)

	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionDuration.Seconds()),
	})
}

// ClearSessionCookie expires the session cookie immediately.
func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// IsAuthenticated validates the signed session cookie on the request.
func (m *Manager) IsAuthenticated(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 {
		return false
	}

	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || m.nowFunc().Unix() > exp {
		return false
	}

	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	payload := parts[0] + "." + parts[1]
	wantSig := m.sign(payload)
	return hmac.Equal(gotSig, wantSig)
}

func (m *Manager) sign(payload string) []byte {
	mac := hmac.New(sha256.New, m.signingKey)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

// ClientIP extracts the remote IP address (without port) from a request.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
