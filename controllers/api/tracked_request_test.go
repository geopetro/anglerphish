package api

import (
	"net/http"
	"testing"

	"github.com/gophish/gophish/models"
)

func TestTrackedRequestsNonAdminForbidden(t *testing.T) {
	tc := setupTest(t)
	user := createUnpriviledgedUser(t, models.RoleUser)
	cases := []struct{ method, path string }{
		{http.MethodGet, "/api/tracked_requests"},
		{http.MethodGet, "/api/tracked_requests/export"},
		{http.MethodDelete, "/api/tracked_requests"},
	}
	for _, c := range cases {
		w := encryptionRequest(t, tc, user.ApiKey, c.method, c.path, nil)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403, got %d", c.method, c.path, w.Code)
		}
	}
}

func TestTrackedRequestsAdminAllowed(t *testing.T) {
	tc := setupTest(t)
	for _, path := range []string{"/api/tracked_requests", "/api/tracked_requests/export"} {
		w := encryptionRequest(t, tc, tc.apiKey, http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d", path, w.Code)
		}
	}
}
