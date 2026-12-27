package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSetSessionCookieSecureOutsideLocal(t *testing.T) {
	rec := httptest.NewRecorder()
	SetSessionCookie(rec, "token-value", time.Now().Add(time.Hour), false, "demo.example.com")
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if !c.HttpOnly {
		t.Fatal("cookie must be HttpOnly")
	}
	if !c.Secure {
		t.Fatal("hosted cookie must be Secure")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Fatal("cookie must use SameSite=Lax")
	}
	if c.Domain != "demo.example.com" {
		t.Fatalf("expected hosted cookie domain, got %q", c.Domain)
	}

	local := httptest.NewRecorder()
	SetSessionCookie(local, "token-value", time.Now().Add(time.Hour), true, "localhost")
	lc := local.Result().Cookies()[0]
	if lc.Secure {
		t.Fatal("local demo cookie must not require Secure")
	}
}
