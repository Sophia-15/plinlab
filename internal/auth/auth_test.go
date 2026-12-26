package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifyTokenAndRateLimit(t *testing.T) {
	mgr, err := NewManager("super-secret-token", false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr.nowFunc = func() time.Time { return now }

	if err := mgr.VerifyToken("192.168.1.10", "super-secret-token"); err != nil {
		t.Fatalf("expected valid token, got %v", err)
	}

	for i := 0; i < maxAttempts; i++ {
		if err := mgr.VerifyToken("192.168.1.10", "wrong"); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("attempt %d: expected ErrInvalidToken, got %v", i, err)
		}
	}

	// Next attempt should be rate-limited even with the right token.
	if err := mgr.VerifyToken("192.168.1.10", "super-secret-token"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}

	// Another IP is unaffected.
	if err := mgr.VerifyToken("192.168.1.11", "super-secret-token"); err != nil {
		t.Fatalf("expected other IP to succeed, got %v", err)
	}

	// After rateWindow passes, the original IP can log in again.
	now = now.Add(rateWindow + time.Second)
	if err := mgr.VerifyToken("192.168.1.10", "super-secret-token"); err != nil {
		t.Fatalf("expected rate limit to expire, got %v", err)
	}
}

func TestSessionCookieRoundTrip(t *testing.T) {
	mgr, err := NewManager("token123", false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	rec := httptest.NewRecorder()
	mgr.SetSessionCookie(rec)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected HttpOnly SameSite=Strict cookie, got HttpOnly=%v SameSite=%v", c.HttpOnly, c.SameSite)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	req.AddCookie(c)
	if !mgr.IsAuthenticated(req) {
		t.Fatal("expected request with valid cookie to be authenticated")
	}

	// Tampered cookie must fail.
	tampered := *c
	tampered.Value += "x"
	reqBad := httptest.NewRequest(http.MethodGet, "/api/apps", nil)
	reqBad.AddCookie(&tampered)
	if mgr.IsAuthenticated(reqBad) {
		t.Fatal("expected tampered cookie to be rejected")
	}
}
