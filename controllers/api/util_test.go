package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gophish/gophish/models"
)

func createTestSendTemplate(t *testing.T, sc models.Scope, subject string) models.Template {
	t.Helper()
	tmpl := models.Template{Name: "Invoice " + subject, Subject: subject, Text: "hello", UserId: sc.UserId, TeamId: sc.TeamId}
	if err := models.PostTemplate(&tmpl); err != nil {
		t.Fatal(err)
	}
	if err := models.SetNameUnchecked("templates", tmpl.Id, "Invoice"); err != nil {
		t.Fatal(err)
	}
	tmpl.Name = "Invoice"
	return tmpl
}

func createTestSendSMTP(t *testing.T, tc *testContext) models.SMTP {
	t.Helper()
	body := map[string]interface{}{"name": "plain smtp", "host": "localhost:25", "from_address": "sender@example.com"}
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/smtp/", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	s := models.SMTP{}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func sendTestEmailBody(t *testing.T, tc *testContext, body map[string]interface{}) *struct {
	Code    int
	Message string
} {
	t.Helper()
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_email", body)
	r := models.Response{}
	_ = json.Unmarshal(w.Body.Bytes(), &r)
	return &struct {
		Code    int
		Message string
	}{w.Code, r.Message}
}

func TestSendTestEmailUsesTemplateId(t *testing.T) {
	tc, w := setupDialerTest(t)
	createTestSendTemplate(t, tc.scope, "first")
	second := createTestSendTemplate(t, tc.scope, "second")
	smtp := createTestSendSMTP(t, tc)
	res := sendTestEmailBody(t, tc, map[string]interface{}{
		"email": "victim@example.com", "template": map[string]interface{}{"id": second.Id}, "smtp": map[string]interface{}{"id": smtp.Id},
	})
	if res.Code != http.StatusOK || !w.called {
		t.Fatalf("expected 200 and a send, got %d %s", res.Code, res.Message)
	}
	if w.req.TemplateId != second.Id {
		t.Fatalf("expected template %d, got %d", second.Id, w.req.TemplateId)
	}
}

func TestSendTestEmailTemplateByUniqueName(t *testing.T) {
	tc, w := setupDialerTest(t)
	only := createTestSendTemplate(t, tc.scope, "first")
	smtp := createTestSendSMTP(t, tc)
	res := sendTestEmailBody(t, tc, map[string]interface{}{
		"email": "victim@example.com", "template": map[string]interface{}{"name": "Invoice"}, "smtp": map[string]interface{}{"id": smtp.Id},
	})
	if res.Code != http.StatusOK || !w.called || w.req.TemplateId != only.Id {
		t.Fatalf("expected send with template %d, got %d %q", only.Id, res.Code, res.Message)
	}
}

func TestSendTestEmailAmbiguousTemplateNameRefused(t *testing.T) {
	tc, w := setupDialerTest(t)
	createTestSendTemplate(t, tc.scope, "first")
	createTestSendTemplate(t, tc.scope, "second")
	smtp := createTestSendSMTP(t, tc)
	res := sendTestEmailBody(t, tc, map[string]interface{}{
		"email": "victim@example.com", "template": map[string]interface{}{"name": "Invoice"}, "smtp": map[string]interface{}{"id": smtp.Id},
	})
	if res.Code != http.StatusBadRequest || res.Message != models.ErrAmbiguousName.Error() || w.called {
		t.Fatalf("expected refusal, got %d %q (called %v)", res.Code, res.Message, w.called)
	}
}

func TestSendTestEmailOtherTeamsTemplateRefused(t *testing.T) {
	tc, w := setupDialerTest(t)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	other := createTestSendTemplate(t, models.Scope{TeamId: b.Id, UserId: 2}, "theirs")
	smtp := createTestSendSMTP(t, tc)
	res := sendTestEmailBody(t, tc, map[string]interface{}{
		"email": "victim@example.com", "template": map[string]interface{}{"id": other.Id}, "smtp": map[string]interface{}{"id": smtp.Id},
	})
	if res.Code != http.StatusBadRequest || w.called {
		t.Fatalf("expected refusal, got %d %q (called %v)", res.Code, res.Message, w.called)
	}
}

func TestSendTestEmailSMTPById(t *testing.T) {
	tc, w := setupDialerTest(t)
	smtp := createTestSendSMTP(t, tc)
	res := sendTestEmailBody(t, tc, map[string]interface{}{
		"email": "victim@example.com", "smtp": map[string]interface{}{"id": smtp.Id},
	})
	if res.Code != http.StatusOK || !w.called || w.smtp.Id != smtp.Id {
		t.Fatalf("expected send with smtp %d, got %d %q (smtp %d)", smtp.Id, res.Code, res.Message, w.smtp.Id)
	}
}

func TestSendTestSMSAmbiguousTemplateNameRefused(t *testing.T) {
	tc := setupTest(t)
	resetEncryptionForTest(t)
	w := &smsCaptureWorker{}
	tc.apiServer = NewServer(WithWorker(w))
	s := createTwilioProfile(t, tc)
	tmpl := models.SMSTemplate{Name: "Parcel", Text: "hi", UserId: 1, TeamId: tc.scope.TeamId}
	if err := models.PostSMSTemplate(&tmpl); err != nil {
		t.Fatal(err)
	}
	dup := models.SMSTemplate{Name: "Parcel again", Text: "hi again", UserId: 1, TeamId: tc.scope.TeamId}
	if err := models.PostSMSTemplate(&dup); err != nil {
		t.Fatal(err)
	}
	if err := models.SetNameUnchecked("sms_templates", dup.Id, "Parcel"); err != nil {
		t.Fatal(err)
	}
	r := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_sms", map[string]interface{}{
		"phone":        "+15550002222",
		"sms_template": map[string]interface{}{"name": tmpl.Name},
		"sms":          map[string]interface{}{"id": s.Id},
	})
	res := models.Response{}
	_ = json.Unmarshal(r.Body.Bytes(), &res)
	if r.Code != http.StatusBadRequest || res.Message != models.ErrAmbiguousName.Error() || w.req != nil {
		t.Fatalf("expected refusal, got %d %q (sent %v)", r.Code, res.Message, w.req != nil)
	}
}
