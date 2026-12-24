package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/contracts/httpdto"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/health"
)

const (
	testOrigin   = "https://urbanpulse.example"
	testPassword = "correct horse battery staple"
)

var fastParams = auth.Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

type authFixture struct {
	router http.Handler
	store  *memory.AuthStore
}

func newAuthFixture(t *testing.T) authFixture {
	t.Helper()
	store := memory.NewAuthStore()
	cfg := auth.DefaultConfig()
	cfg.Params = fastParams
	cfg.AccountFailureLimit = 2
	service, err := auth.NewService(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword(testPassword, fastParams)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, user := range []domain.User{
		{ID: "usr_admin", Username: "admin.user", PasswordHash: hash, Role: domain.RoleAdmin, Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "usr_op", Username: "ward.op", PasswordHash: hash, Role: domain.RoleWardOperator, AssignedWardID: "GHMC-WARD-101", Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.CreateUser(context.Background(), user); err != nil {
			t.Fatal(err)
		}
	}
	opts := &AuthOptions{Service: service, AllowedOrigin: testOrigin, CookieName: ProductionSessionCookie, SecureCookie: true}
	if err := opts.Validate(); err != nil {
		t.Fatal(err)
	}
	return authFixture{router: NewRouterWithOptions(testLogger(), health.NewService(nil), Options{Auth: opts}), store: store}
}

type requestOption func(*http.Request)

func withOrigin(origin string) requestOption {
	return func(r *http.Request) { r.Header.Set("Origin", origin) }
}

func withCookie(cookie *http.Cookie) requestOption {
	return func(r *http.Request) { r.AddCookie(cookie) }
}

func withCSRF(token string) requestOption {
	return func(r *http.Request) { r.Header.Set("X-CSRF-Token", token) }
}

func withContentType(value string) requestOption {
	return func(r *http.Request) { r.Header.Set("Content-Type", value) }
}

func (f authFixture) do(method, path, body string, options ...requestOption) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, option := range options {
		option(request)
	}
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, request)
	return recorder
}

func (f authFixture) login(t *testing.T, username string) (*http.Cookie, httpdto.SessionUser) {
	t.Helper()
	response := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"`+username+`","password":"`+testPassword+`"}`,
		withOrigin(testOrigin), withContentType("application/json"))
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login must set exactly one cookie, got %v", cookies)
	}
	var user httpdto.SessionUser
	if err := json.Unmarshal(response.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	return cookies[0], user
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) ErrorResponse {
	t.Helper()
	var body ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %s", recorder.Body.String())
	}
	if body.RequestID == "" {
		t.Fatal("error responses must carry requestId")
	}
	return body
}

func TestAuthRoutesUnavailableWithoutAuth(t *testing.T) {
	router := NewRouter(testLogger(), health.NewService(nil))
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/auth/login"}, {http.MethodGet, "/api/v1/auth/me"}, {http.MethodPost, "/api/v1/auth/logout"},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(route.method, route.path, nil))
		if recorder.Code != http.StatusServiceUnavailable || decodeError(t, recorder).Code != "AUTH_UNAVAILABLE" {
			t.Fatalf("%s %s = %d %s", route.method, route.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestLoginSetsHardenedSessionCookie(t *testing.T) {
	f := newAuthFixture(t)
	response := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"Ward.Op","password":"`+testPassword+`"}`,
		withOrigin(testOrigin), withContentType("application/json; charset=utf-8"))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	header := response.Header().Get("Set-Cookie")
	for _, want := range []string{ProductionSessionCookie + "=", "Path=/", "HttpOnly", "Secure", "SameSite=Lax", "Max-Age=28800"} {
		if !strings.Contains(header, want) {
			t.Fatalf("Set-Cookie %q missing %q", header, want)
		}
	}
	if strings.Contains(strings.ToLower(header), "domain=") {
		t.Fatalf("session cookie must be host-only: %q", header)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("auth responses must be no-store")
	}
	body := response.Body.String()
	if strings.Contains(body, "argon2") || strings.Contains(body, testPassword) {
		t.Fatalf("login response leaks secrets: %s", body)
	}
	var user httpdto.SessionUser
	if err := json.Unmarshal(response.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	if user.ID != "usr_op" || user.Username != "ward.op" || user.Role != "WARD_OPERATOR" ||
		user.AssignedWardID == nil || *user.AssignedWardID != "GHMC-WARD-101" || user.CSRFToken == "" {
		t.Fatalf("unexpected SessionUser %+v", user)
	}
}

func TestAdminSessionUserHasNullWard(t *testing.T) {
	f := newAuthFixture(t)
	cookie, _ := f.login(t, "admin.user")
	response := f.do(http.MethodGet, "/api/v1/auth/me", "", withCookie(cookie))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"assignedWardId":null`) {
		t.Fatalf("me = %d %s", response.Code, response.Body.String())
	}
}

func TestLoginRejectsUnsafeRequests(t *testing.T) {
	f := newAuthFixture(t)
	valid := `{"username":"admin.user","password":"` + testPassword + `"}`
	cases := []struct {
		name    string
		body    string
		options []requestOption
		status  int
		code    string
	}{
		{"missing origin", valid, []requestOption{withContentType("application/json")}, http.StatusForbidden, "ORIGIN_REJECTED"},
		{"foreign origin", valid, []requestOption{withOrigin("https://evil.example"), withContentType("application/json")}, http.StatusForbidden, "ORIGIN_REJECTED"},
		{"form body", "username=admin.user", []requestOption{withOrigin(testOrigin), withContentType("application/x-www-form-urlencoded")}, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE"},
		{"unknown field", `{"username":"admin.user","password":"x","role":"ADMIN"}`, []requestOption{withOrigin(testOrigin), withContentType("application/json")}, http.StatusBadRequest, "INVALID_REQUEST"},
		{"two objects", valid + valid, []requestOption{withOrigin(testOrigin), withContentType("application/json")}, http.StatusBadRequest, "INVALID_REQUEST"},
		{"array", `[]`, []requestOption{withOrigin(testOrigin), withContentType("application/json")}, http.StatusBadRequest, "INVALID_REQUEST"},
		{"oversized", `{"username":"` + strings.Repeat("a", 5000) + `","password":"x"}`, []requestOption{withOrigin(testOrigin), withContentType("application/json")}, http.StatusBadRequest, "INVALID_REQUEST"},
	}
	for _, tc := range cases {
		response := f.do(http.MethodPost, "/api/v1/auth/login", tc.body, tc.options...)
		if response.Code != tc.status || decodeError(t, response).Code != tc.code {
			t.Fatalf("%s: %d %s", tc.name, response.Code, response.Body.String())
		}
		if response.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%s: rejected login must not set a cookie", tc.name)
		}
	}

	empty := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"","password":""}`, withOrigin(testOrigin), withContentType("application/json"))
	body := decodeError(t, empty)
	if empty.Code != http.StatusBadRequest || body.FieldErrors["username"] == "" || body.FieldErrors["password"] == "" {
		t.Fatalf("empty credentials = %d %+v", empty.Code, body)
	}
}

func TestLoginFailureIsGenericThenRateLimited(t *testing.T) {
	f := newAuthFixture(t)
	unknown := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"nobody.here","password":"wrong password value"}`,
		withOrigin(testOrigin), withContentType("application/json"))
	wrong := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin.user","password":"wrong password value"}`,
		withOrigin(testOrigin), withContentType("application/json"))
	unknownBody, wrongBody := decodeError(t, unknown), decodeError(t, wrong)
	if unknown.Code != http.StatusUnauthorized || wrong.Code != http.StatusUnauthorized ||
		unknownBody.Code != wrongBody.Code || unknownBody.Message != wrongBody.Message {
		t.Fatalf("login failures must be indistinguishable: %+v vs %+v", unknownBody, wrongBody)
	}
	_ = f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin.user","password":"wrong password value"}`,
		withOrigin(testOrigin), withContentType("application/json"))
	limited := f.do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin.user","password":"`+testPassword+`"}`,
		withOrigin(testOrigin), withContentType("application/json"))
	if limited.Code != http.StatusTooManyRequests || decodeError(t, limited).Code != "RATE_LIMITED" {
		t.Fatalf("expected 429, got %d %s", limited.Code, limited.Body.String())
	}
	if retry := limited.Header().Get("Retry-After"); retry == "" || retry == "0" {
		t.Fatalf("429 must carry Retry-After, got %q", retry)
	}
}

func TestMeAndLogoutLifecycle(t *testing.T) {
	f := newAuthFixture(t)
	if response := f.do(http.MethodGet, "/api/v1/auth/me", ""); response.Code != http.StatusUnauthorized || decodeError(t, response).Code != "UNAUTHENTICATED" {
		t.Fatalf("anonymous me = %d %s", response.Code, response.Body.String())
	}
	forged := &http.Cookie{Name: ProductionSessionCookie, Value: strings.Repeat("A", 43)}
	if response := f.do(http.MethodGet, "/api/v1/auth/me", "", withCookie(forged)); response.Code != http.StatusUnauthorized {
		t.Fatalf("forged cookie me = %d", response.Code)
	}

	cookie, user := f.login(t, "admin.user")
	me := f.do(http.MethodGet, "/api/v1/auth/me", "", withCookie(cookie))
	var current httpdto.SessionUser
	if err := json.Unmarshal(me.Body.Bytes(), &current); err != nil || me.Code != http.StatusOK || current.CSRFToken != user.CSRFToken {
		t.Fatalf("me = %d %s", me.Code, me.Body.String())
	}

	rejections := []struct {
		name    string
		options []requestOption
		status  int
		code    string
	}{
		{"no origin", []requestOption{withCookie(cookie), withCSRF(user.CSRFToken)}, http.StatusForbidden, "ORIGIN_REJECTED"},
		{"no csrf", []requestOption{withCookie(cookie), withOrigin(testOrigin)}, http.StatusForbidden, "CSRF_REJECTED"},
		{"wrong csrf", []requestOption{withCookie(cookie), withOrigin(testOrigin), withCSRF(strings.Repeat("B", 43))}, http.StatusForbidden, "CSRF_REJECTED"},
		{"no session", []requestOption{withOrigin(testOrigin), withCSRF(user.CSRFToken)}, http.StatusUnauthorized, "UNAUTHENTICATED"},
	}
	for _, tc := range rejections {
		response := f.do(http.MethodPost, "/api/v1/auth/logout", "", tc.options...)
		if response.Code != tc.status || decodeError(t, response).Code != tc.code {
			t.Fatalf("%s: %d %s", tc.name, response.Code, response.Body.String())
		}
	}

	logout := f.do(http.MethodPost, "/api/v1/auth/logout", "", withCookie(cookie), withOrigin(testOrigin), withCSRF(user.CSRFToken))
	if logout.Code != http.StatusNoContent || logout.Body.Len() != 0 {
		t.Fatalf("logout = %d %s", logout.Code, logout.Body.String())
	}
	if cleared := logout.Header().Get("Set-Cookie"); !strings.Contains(cleared, "Max-Age=0") || !strings.HasPrefix(cleared, ProductionSessionCookie+"=;") {
		t.Fatalf("logout must clear the cookie, got %q", cleared)
	}
	if response := f.do(http.MethodGet, "/api/v1/auth/me", "", withCookie(cookie)); response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session me = %d", response.Code)
	}
}

func TestAuthOptionsValidate(t *testing.T) {
	service, err := auth.NewService(memory.NewAuthStore(), func() auth.Config {
		cfg := auth.DefaultConfig()
		cfg.Params = fastParams
		return cfg
	}())
	if err != nil {
		t.Fatal(err)
	}
	cases := []AuthOptions{
		{Service: service, AllowedOrigin: testOrigin, CookieName: ProductionSessionCookie, SecureCookie: false},
		{Service: service, AllowedOrigin: testOrigin, CookieName: LocalSessionCookie, SecureCookie: false},
		{Service: nil, AllowedOrigin: testOrigin, CookieName: ProductionSessionCookie, SecureCookie: true},
	}
	for i, opts := range cases {
		if err := opts.Validate(); err == nil {
			t.Fatalf("case %d must be rejected", i)
		}
	}
	local := AuthOptions{Service: service, AllowedOrigin: "http://localhost:5173", CookieName: LocalSessionCookie}
	if err := local.Validate(); err != nil {
		t.Fatalf("local plain-HTTP cookie must be allowed: %v", err)
	}
}

func TestClientAddress(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		remote string
		xff    []string
		want   string
	}{
		{"203.0.113.5:4000", []string{"198.51.100.1"}, "203.0.113.5"},
		{"10.0.0.2:4000", []string{"198.51.100.1, 203.0.113.9"}, "203.0.113.9"},
		{"10.0.0.2:4000", []string{"198.51.100.1", "203.0.113.9, 10.0.0.3"}, "203.0.113.9"},
		{"10.0.0.2:4000", nil, "10.0.0.2"},
		{"10.0.0.2:4000", []string{"not-an-ip"}, "10.0.0.2"},
		{"[::ffff:203.0.113.5]:4000", nil, "203.0.113.5"},
	}
	for _, tc := range cases {
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		request.RemoteAddr = tc.remote
		for _, value := range tc.xff {
			request.Header.Add("X-Forwarded-For", value)
		}
		if got := clientAddress(request, trusted); got != tc.want {
			t.Fatalf("clientAddress(%s, %v) = %q, want %q", tc.remote, tc.xff, got, tc.want)
		}
	}
}
