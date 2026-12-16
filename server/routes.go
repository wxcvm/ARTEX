package server

import (
	"net/http"

	"github.com/Autumn-27/artex/server/perm"
)

// apiMux is the /api/ mux plus the permission recorded for each pattern.
// Routes are added with Server.handle. requirePerm applies the recorded
// permission and denies a pattern that has none, so a route added with a
// plain HandleFunc call answers 403 instead of being served.
type apiMux struct {
	*http.ServeMux
	perms map[string]perm.Perm
}

func newAPIMux() *apiMux {
	return &apiMux{ServeMux: http.NewServeMux(), perms: map[string]perm.Perm{}}
}

// handle registers h for pattern and records the permission it needs.
func (s *Server) handle(mux *apiMux, pattern string, p perm.Perm, h http.HandlerFunc) {
	if p == 0 {
		panic("server: route " + pattern + " registered without a permission")
	}
	mux.perms[pattern] = p
	mux.HandleFunc(pattern, h)
}

// handleAuth registers an authenticated API route. Plugin-style route files use
// it so every registration goes through the permission table instead of a raw
// mux call, which would bypass requirePerm.
func (s *Server) handleAuth(mux *apiMux, pattern string, h http.HandlerFunc) {
	s.handle(mux, pattern, perm.Authenticated, h)
}

// requirePerm runs after requireAuth and applies the permission recorded for
// the pattern that would serve the request:
//   - no recorded permission: 403, so a route added with a plain HandleFunc
//     call is denied instead of served;
//   - perm.Authenticated: needs the principal requireAuth resolved. The
//     session is not checked a second time: a second store read could fail
//     after the first passed. requireAuth exempts paths by prefix
//     (/api/auth/...), and a wildcard pattern such as "GET /api/{kind}/items"
//     also matches /api/auth/items; such a request has no principal yet, so
//     it is resolved here, with the same 401 and 503 answers.
//
// Requests that match no pattern (404, 405) go to the mux unchanged.
func (s *Server) requirePerm(mux *apiMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			switch p := mux.perms[pattern]; {
			case p == perm.Authenticated && s.bridgeRouteAllowed(r):
				// requireAuth already proved this exact method/path carries the
				// bridge token for that route. Let the alternate credential
				// through only for an authenticated route, so a bridge token can
				// never widen access or bypass a stricter permission.
			case p == perm.Public:
				// public: no principal required.
			case p == perm.Authenticated:
				if _, ok := requestPrincipal(r); !ok {
					pr, err := s.authenticate(r)
					if err != nil {
						writeAuthError(w, err)
						return
					}
					r = withPrincipal(r, pr)
				}
			default:
				writeErr(w, 403, "Forbidden")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
