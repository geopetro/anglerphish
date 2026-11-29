package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gophish/gophish/models"
)

func postSMTP(t *testing.T, ctx *testContext, s models.SMTP) *httptest.ResponseRecorder {
	body, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal smtp: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/smtp/", bytes.NewReader(body))
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", ctx.apiKey))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	ctx.apiServer.ServeHTTP(w, r)
	return w
}

// TestPostSMTPInvalidIsBadRequest verifies that creating a sending profile
// with invalid input is a 400 with the validation message, like updating one,
// rather than a 500.
func TestPostSMTPInvalidIsBadRequest(t *testing.T) {
	ctx := setupTest(t)
	cases := []struct {
		name string
		smtp models.SMTP
		want error
	}{
		{"display-name from address", models.SMTP{Name: "a", Host: "127.0.0.1:25", FromAddress: "IT <it@example.com>"}, models.ErrInvalidFromAddress},
		{"missing from address", models.SMTP{Name: "b", Host: "127.0.0.1:25"}, models.ErrFromAddressNotSpecified},
		{"missing host", models.SMTP{Name: "c", FromAddress: "it@example.com"}, models.ErrHostNotSpecified},
	}
	for _, tc := range cases {
		w := postSMTP(t, ctx, tc.smtp)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d: %s", tc.name, w.Code, w.Body.String())
		}
		resp := models.Response{}
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("%s: decode response: %v", tc.name, err)
		}
		if resp.Message != tc.want.Error() {
			t.Fatalf("%s: expected message %q, got %q", tc.name, tc.want.Error(), resp.Message)
		}
	}
}

func TestPostSMTPValidIsCreated(t *testing.T) {
	ctx := setupTest(t)
	w := postSMTP(t, ctx, models.SMTP{Name: "ok", Host: "127.0.0.1:25", FromAddress: "it@example.com"})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func createPasswordProfile(t *testing.T, tc *testContext, name string) models.SMTP {
	t.Helper()
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/smtp/", map[string]interface{}{
		"name": name, "host": "127.0.0.1:25", "from_address": "it@example.com",
		"username": "mailer", "password": "stored-password",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create profile: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "stored-password") {
		t.Fatalf("create response leaked the password: %s", w.Body.String())
	}
	s := models.SMTP{}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func storedPassword(t *testing.T, id int64) string {
	t.Helper()
	s, err := models.GetSMTP(id, defaultScope())
	if err != nil {
		t.Fatal(err)
	}
	return s.Password
}

func putPasswordProfile(t *testing.T, tc *testContext, id int64, username, password string) string {
	t.Helper()
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPut, fmt.Sprintf("/api/smtp/%d", id), map[string]interface{}{
		"id": id, "name": "edited", "host": "127.0.0.1:25", "from_address": "it@example.com",
		"username": username, "password": password,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update profile: %d %s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestSMTPPasswordNotReturnedByGet(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "no leak")
	for _, path := range []string{"/api/smtp/", fmt.Sprintf("/api/smtp/%d", s.Id)} {
		w := encryptionRequest(t, tc, tc.apiKey, http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, w.Code)
		}
		if strings.Contains(w.Body.String(), "stored-password") || strings.Contains(w.Body.String(), `"password"`) {
			t.Fatalf("GET %s leaked the password: %s", path, w.Body.String())
		}
	}
}

func TestSMTPPasswordKeptWhenLeftEmpty(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "keep")
	body := putPasswordProfile(t, tc, s.Id, "mailer", "")
	if strings.Contains(body, "stored-password") {
		t.Fatalf("update response leaked the password: %s", body)
	}
	if got := storedPassword(t, s.Id); got != "stored-password" {
		t.Fatalf("expected stored password kept, got %q", got)
	}
}

func TestSMTPPasswordReplacedWhenTyped(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "replace")
	putPasswordProfile(t, tc, s.Id, "mailer", "new-password")
	if got := storedPassword(t, s.Id); got != "new-password" {
		t.Fatalf("expected new password, got %q", got)
	}
}

func TestSMTPPasswordClearedWithUsername(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "clear")
	putPasswordProfile(t, tc, s.Id, "", "")
	if got := storedPassword(t, s.Id); got != "" {
		t.Fatalf("expected password cleared with username, got %q", got)
	}
}

func TestSMTPTestEmailUsesStoredPassword(t *testing.T) {
	tc, w := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "test send")
	r := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_email", map[string]interface{}{
		"email": "victim@example.com",
		"smtp": map[string]interface{}{
			"id": s.Id, "name": s.Name, "interface_type": models.InterfaceSMTP,
			"host": "127.0.0.1:25", "from_address": "it@example.com", "username": "mailer",
		},
	})
	assertDialed(t, r.Code, r.Body.String(), w)
	if w.smtp.Password != "stored-password" {
		t.Fatalf("expected stored password for test email, got %q", w.smtp.Password)
	}
}

func TestSMTPTestEmailWithoutIdDoesNotBorrowPassword(t *testing.T) {
	tc, w := setupDialerTest(t)
	s := createPasswordProfile(t, tc, "no borrow")
	r := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_email", map[string]interface{}{
		"email": "victim@example.com",
		"smtp": map[string]interface{}{
			"name": s.Name, "interface_type": models.InterfaceSMTP,
			"host": "127.0.0.1:25", "from_address": "it@example.com", "username": "mailer",
		},
	})
	assertDialed(t, r.Code, r.Body.String(), w)
	if w.smtp.Password != "" {
		t.Fatalf("an unsaved form borrowed a stored password: %q", w.smtp.Password)
	}
}
