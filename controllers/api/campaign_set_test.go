package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gophish/gophish/models"
)

// TestCampaignSetSummaryNotFound exercises the route end-to-end through the
// router so that mux vars and the auth middleware are actually applied.
//
// Asserting on the response BODY matters here: an unregistered route also
// returns 404, but with mux's plain-text "404 page not found". Only our handler
// emits the JSON error body, so this is what proves the route is really wired.
func TestCampaignSetSummaryNotFound(t *testing.T) {
	ctx := setupTest(t)

	url := fmt.Sprintf("/api/campaign_sets/%d/summary", 999999)
	r := httptest.NewRequest(http.MethodGet, url, nil)
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", ctx.apiKey))
	w := httptest.NewRecorder()

	ctx.apiServer.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for a nonexistent set, got %d", w.Code)
	}

	response := models.Response{}
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("expected a JSON error body from the handler, got %q", w.Body.String())
	}
	if response.Message != "Campaign set not found" {
		t.Fatalf("unexpected error message: %q", response.Message)
	}
}

// TestCampaignSetSummaryRequiresAuth confirms the endpoint sits behind the
// RequireAPIKey middleware like every other /api route.
func TestCampaignSetSummaryRequiresAuth(t *testing.T) {
	ctx := setupTest(t)

	url := fmt.Sprintf("/api/campaign_sets/%d/summary", 1)
	r := httptest.NewRequest(http.MethodGet, url, nil)
	// Deliberately no Authorization header.
	w := httptest.NewRecorder()

	ctx.apiServer.ServeHTTP(w, r)

	if w.Code == http.StatusOK {
		t.Fatalf("expected an auth failure without an API key, got 200")
	}
}

func TestDraftCampaignSetOtherTeamNotFound(t *testing.T) {
	tc := setupTest(t)
	body := campaignRefs(t, "draft campaign")
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/draft_campaign_sets/", map[string]interface{}{
		"name": "owned draft", "draft_campaigns": []map[string]interface{}{body},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create draft: %d %s", w.Code, w.Body.String())
	}
	dcs := models.DraftCampaignSet{}
	if err := json.Unmarshal(w.Body.Bytes(), &dcs); err != nil {
		t.Fatal(err)
	}
	other := createUnpriviledgedUser(t, models.RoleUser)
	moveToNewTeam(t, other, "B")
	path := fmt.Sprintf("/api/draft_campaign_sets/%d", dcs.Id)
	if w := encryptionRequest(t, tc, other.ApiKey, http.MethodPut, path, map[string]interface{}{"name": "taken"}); w.Code != http.StatusNotFound {
		t.Fatalf("PUT by another team: expected 404, got %d %s", w.Code, w.Body.String())
	}
	if w := encryptionRequest(t, tc, other.ApiKey, http.MethodDelete, path, nil); w.Code != http.StatusNotFound {
		t.Fatalf("DELETE by another team: expected 404, got %d %s", w.Code, w.Body.String())
	}
	if _, err := models.GetDraftCampaignSet(dcs.Id, defaultScope()); err != nil {
		t.Fatalf("owner's draft was changed: %v", err)
	}
}
