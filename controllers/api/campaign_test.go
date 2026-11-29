package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gophish/gophish/models"
)

// campaignRefs posts the shared test data and returns a campaign body that references it by id.
func campaignRefs(t *testing.T, name string) map[string]interface{} {
	t.Helper()
	createTestData(t)
	ts, _ := models.GetTemplates(defaultScope())
	ps, _ := models.GetPages(defaultScope())
	ss, _ := models.GetSMTPs(defaultScope())
	gs, _ := models.GetGroups(defaultScope())
	if len(ts) == 0 || len(ps) == 0 || len(ss) == 0 || len(gs) == 0 {
		t.Fatal("test data missing")
	}
	return map[string]interface{}{
		"name":        name,
		"type":        "email",
		"url":         "http://127.0.0.1",
		"launch_date": time.Now().UTC().Format(time.RFC3339),
		"template":    map[string]interface{}{"id": ts[0].Id},
		"page":        map[string]interface{}{"id": ps[0].Id},
		"smtp":        map[string]interface{}{"id": ss[0].Id},
		"groups":      []map[string]interface{}{{"id": gs[0].Id}},
	}
}

func TestLaunchCampaignWithoutWorker(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/campaigns/", campaignRefs(t, "no worker"))
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLaunchCampaignSetWithoutWorker(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	c := campaignRefs(t, "set campaign")
	body := map[string]interface{}{
		"name":        "no worker set",
		"launch_date": c["launch_date"],
		"campaigns":   []map[string]interface{}{c},
	}
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/campaign_sets/", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestSendTestEmailWithoutWorker(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/util/send_test_email", map[string]interface{}{
		"email": "victim@example.com",
		"smtp":  map[string]interface{}{"name": "inline", "host": "127.0.0.1:25", "from_address": "it@example.com"},
	})
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
	}
	resp := models.Response{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Message != "Sending is disabled on this server (started with --disable-mailer)." {
		t.Fatalf("unexpected message %q", resp.Message)
	}
}

func TestGetCampaignIncludesGroups(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	body := campaignRefs(t, "with groups")
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/campaigns/", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	created := models.Campaign{}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	w = encryptionRequest(t, tc, tc.apiKey, http.MethodGet, fmt.Sprintf("/api/campaigns/%d", created.Id), nil)
	got := models.Campaign{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := body["groups"].([]map[string]interface{})[0]["id"].(int64)
	if len(got.Groups) != 1 || got.Groups[0].Id != want {
		t.Fatalf("expected group %d in campaign, got %+v", want, got.Groups)
	}
}

func TestAPIUsesActiveTeam(t *testing.T) {
	tc := setupTest(t)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string, teamId int64) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tc.apiKey)
		if teamId != 0 {
			r.Header.Set("X-Team-Id", fmt.Sprint(teamId))
		}
		w := httptest.NewRecorder()
		tc.apiServer.ServeHTTP(w, r)
		return w
	}
	w := do(http.MethodPost, "/api/templates/", `{"name": "Team B only", "subject": "s", "text": "t"}`, b.Id)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	names := func(teamId int64) []string {
		w := do(http.MethodGet, "/api/templates/", "", teamId)
		ts := []models.Template{}
		if err := json.NewDecoder(w.Body).Decode(&ts); err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, tmpl := range ts {
			out = append(out, tmpl.Name)
		}
		return out
	}
	if got := names(0); len(got) != 0 {
		t.Fatalf("Default must not list team B templates, got %v", got)
	}
	if got := names(b.Id); len(got) != 1 || got[0] != "Team B only" {
		t.Fatalf("team B should list its template, got %v", got)
	}
}

func TestInUseListsRunningCampaigns(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	body := campaignRefs(t, "in use campaign")
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/campaigns/", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	pageId := body["page"].(map[string]interface{})["id"].(int64)
	path := fmt.Sprintf("/api/in_use?kind=page&id=%d", pageId)
	w = encryptionRequest(t, tc, tc.apiKey, http.MethodGet, path, nil)
	got := struct {
		Campaigns []models.CampaignRef `json:"campaigns"`
	}{}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("in_use: %d %s", w.Code, w.Body.String())
	}
	found := false
	for _, c := range got.Campaigns {
		found = found || c.Name == "in use campaign"
	}
	if !found {
		t.Fatalf("unexpected campaigns %+v", got.Campaigns)
	}

	b := models.Team{Name: "InUseB"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Authorization", "Bearer "+tc.apiKey)
	r.Header.Set("X-Team-Id", fmt.Sprint(b.Id))
	rec := httptest.NewRecorder()
	tc.apiServer.ServeHTTP(rec, r)
	got.Campaigns = nil
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Campaigns) != 0 {
		t.Fatalf("other team: %d %s", rec.Code, rec.Body.String())
	}

	for _, q := range []string{"kind=group&id=1", "kind=page&id=abc", "kind=page"} {
		w = encryptionRequest(t, tc, tc.apiKey, http.MethodGet, "/api/in_use?"+q, nil)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", q, w.Code)
		}
	}
}
