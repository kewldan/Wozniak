package api

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/kewldan/Wozniak/internal/apigen"
)

const bearerScheme = "Bearer"

func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			w.Header().Set("WWW-Authenticate", bearerScheme)
			writeProblem(w, http.StatusUnauthorized, newProblem("Unauthorized", http.StatusUnauthorized, apigen.ErrorCodeUnauthorized, "missing bearer token"))
			return
		}

		if subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
			writeProblem(w, http.StatusForbidden, newProblem("Forbidden", http.StatusForbidden, apigen.ErrorCodeForbidden, "wrong sender token"))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, bearerScheme) {
		return "", false
	}

	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}

	return token, true
}