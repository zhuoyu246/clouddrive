// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtectedRouteRequiresToken(t *testing.T) {
	router := (API{Secret: []byte("test-secret")}).Router()
	for _, token := range []string{"", "Bearer invalid"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/files/example", nil)
		req.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", w.Code)
		}
	}
}
