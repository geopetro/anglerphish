package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gophish/gophish/models"
)

func peopleRequest(ctx *testContext, method, url string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, nil)
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", ctx.apiKey))
	w := httptest.NewRecorder()
	ctx.apiServer.ServeHTTP(w, r)
	return w
}

func TestPeopleEndpointReturnsJSON(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodGet, "/api/people/")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	stats := []models.PersonStats{}
	if err := json.NewDecoder(w.Body).Decode(&stats); err != nil {
		t.Fatalf("expected a JSON array: %v", err)
	}
}

func TestPeopleEndpointBadDate(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodGet, "/api/people/?from=nope")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPeopleEndpointBadIds(t *testing.T) {
	ctx := setupTest(t)
	for _, q := range []string{"group_id=abc", "group_id=-1", "campaign_set_id=x"} {
		w := peopleRequest(ctx, http.MethodGet, "/api/people/?"+q)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", q, w.Code)
		}
	}
}

func TestPeopleEndpointForeignGroup(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodGet, "/api/people/?group_id=9999")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestPeopleEndpointMethodNotAllowed(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodPost, "/api/people/")
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", w.Code)
	}
}

func TestPeopleTimelineRequiresKey(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodGet, "/api/people/timeline")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestPeopleTimelineReturnsJSON(t *testing.T) {
	ctx := setupTest(t)
	w := peopleRequest(ctx, http.MethodGet, "/api/people/timeline?key=nobody@example.com&to=2030-01-01")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	tl := []models.PersonCampaign{}
	if err := json.NewDecoder(w.Body).Decode(&tl); err != nil {
		t.Fatalf("expected a JSON array: %v", err)
	}
}

func TestPeopleScopedToTeam(t *testing.T) {
	ctx := setupTest(t)
	createTestData(t)
	cs, err := models.GetCampaigns(ctx.scope)
	if err != nil || len(cs) != 1 {
		t.Fatalf("expected one Default campaign: %v", err)
	}
	if err := models.AddEvent(&models.Event{Email: "test1@example.com", Message: models.EventSent}, cs[0].Id); err != nil {
		t.Fatal(err)
	}
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	people := func(teamId int64) map[string]bool {
		r := httptest.NewRequest(http.MethodGet, "/api/people/", nil)
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", ctx.apiKey))
		if teamId != 0 {
			r.Header.Set("X-Team-Id", fmt.Sprint(teamId))
		}
		w := httptest.NewRecorder()
		ctx.apiServer.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		stats := []models.PersonStats{}
		if err := json.NewDecoder(w.Body).Decode(&stats); err != nil {
			t.Fatal(err)
		}
		keys := map[string]bool{}
		for _, p := range stats {
			keys[p.Key] = true
		}
		return keys
	}
	if !people(0)["test1@example.com"] {
		t.Fatal("the Default team should list its recipient")
	}
	if got := people(b.Id); len(got) != 0 {
		t.Fatalf("team B must not see Default recipients, got %v", got)
	}
}
