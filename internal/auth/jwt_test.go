package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/am-saksham/networkchat-v2/internal/auth"
)

func TestJWTGenerateAndValidate(t *testing.T) {
	mgr := auth.NewJWTManager("test-secret-key")
	pair, err := mgr.GenerateTokenPair("01JXUSER", "saksham")
	if err != nil {
		t.Fatalf("generate token pair: %v", err)
	}

	claims, err := mgr.ValidateAccessToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("validate access token: %v", err)
	}
	if claims.UserID != "01JXUSER" || claims.Username != "saksham" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Refresh token must not be accepted as access token
	if _, err := mgr.ValidateAccessToken(pair.RefreshToken); err == nil {
		t.Fatal("expected refresh token to be rejected as access token")
	}

	refClaims, err := mgr.ValidateRefreshToken(pair.RefreshToken)
	if err != nil {
		t.Fatalf("validate refresh token: %v", err)
	}
	if refClaims.UserID != "01JXUSER" {
		t.Fatalf("unexpected refresh user id: %s", refClaims.UserID)
	}
}

func TestAuthMiddleware(t *testing.T) {
	mgr := auth.NewJWTManager("test-secret-key")
	pair, err := mgr.GenerateTokenPair("01JXUSER", "saksham")
	if err != nil {
		t.Fatalf("generate token pair: %v", err)
	}

	protected := auth.Middleware(mgr)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.FromContext(r.Context())
		if !ok || claims.UserID != "01JXUSER" {
			t.Fatal("expected claims in context")
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Missing header -> 401
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Valid Bearer token -> 200
	req = httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
