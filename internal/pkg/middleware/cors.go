package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

const (
	corsAllowMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	corsAllowHeaders = "Content-Type, X-CSRF-Token"
	corsMaxAge       = "600"

	mcpAllowMethods  = "POST, OPTIONS"
	mcpAllowHeaders  = "Authorization, Content-Type, Accept, Mcp-Protocol-Version"
	mcpExposeHeaders = "WWW-Authenticate"
)

var ErrNoOrigins = errors.New("no valid CORS origins")

func ParseOrigins(rawOrigins string) []string {
	origins := make([]string, 0, 2)

	for _, origin := range strings.Split(rawOrigins, ",") {
		origin = strings.TrimSpace(origin)
		origin = strings.TrimSuffix(origin, "/")

		if origin != "" {
			origins = append(origins, origin)
		}
	}

	return origins
}

func NewCORS(rawOrigins string) (func(http.Handler) http.Handler, error) {
	origins := ParseOrigins(rawOrigins)
	if len(origins) == 0 {
		return nil, ErrNoOrigins
	}

	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}

	slog.Info("CORS configured", "allowed_origins", origins)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			w.Header().Add("Vary", "Origin")

			if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				w.Header().Set("Access-Control-Allow-Methods", corsAllowMethods)
				allowHeaders := corsAllowHeaders

				if r.URL.Path == "/api/shared-note/copy" ||
					r.URL.Path == "/api/public/shared-note" ||
					strings.HasPrefix(r.URL.Path, "/api/public/shared-note/attachments/") {
					allowHeaders += ", Authorization"
				}

				w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
				w.Header().Set("Access-Control-Max-Age", corsMaxAge)
				w.WriteHeader(http.StatusNoContent)

				return
			}

			next.ServeHTTP(w, r)
		})
	}, nil
}

func MCPCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Expose-Headers", mcpExposeHeaders)
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Set("Access-Control-Allow-Methods", mcpAllowMethods)
			w.Header().Set("Access-Control-Allow-Headers", mcpAllowHeaders)
			w.Header().Set("Access-Control-Max-Age", corsMaxAge)
			w.WriteHeader(http.StatusNoContent)

			return
		}

		next.ServeHTTP(w, r)
	})
}

func SkipPrefix(prefix string, mw func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		wrapped := mw(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}

			wrapped.ServeHTTP(w, r)
		})
	}
}
