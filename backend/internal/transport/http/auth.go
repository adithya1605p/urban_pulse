package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/contracts/httpdto"
)

const (
	// ProductionSessionCookie keeps the agreed v1 protocol literal.
	ProductionSessionCookie = "__Host-env_session"
	// LocalSessionCookie is deliberately distinct so a local plain-HTTP
	// cookie can never be mistaken for the production one.
	LocalSessionCookie = "env_session_local"

	csrfHeader        = "X-CSRF-Token"
	maxLoginBodyBytes = 4 * 1024
)

// AuthOptions enables the session routes. A nil *AuthOptions leaves them
// answering 503 so public behavior is unchanged when auth is not configured.
type AuthOptions struct {
	Service *auth.Service
	// AllowedOrigin is the exact browser origin (scheme://host[:port]) that
	// may call login and mutation routes.
	AllowedOrigin string
	CookieName    string
	// SecureCookie must be true outside local plain-HTTP development.
	SecureCookie bool
	// TrustedProxies lists edge addresses whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
}

// Validate refuses insecure combinations: the __Host- prefix requires
// Secure, and an HTTPS origin requires a Secure cookie.
func (o *AuthOptions) Validate() error {
	if o.Service == nil || o.AllowedOrigin == "" || o.CookieName == "" {
		return errors.New("incomplete auth options")
	}
	if strings.HasPrefix(o.CookieName, "__Host-") && !o.SecureCookie {
		return errors.New("__Host- session cookie requires Secure")
	}
	if strings.HasPrefix(o.AllowedOrigin, "https://") && !o.SecureCookie {
		return errors.New("HTTPS origin requires a Secure session cookie")
	}
	return nil
}

type actorKey struct{}

// ActorFrom returns the authenticated actor attached by requireSession.
func ActorFrom(ctx context.Context) (auth.Actor, bool) {
	actor, ok := ctx.Value(actorKey{}).(auth.Actor)
	return actor, ok
}

type authHandlers struct {
	opts *AuthOptions
}

func registerAuthRoutes(mux *http.ServeMux, opts *AuthOptions) {
	if opts == nil {
		unavailable := func(w http.ResponseWriter, r *http.Request) {
			writeError(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Sign-in is unavailable")
		}
		mux.HandleFunc("POST /api/v1/auth/login", unavailable)
		mux.HandleFunc("GET /api/v1/auth/me", unavailable)
		mux.HandleFunc("POST /api/v1/auth/logout", unavailable)
		return
	}
	h := authHandlers{opts: opts}
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.Handle("GET /api/v1/auth/me", h.requireSession(http.HandlerFunc(h.me)))
	mux.Handle("POST /api/v1/auth/logout", h.requireMutation(http.HandlerFunc(h.logout)))
}

func (h authHandlers) login(w http.ResponseWriter, r *http.Request) {
	// Login also checks Origin, which prevents login CSRF.
	if !h.sameOrigin(r) {
		writeError(w, r, http.StatusForbidden, "ORIGIN_REJECTED", "Request origin is not allowed")
		return
	}
	if !isJSON(r) {
		writeError(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
		return
	}
	var body httpdto.LoginRequest
	if err := decodeStrict(http.MaxBytesReader(w, r.Body, maxLoginBodyBytes), &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "Request body must be a JSON object with username and password")
		return
	}
	if body.Username == "" || body.Password == "" {
		response := ErrorResponse{Code: "INVALID_REQUEST", Message: "Username and password are required", RequestID: RequestID(r),
			FieldErrors: map[string]string{}}
		if body.Username == "" {
			response.FieldErrors["username"] = "Username is required"
		}
		if body.Password == "" {
			response.FieldErrors["password"] = "Password is required"
		}
		writeJSON(w, http.StatusBadRequest, response)
		return
	}
	previous := ""
	if cookie, err := r.Cookie(h.opts.CookieName); err == nil {
		previous = cookie.Value
	}
	result, err := h.opts.Service.Login(r.Context(), auth.LoginRequest{
		Username: body.Username, Password: body.Password, PreviousToken: previous,
		ClientAddress: clientAddress(r, h.opts.TrustedProxies),
	})
	if err != nil {
		var limited *auth.RateLimitError
		switch {
		case errors.As(err, &limited):
			w.Header().Set("Retry-After", strconv.Itoa(limited.RetryAfterSeconds()))
			writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many sign-in attempts; try again later")
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid username or password")
		default:
			writeError(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Sign-in is unavailable")
		}
		return
	}
	h.setSessionCookie(w, result.Token, result.Actor.ExpiresAt)
	writeJSON(w, http.StatusOK, sessionUser(result.Actor))
}

func (h authHandlers) me(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFrom(r.Context())
	writeJSON(w, http.StatusOK, sessionUser(actor))
}

func (h authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFrom(r.Context())
	if err := h.opts.Service.Logout(r.Context(), actor); err != nil {
		writeError(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Sign-out could not be completed")
		return
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// requireSession authenticates the cookie and attaches the actor. Every
// private route goes through it; role and resource scope are checked by the
// route and its service, never trusted from the client.
func (h authHandlers) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(h.opts.CookieName)
		if err != nil {
			writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign-in required")
			return
		}
		actor, err := h.opts.Service.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, auth.ErrUnauthenticated) {
				h.clearSessionCookie(w)
				writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign-in required")
				return
			}
			writeError(w, r, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Session could not be verified")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actor)))
	})
}

// requireMutation adds the exact-Origin and X-CSRF-Token checks that every
// state-changing private route needs. SameSite is defense in depth only.
func (h authHandlers) requireMutation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.sameOrigin(r) {
			writeError(w, r, http.StatusForbidden, "ORIGIN_REJECTED", "Request origin is not allowed")
			return
		}
		h.requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, _ := ActorFrom(r.Context())
			if !auth.ValidCSRF(actor, r.Header.Get(csrfHeader)) {
				writeError(w, r, http.StatusForbidden, "CSRF_REJECTED", "Missing or invalid CSRF token")
				return
			}
			next.ServeHTTP(w, r)
		})).ServeHTTP(w, r)
	})
}

func (h authHandlers) sameOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 1 && origins[0] == h.opts.AllowedOrigin
}

func (h authHandlers) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	maxAge := int(math.Ceil(time.Until(expiresAt).Seconds()))
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name: h.opts.CookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: h.opts.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (h authHandlers) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: h.opts.CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.opts.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func sessionUser(actor auth.Actor) httpdto.SessionUser {
	user := httpdto.SessionUser{ID: actor.UserID, Username: actor.Username, Role: string(actor.Role), CSRFToken: actor.CSRFToken}
	if actor.AssignedWardID != "" {
		ward := actor.AssignedWardID
		user.AssignedWardID = &ward
	}
	return user
}

func isJSON(r *http.Request) bool {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return false
	}
	charset, ok := params["charset"]
	return !ok || strings.EqualFold(charset, "utf-8")
}

// decodeStrict accepts exactly one JSON object with no unknown fields.
func decodeStrict(body io.Reader, target any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after JSON object")
	}
	return nil
}

// clientAddress returns the caller address for rate limiting. Forwarded
// headers are believed only when the direct peer is a trusted edge; the
// right-most untrusted X-Forwarded-For entry is the client.
func clientAddress(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	peer = peer.Unmap()
	if !isTrusted(peer, trusted) {
		return peer.String()
	}
	var hops []string
	for _, header := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(header, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return peer.String()
		}
		addr = addr.Unmap()
		if !isTrusted(addr, trusted) {
			return addr.String()
		}
	}
	return peer.String()
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
