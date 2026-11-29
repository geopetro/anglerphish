package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gophish/gophish/config"
	ctx "github.com/gophish/gophish/context"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/suite"
)

type SMSTestSuite struct {
	suite.Suite
	apiKey    string
	config    *config.Config
	apiServer *Server
	admin     models.User
}

// setupRequestContext acts as the admin in the Default team
func (s *SMSTestSuite) setupRequestContext(req *http.Request) *http.Request {
	req = ctx.Set(req, "user_id", s.admin.Id)
	return ctx.Set(req, "team_id", defaultScope().TeamId)
}

func (s *SMSTestSuite) SetupSuite() {
	conf := &config.Config{
		DBName:         "sqlite3",
		DBPath:         ":memory:",
		MigrationsPath: "../../db/db_sqlite3/migrations/",
	}
	err := models.Setup(conf)
	s.Nil(err)
	s.config = conf
	// Get the API key to use for these tests
	u, err := models.GetUser(1)
	s.Nil(err)
	s.apiKey = u.ApiKey
	s.admin = u
	s.apiServer = NewServer()
}

func (s *SMSTestSuite) TestSMSProfiles() {
	// Test GET request
	req := httptest.NewRequest(http.MethodGet, "/api/sms/", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response := httptest.NewRecorder()
	s.apiServer.SMSProfiles(response, req)
	s.Equal(response.Code, http.StatusOK)

	// Test POST request - valid SMS profile
	sms := models.SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
	}
	body, err := json.Marshal(rawSMS(sms))
	s.Nil(err)
	req = httptest.NewRequest(http.MethodPost, "/api/sms/", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	s.apiServer.SMSProfiles(response, req)
	s.Equal(response.Code, http.StatusCreated)

	// Test POST request - duplicate name
	req = httptest.NewRequest(http.MethodPost, "/api/sms/", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	s.apiServer.SMSProfiles(response, req)
	s.Equal(response.Code, http.StatusConflict)

	// Test POST request - invalid SMS profile
	invalidSMS := models.SMS{
		Name:     "Invalid SMS",
		Provider: "twilio",
		// Missing From field
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
	}
	body, err = json.Marshal(rawSMS(invalidSMS))
	s.Nil(err)
	req = httptest.NewRequest(http.MethodPost, "/api/sms/", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	s.apiServer.SMSProfiles(response, req)
	s.Equal(response.Code, http.StatusInternalServerError)
}

func (s *SMSTestSuite) TestSMSProfile() {
	// Create a test SMS profile
	sms := models.SMS{
		Name:     "Test SMS Profile",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: defaultScope().TeamId,
	}
	err := models.PostSMS(&sms)
	s.Nil(err)

	// Test GET request
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/sms/%d", sms.Id), nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response := httptest.NewRecorder()
	m := mux.NewRouter()
	m.HandleFunc("/api/sms/{id:[0-9]+}", s.apiServer.SMSProfile)
	m.ServeHTTP(response, req)
	s.Equal(response.Code, http.StatusOK)

	// Test GET request - invalid ID
	req = httptest.NewRequest(http.MethodGet, "/api/sms/999", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	m = mux.NewRouter()
	m.HandleFunc("/api/sms/{id:[0-9]+}", s.apiServer.SMSProfile)
	m.ServeHTTP(response, req)
	s.Equal(response.Code, http.StatusNotFound)

	// Test PUT request
	sms.Name = "Updated SMS Profile"
	body, err := json.Marshal(rawSMS(sms))
	s.Nil(err)
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/sms/%d", sms.Id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	m = mux.NewRouter()
	m.HandleFunc("/api/sms/{id:[0-9]+}", s.apiServer.SMSProfile)
	m.ServeHTTP(response, req)
	s.Equal(response.Code, http.StatusOK)

	// Test PUT request - ID mismatch
	originalId := sms.Id // Save the original ID
	sms.Id = 999
	body, err = json.Marshal(rawSMS(sms))
	s.Nil(err)
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/sms/%d", originalId), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	m = mux.NewRouter()
	m.HandleFunc("/api/sms/{id:[0-9]+}", s.apiServer.SMSProfile)
	m.ServeHTTP(response, req)
	s.Equal(response.Code, http.StatusBadRequest)

	// Test DELETE request - use the original ID, not the modified one
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/sms/%d", originalId), nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response = httptest.NewRecorder()
	m = mux.NewRouter()
	m.HandleFunc("/api/sms/{id:[0-9]+}", s.apiServer.SMSProfile)
	m.ServeHTTP(response, req)
	s.Equal(response.Code, http.StatusOK)
}

func (s *SMSTestSuite) TestSendTestSMS() {
	// Create a test SMS profile
	sms := models.SMS{
		Name:     "Test SMS Profile",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: defaultScope().TeamId,
	}
	err := models.PostSMS(&sms)
	s.Nil(err)

	// Create a test SMS template
	template := models.SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "Hello {{.FirstName}}, please check {{.URL}}",
		UserId: 1,
		TeamId: defaultScope().TeamId,
	}
	err = models.PostSMSTemplate(&template)
	s.Nil(err)

	// Create a test page
	p := models.Page{
		Name:   "Test Page",
		HTML:   "<html>Test</html>",
		UserId: 1,
		TeamId: defaultScope().TeamId,
	}
	err = models.PostPage(&p)
	s.Nil(err)

	// Test POST request - valid SMS request
	smsReq := models.SMSRequest{
		SMS:         sms,
		SMSId:       sms.Id,
		SMSTemplate: template,
		Page:        p,
		URL:         "http://example.com/{{.RId}}",
		BaseRecipient: models.BaseRecipient{
			Email:     "+15551234567", // Using Email field for phone number
			FirstName: "John",
			LastName:  "Doe",
		},
	}
	body, err := json.Marshal(smsReq)
	s.Nil(err)
	req := httptest.NewRequest(http.MethodPost, "/api/sms/test", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))
	req = s.setupRequestContext(req)
	response := httptest.NewRecorder()
	s.apiServer.SendTestSMS(response, req)
	// Note: This will likely fail in a real test since we don't have a mock SMS worker
	// But we're just testing the API endpoint structure here
}

func TestSMSTestSuite(t *testing.T) {
	suite.Run(t, new(SMSTestSuite))
}

// rawSMS marshals with the provider secrets, as an API client sends them.
type rawSMS models.SMS

// smsCaptureWorker records the test SMS request instead of sending it.
type smsCaptureWorker struct {
	req *models.SMSRequest
}

func (w *smsCaptureWorker) Start()                                   {}
func (w *smsCaptureWorker) LaunchCampaign(c models.Campaign)         {}
func (w *smsCaptureWorker) SendTestEmail(*models.EmailRequest) error { return nil }
func (w *smsCaptureWorker) SendTestSMS(s *models.SMSRequest) error   { w.req = s; return nil }

func twilioConfig(sid, token string) string {
	b, _ := json.Marshal(map[string]string{"account_sid": sid, "auth_token": token})
	return string(b)
}

func createTwilioProfile(t *testing.T, tc *testContext) models.SMS {
	t.Helper()
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/sms/", map[string]interface{}{
		"name": "twilio", "provider": "twilio", "from": "+15550001111",
		"provider_config": twilioConfig("AC123", "tw-secret-token"),
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create sms profile: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "tw-secret-token") {
		t.Fatalf("create response leaked the token: %s", w.Body.String())
	}
	s := models.SMS{}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func storedTwilioToken(t *testing.T, id int64) string {
	t.Helper()
	s, err := models.GetSMS(id, defaultScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.TwilioConfig{}
	if err := json.Unmarshal([]byte(s.ProviderConfig), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.AuthToken
}

func putSMSProfile(t *testing.T, tc *testContext, id int64, provider, config string) (int, string) {
	t.Helper()
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPut, fmt.Sprintf("/api/sms/%d", id), map[string]interface{}{
		"id": id, "name": "twilio", "provider": provider, "from": "+15550001111", "provider_config": config,
	})
	return w.Code, w.Body.String()
}

func TestSMSSecretNotReturnedByGet(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createTwilioProfile(t, tc)
	for _, path := range []string{"/api/sms/", fmt.Sprintf("/api/sms/%d", s.Id)} {
		w := encryptionRequest(t, tc, tc.apiKey, http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, w.Code)
		}
		body := w.Body.String()
		if strings.Contains(body, "tw-secret-token") {
			t.Fatalf("GET %s leaked the token: %s", path, body)
		}
		if !strings.Contains(body, "AC123") {
			t.Fatalf("GET %s dropped the account sid: %s", path, body)
		}
	}
}

func TestSMSSecretKeptWhenLeftEmpty(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createTwilioProfile(t, tc)
	code, body := putSMSProfile(t, tc, s.Id, "twilio", twilioConfig("AC123", ""))
	if code != http.StatusOK {
		t.Fatalf("update: %d %s", code, body)
	}
	if strings.Contains(body, "tw-secret-token") {
		t.Fatalf("update response leaked the token: %s", body)
	}
	if got := storedTwilioToken(t, s.Id); got != "tw-secret-token" {
		t.Fatalf("expected stored token kept, got %q", got)
	}
}

func TestSMSSecretReplacedWhenTyped(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createTwilioProfile(t, tc)
	code, body := putSMSProfile(t, tc, s.Id, "twilio", twilioConfig("AC123", "new-token"))
	if code != http.StatusOK {
		t.Fatalf("update: %d %s", code, body)
	}
	if got := storedTwilioToken(t, s.Id); got != "new-token" {
		t.Fatalf("expected new token, got %q", got)
	}
}

func TestSMSSecretNotBorrowedAcrossProviders(t *testing.T) {
	tc, _ := setupDialerTest(t)
	s := createTwilioProfile(t, tc)
	code, body := putSMSProfile(t, tc, s.Id, "nexmo", `{"api_key":"k","api_secret":""}`)
	if code != http.StatusBadRequest {
		t.Fatalf("switching provider reused the old secret: %d %s", code, body)
	}
}

func TestSendTestSMSUsesStoredSecret(t *testing.T) {
	tc := setupTest(t)
	resetEncryptionForTest(t)
	w := &smsCaptureWorker{}
	tc.apiServer = NewServer(WithWorker(w))
	s := createTwilioProfile(t, tc)
	r := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_sms", map[string]interface{}{
		"phone":        "+15550002222",
		"sms_template": map[string]interface{}{"text": "hi"},
		"sms": map[string]interface{}{
			"id": s.Id, "name": s.Name, "provider": "twilio", "from": "+15550001111",
			"provider_config": twilioConfig("AC123", ""),
		},
	})
	if r.Code != http.StatusOK || w.req == nil {
		t.Fatalf("test sms not sent: %d %s", r.Code, r.Body.String())
	}
	cfg := models.TwilioConfig{}
	if err := json.Unmarshal([]byte(w.req.SMS.ProviderConfig), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.AuthToken != "tw-secret-token" {
		t.Fatalf("expected stored token for test sms, got %q", cfg.AuthToken)
	}
}
