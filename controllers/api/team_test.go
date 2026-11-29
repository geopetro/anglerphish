package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mid "github.com/gophish/gophish/middleware"
	"github.com/gophish/gophish/models"
)

func teamDo(t *testing.T, testCtx *testContext, apiKey, method, path, body string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+apiKey)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	mid.GetContext(testCtx.apiServer).ServeHTTP(w, req)
	return w
}

func loginCookies(t *testing.T, uid int64) []*http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	s, _ := mid.Store.Get(req, "gophish")
	s.Values["id"] = uid
	if err := s.Save(req, w); err != nil {
		t.Fatalf("error saving session: %v", err)
	}
	return w.Result().Cookies()
}

type minePayload struct {
	Teams    []models.Team `json:"teams"`
	ActiveId int64         `json:"active_id"`
	Role     string        `json:"role"`
}

func getMine(t *testing.T, testCtx *testContext, key string, cookies []*http.Cookie) minePayload {
	t.Helper()
	w := teamDo(t, testCtx, key, http.MethodGet, "/api/teams/mine", "", cookies)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	p := minePayload{}
	if err := json.NewDecoder(w.Body).Decode(&p); err != nil {
		t.Fatalf("error decoding: %v", err)
	}
	return p
}

// moveToNewTeam makes the user an operator of a new team only.
func moveToNewTeam(t *testing.T, u *models.User, name string) models.Team {
	t.Helper()
	team := models.Team{Name: name}
	if err := models.PostTeam(&team); err != nil {
		t.Fatal(err)
	}
	if err := models.SetUserTeams(u.Id, []models.TeamMember{{TeamId: team.Id, Role: models.TeamRoleOperator}}); err != nil {
		t.Fatal(err)
	}
	return team
}

func TestTeamsMine(t *testing.T) {
	testCtx := setupTest(t)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	p := getMine(t, testCtx, testCtx.apiKey, nil)
	if len(p.Teams) != 2 || p.Role != models.TeamRoleAdmin {
		t.Fatalf("admin should list all teams, got %d teams role %s", len(p.Teams), p.Role)
	}
	u := createUnpriviledgedUser(t, models.RoleUser)
	dt, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatalf("error getting default team: %v", err)
	}
	if err := models.DeleteTeamMember(dt.Id, u.Id); err != nil {
		t.Fatalf("error removing member: %v", err)
	}
	if err := models.PutTeamMember(&models.TeamMember{TeamId: b.Id, UserId: u.Id, Role: models.TeamRoleBuilder}); err != nil {
		t.Fatalf("error adding member: %v", err)
	}
	p = getMine(t, testCtx, u.ApiKey, nil)
	if len(p.Teams) != 1 || p.Teams[0].Id != b.Id || p.ActiveId != b.Id || p.Role != models.TeamRoleBuilder {
		t.Fatalf("member should list only team B, got %+v", p)
	}
}

func TestSetActiveTeam(t *testing.T) {
	testCtx := setupTest(t)
	b := models.Team{Name: "B"}
	c := models.Team{Name: "C"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	if err := models.PostTeam(&c); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	u := createUnpriviledgedUser(t, models.RoleUser)
	if err := models.PutTeamMember(&models.TeamMember{TeamId: b.Id, UserId: u.Id, Role: models.TeamRoleBuilder}); err != nil {
		t.Fatalf("error adding member: %v", err)
	}
	cookies := loginCookies(t, u.Id)
	w := teamDo(t, testCtx, u.ApiKey, http.MethodPost, "/api/teams/active", fmt.Sprintf(`{"team_id": %d}`, b.Id), cookies)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	cookies = w.Result().Cookies()
	if p := getMine(t, testCtx, u.ApiKey, cookies); p.ActiveId != b.Id {
		t.Fatalf("expected active %d, got %d", b.Id, p.ActiveId)
	}
	w = teamDo(t, testCtx, u.ApiKey, http.MethodPost, "/api/teams/active", fmt.Sprintf(`{"team_id": %d}`, c.Id), cookies)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestActiveTeamUsers(t *testing.T) {
	testCtx := setupTest(t)
	u := createUnpriviledgedUser(t, models.RoleUser)
	// The admin is no member of Default but creates a template there.
	w := teamDo(t, testCtx, testCtx.apiKey, http.MethodPost, "/api/templates/", `{"name": "By admin", "subject": "s", "text": "t"}`, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	w = teamDo(t, testCtx, testCtx.apiKey, http.MethodGet, "/api/teams/active/users", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	got := map[string]string{}
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("error decoding: %v", err)
	}
	if got[fmt.Sprint(u.Id)] != u.Username {
		t.Fatalf("expected %s in %v", u.Username, got)
	}
	if got[fmt.Sprint(testCtx.admin.Id)] != testCtx.admin.Username {
		t.Fatalf("expected creator %s in %v", testCtx.admin.Username, got)
	}
}

func TestSetActiveTeamNeedsOwnSession(t *testing.T) {
	testCtx := setupTest(t)
	u := createUnpriviledgedUser(t, models.RoleUser)
	dt, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatalf("error getting default team: %v", err)
	}
	body := fmt.Sprintf(`{"team_id": %d}`, dt.Id)
	if w := teamDo(t, testCtx, u.ApiKey, http.MethodPost, "/api/teams/active", body, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without a session, got %d", w.Code)
	}
	other := loginCookies(t, testCtx.admin.Id)
	if w := teamDo(t, testCtx, u.ApiKey, http.MethodPost, "/api/teams/active", body, other); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with another user's session, got %d", w.Code)
	}
}

const notEmptyMsg = "This team still has items in it. Delete or move them first."
const defaultDeleteMsg = "The default team can be renamed but not deleted."

func decodeTeam(t *testing.T, w *httptest.ResponseRecorder) models.Team {
	t.Helper()
	tm := models.Team{}
	if err := json.NewDecoder(w.Body).Decode(&tm); err != nil {
		t.Fatalf("error decoding: %v", err)
	}
	return tm
}

func decodeMsg(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	r := models.Response{}
	if err := json.NewDecoder(w.Body).Decode(&r); err != nil {
		t.Fatalf("error decoding: %v", err)
	}
	return r.Message
}

func TestTeamsAdminCRUD(t *testing.T) {
	testCtx := setupTest(t)
	k := testCtx.apiKey
	w := teamDo(t, testCtx, k, http.MethodPost, "/api/teams/", `{"name":"Red"}`, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	tm := decodeTeam(t, w)
	if tm.Name != "Red" || tm.IsDefault {
		t.Fatalf("unexpected team %+v", tm)
	}
	w = teamDo(t, testCtx, k, http.MethodPost, "/api/teams/", `{"name":"Red"}`, nil)
	if w.Code != http.StatusBadRequest || decodeMsg(t, w) != models.ErrTeamNameTaken.Error() {
		t.Fatalf("expected 400 taken, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodPost, "/api/teams/", `{"name":" "}`, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodGet, "/api/teams/", "", nil)
	list := []models.Team{}
	json.NewDecoder(w.Body).Decode(&list)
	if w.Code != http.StatusOK || len(list) != 2 {
		t.Fatalf("expected 2 teams, got %d %d", w.Code, len(list))
	}
	path := fmt.Sprintf("/api/teams/%d", tm.Id)
	w = teamDo(t, testCtx, k, http.MethodPut, path, `{"name":"Blue","is_default":true}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := decodeTeam(t, w); got.Name != "Blue" || got.IsDefault {
		t.Fatalf("unexpected rename %+v", got)
	}
	w = teamDo(t, testCtx, k, http.MethodGet, path, "", nil)
	detail := struct {
		Team    models.Team         `json:"team"`
		Members []models.TeamMember `json:"members"`
	}{}
	json.NewDecoder(w.Body).Decode(&detail)
	if w.Code != http.StatusOK || detail.Team.Name != "Blue" || detail.Members == nil {
		t.Fatalf("unexpected detail %d %+v", w.Code, detail)
	}
	w = teamDo(t, testCtx, k, http.MethodGet, "/api/teams/99999", "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodPut, "/api/teams/99999", `{"name":"X"}`, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodDelete, path, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	w = teamDo(t, testCtx, k, http.MethodDelete, path, "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestTeamDeleteRefused(t *testing.T) {
	testCtx := setupTest(t)
	k := testCtx.apiKey
	def, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatal(err)
	}
	w := teamDo(t, testCtx, k, http.MethodDelete, fmt.Sprintf("/api/teams/%d", def.Id), "", nil)
	if w.Code != http.StatusBadRequest || decodeMsg(t, w) != defaultDeleteMsg {
		t.Fatalf("expected 400 default message, got %d", w.Code)
	}
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	tpl := models.Template{Name: "T", Text: "x", UserId: 1, TeamId: b.Id}
	if err := models.PostTemplate(&tpl); err != nil {
		t.Fatal(err)
	}
	w = teamDo(t, testCtx, k, http.MethodDelete, fmt.Sprintf("/api/teams/%d", b.Id), "", nil)
	if w.Code != http.StatusBadRequest || decodeMsg(t, w) != notEmptyMsg {
		t.Fatalf("expected 400 not empty, got %d", w.Code)
	}
}

func TestTeamMembersAPI(t *testing.T) {
	testCtx := setupTest(t)
	k := testCtx.apiKey
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	u := createUnpriviledgedUser(t, models.RoleUser)
	path := fmt.Sprintf("/api/teams/%d/members", b.Id)
	put := func(body string) *httptest.ResponseRecorder {
		return teamDo(t, testCtx, k, http.MethodPut, path, body, nil)
	}
	if w := put(fmt.Sprintf(`{"user_id":%d,"role":"operator"}`, u.Id)); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if w := put(fmt.Sprintf(`{"user_id":%d,"role":"builder"}`, u.Id)); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	ms, _ := models.GetTeamMembers(b.Id)
	if len(ms) != 1 || ms[0].Role != models.TeamRoleBuilder {
		t.Fatalf("expected one builder, got %+v", ms)
	}
	w := put(fmt.Sprintf(`{"user_id":%d,"role":"admin"}`, u.Id))
	if w.Code != http.StatusBadRequest || decodeMsg(t, w) != models.ErrInvalidTeamRole.Error() {
		t.Fatalf("expected 400 role, got %d", w.Code)
	}
	w = put(`{"user_id":99999,"role":"builder"}`)
	if w.Code != http.StatusNotFound || decodeMsg(t, w) != "User not found" {
		t.Fatalf("expected 404 user, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodPut, "/api/teams/99999/members", fmt.Sprintf(`{"user_id":%d,"role":"builder"}`, u.Id), nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	w = teamDo(t, testCtx, k, http.MethodDelete, fmt.Sprintf("%s/%d", path, u.Id), "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if ms, _ := models.GetTeamMembers(b.Id); len(ms) != 0 {
		t.Fatalf("expected no members, got %+v", ms)
	}
}

func TestTeamsAdminForbidden(t *testing.T) {
	testCtx := setupTest(t)
	u := createUnpriviledgedUser(t, models.RoleUser)
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/teams/", ""},
		{http.MethodPost, "/api/teams/", `{"name":"X"}`},
		{http.MethodGet, "/api/teams/1", ""},
		{http.MethodPut, "/api/teams/1", `{"name":"X"}`},
		{http.MethodDelete, "/api/teams/1", ""},
		{http.MethodPut, "/api/teams/1/members", `{"user_id":1,"role":"builder"}`},
		{http.MethodDelete, "/api/teams/1/members/1", ""},
	}
	for _, c := range cases {
		w := teamDo(t, testCtx, u.ApiKey, c.method, c.path, c.body, nil)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403, got %d", c.method, c.path, w.Code)
		}
	}
}

const builderMsg = "Builders can prepare drafts but cannot send or launch."

type roleKeys struct{ builder, operator, admin string }

func newRoleUser(t *testing.T, name, key, role string) *models.User {
	t.Helper()
	r, err := models.GetRoleBySlug(models.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	u := &models.User{Username: name, Hash: "x", ApiKey: key, Role: r, RoleID: r.ID}
	if err := models.PutUser(u); err != nil {
		t.Fatal(err)
	}
	dt, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatal(err)
	}
	if err := models.PutTeamMember(&models.TeamMember{TeamId: dt.Id, UserId: u.Id, Role: role}); err != nil {
		t.Fatal(err)
	}
	return u
}

func builderSetup(t *testing.T) (*testContext, roleKeys) {
	t.Helper()
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	b := newRoleUser(t, "bld", "builder-key", models.TeamRoleBuilder)
	o := newRoleUser(t, "opr", "operator-key", models.TeamRoleOperator)
	return tc, roleKeys{builder: b.ApiKey, operator: o.ApiKey, admin: tc.apiKey}
}

func TestBuilderPermissionMatrix(t *testing.T) {
	tc, keys := builderSetup(t)
	camp := campaignRefs(t, "matrix campaign")
	w := encryptionRequest(t, tc, keys.admin, http.MethodPost, "/api/campaigns/", camp)
	if w.Code != http.StatusCreated {
		t.Fatalf("create campaign: %d %s", w.Code, w.Body.String())
	}
	c := models.Campaign{}
	json.Unmarshal(w.Body.Bytes(), &c)
	set := map[string]interface{}{"name": "matrix set", "launch_date": camp["launch_date"], "campaigns": []map[string]interface{}{campaignRefs(t, "m1")}}
	w = encryptionRequest(t, tc, keys.admin, http.MethodPost, "/api/campaign_sets/", set)
	if w.Code != http.StatusCreated {
		t.Fatalf("create set: %d %s", w.Code, w.Body.String())
	}
	cs := models.CampaignSet{}
	json.Unmarshal(w.Body.Bytes(), &cs)
	w = encryptionRequest(t, tc, keys.admin, http.MethodPost, "/api/draft_campaign_sets/", map[string]interface{}{
		"name": "matrix draft", "draft_campaigns": []map[string]interface{}{campaignRefs(t, "d1")},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create draft: %d %s", w.Code, w.Body.String())
	}
	dcs := models.DraftCampaignSet{}
	json.Unmarshal(w.Body.Bytes(), &dcs)
	ss, _ := models.GetSMTPs(defaultScope())

	cases := []struct{ method, path string }{
		{http.MethodPost, "/api/campaigns/"},
		{http.MethodDelete, "/api/campaigns/"},
		{http.MethodDelete, fmt.Sprintf("/api/campaigns/%d", c.Id)},
		{http.MethodGet, fmt.Sprintf("/api/campaigns/%d/complete", c.Id)},
		{http.MethodPost, fmt.Sprintf("/api/campaigns/%d/complete", c.Id)},
		{http.MethodGet, fmt.Sprintf("/api/campaigns/%d/resend", c.Id)},
		{http.MethodPost, fmt.Sprintf("/api/campaigns/%d/resend", c.Id)},
		{http.MethodPost, fmt.Sprintf("/api/campaigns/%d/results/x/resend", c.Id)},
		{http.MethodPost, "/api/campaign_sets/"},
		{http.MethodDelete, fmt.Sprintf("/api/campaign_sets/%d", cs.Id)},
		{http.MethodGet, fmt.Sprintf("/api/campaign_sets/%d/complete", cs.Id)},
		{http.MethodPost, fmt.Sprintf("/api/campaign_sets/%d/complete", cs.Id)},
		{http.MethodPost, fmt.Sprintf("/api/draft_campaign_sets/%d/launch", dcs.Id)},
		{http.MethodPost, "/api/util/send_test_email"},
		{http.MethodPost, "/api/util/send_test_sms"},
		{http.MethodPost, fmt.Sprintf("/api/smtp/%d/dmi/test", ss[0].Id)},
		{http.MethodGet, fmt.Sprintf("/api/smtp/%d/dmi/test", ss[0].Id)},
	}
	for _, cse := range cases {
		name := cse.method + " " + cse.path
		w := encryptionRequest(t, tc, keys.builder, cse.method, cse.path, map[string]interface{}{})
		if w.Code != http.StatusForbidden || decodeMsg(t, w) != builderMsg {
			t.Fatalf("builder %s: expected 403 with message, got %d %s", name, w.Code, w.Body.String())
		}
	}
	for _, cse := range cases {
		for _, k := range []string{keys.operator, keys.admin} {
			w := encryptionRequest(t, tc, k, cse.method, cse.path, map[string]interface{}{})
			if w.Code == http.StatusForbidden {
				t.Fatalf("%s %s: unexpected 403 %s", k, cse.method+" "+cse.path, w.Body.String())
			}
		}
	}
}

func TestBuilderAllowedActions(t *testing.T) {
	tc, keys := builderSetup(t)
	k := keys.builder
	expect := func(label string, w *httptest.ResponseRecorder, codes ...int) {
		t.Helper()
		for _, c := range codes {
			if w.Code == c {
				return
			}
		}
		t.Fatalf("%s: got %d %s", label, w.Code, w.Body.String())
	}
	idOf := func(w *httptest.ResponseRecorder) int64 {
		v := struct {
			Id int64 `json:"id"`
		}{}
		json.Unmarshal(w.Body.Bytes(), &v)
		return v.Id
	}
	crud := func(label, base string, create, update map[string]interface{}) {
		w := encryptionRequest(t, tc, k, http.MethodPost, base, create)
		expect(label+" create", w, http.StatusCreated)
		id := idOf(w)
		if id == 0 {
			t.Fatalf("%s: no id returned", label)
		}
		path := fmt.Sprintf("%s%d", base, id)
		update["id"] = id
		expect(label+" update", encryptionRequest(t, tc, k, http.MethodPut, path, update), http.StatusOK)
		expect(label+" delete", encryptionRequest(t, tc, k, http.MethodDelete, path, nil), http.StatusOK)
	}
	tpl := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "subject": "s", "text": "t"}
	}
	crud("template", "/api/templates/", tpl("bt"), tpl("bt2"))
	page := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "html": "<html></html>"}
	}
	crud("page", "/api/pages/", page("bp"), page("bp2"))
	grp := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "targets": []map[string]interface{}{{"email": "a@example.com"}}}
	}
	crud("group", "/api/groups/", grp("bg"), grp("bg2"))
	draft := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "draft_campaigns": []map[string]interface{}{campaignRefs(t, n+"c")}}
	}
	crud("draft", "/api/draft_campaign_sets/", draft("bd"), draft("bd2"))
	expect("list campaigns", encryptionRequest(t, tc, k, http.MethodGet, "/api/campaigns/", nil), http.StatusOK)
	w := encryptionRequest(t, tc, keys.admin, http.MethodPost, "/api/campaigns/", campaignRefs(t, "report campaign"))
	expect("create report campaign", w, http.StatusCreated)
	w = encryptionRequest(t, tc, k, http.MethodPost, "/api/reports/queue", map[string]interface{}{"campaign_ids": []int64{idOf(w)}, "format": "pdf"})
	if w.Code == http.StatusForbidden || w.Code == http.StatusNotFound || w.Body.String() == "" {
		t.Fatalf("queue report: got %d %s", w.Code, w.Body.String())
	}
	if w.Code == http.StatusBadRequest && strings.Contains(w.Body.String(), "No valid campaigns") {
		t.Fatalf("queue report did not find the workspace campaign: %s", w.Body.String())
	}
}

func TestBuilderGroupLock(t *testing.T) {
	tc, keys := builderSetup(t)
	g := models.Group{Name: "lockme", UserId: 1, TeamId: defaultScope().TeamId,
		Targets: []models.Target{{BaseRecipient: models.BaseRecipient{Email: "a@example.com"}}}}
	if err := models.PostGroup(&g); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/groups/%d/lock", g.Id)
	locked := func() bool {
		got, err := models.GetGroup(g.Id, defaultScope())
		if err != nil {
			t.Fatal(err)
		}
		return got.Locked
	}
	if w := encryptionRequest(t, tc, keys.builder, http.MethodPut, path, nil); w.Code != http.StatusOK || !locked() {
		t.Fatalf("builder lock: %d, locked=%v", w.Code, locked())
	}
	w := encryptionRequest(t, tc, keys.builder, http.MethodPut, path, nil)
	if w.Code != http.StatusForbidden || decodeMsg(t, w) != builderMsg || !locked() {
		t.Fatalf("builder unlock: expected 403 and still locked, got %d locked=%v", w.Code, locked())
	}
	if w := encryptionRequest(t, tc, keys.operator, http.MethodPut, path, nil); w.Code != http.StatusOK || locked() {
		t.Fatalf("operator unlock: %d, locked=%v", w.Code, locked())
	}
}

func TestAdminWithBuilderRowCanSend(t *testing.T) {
	tc, _ := builderSetup(t)
	dt, _ := models.GetDefaultTeam()
	if err := models.PutTeamMember(&models.TeamMember{TeamId: dt.Id, UserId: tc.admin.Id, Role: models.TeamRoleBuilder}); err != nil {
		t.Fatal(err)
	}
	w := encryptionRequest(t, tc, tc.apiKey, http.MethodPost, "/api/campaigns/", map[string]interface{}{})
	if w.Code == http.StatusForbidden {
		t.Fatalf("admin must not be blocked: %s", w.Body.String())
	}
}

func TestRoleChangeAppliesImmediately(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	u := newRoleUser(t, "chg", "change-key", models.TeamRoleOperator)
	if w := encryptionRequest(t, tc, u.ApiKey, http.MethodPost, "/api/campaigns/", map[string]interface{}{}); w.Code == http.StatusForbidden {
		t.Fatalf("operator blocked: %s", w.Body.String())
	}
	dt, _ := models.GetDefaultTeam()
	if err := models.PutTeamMember(&models.TeamMember{TeamId: dt.Id, UserId: u.Id, Role: models.TeamRoleBuilder}); err != nil {
		t.Fatal(err)
	}
	if w := encryptionRequest(t, tc, u.ApiKey, http.MethodPost, "/api/campaigns/", map[string]interface{}{}); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 after role change, got %d", w.Code)
	}
}

func TestRoleDiffersPerWorkspace(t *testing.T) {
	tc := setupTest(t)
	tc.apiServer = NewServer(WithWorker(nil))
	u := newRoleUser(t, "mixed", "mixed-key", models.TeamRoleBuilder)
	a, _ := models.GetDefaultTeam()
	b := models.Team{Name: "Workspace B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatal(err)
	}
	if err := models.PutTeamMember(&models.TeamMember{TeamId: b.Id, UserId: u.Id, Role: models.TeamRoleOperator}); err != nil {
		t.Fatal(err)
	}
	sc := models.Scope{TeamId: b.Id, UserId: u.Id}
	g := models.Group{Name: "B group", UserId: sc.UserId, TeamId: sc.TeamId, Targets: []models.Target{{BaseRecipient: models.BaseRecipient{Email: "b@example.com"}}}}
	tpl := models.Template{Name: "B template", Subject: "s", Text: "t", UserId: sc.UserId, TeamId: sc.TeamId}
	pg := models.Page{Name: "B page", HTML: "<html></html>", UserId: sc.UserId, TeamId: sc.TeamId}
	sp := models.SMTP{Name: "B smtp", Host: "127.0.0.1:25", FromAddress: "it@example.com", UserId: sc.UserId, TeamId: sc.TeamId}
	for _, err := range []error{models.PostGroup(&g), models.PostTemplate(&tpl), models.PostPage(&pg), models.PostSMTP(&sp)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	body := fmt.Sprintf(`{"name":"mixed","type":"email","url":"http://127.0.0.1","launch_date":%q,"template":{"id":%d},"page":{"id":%d},"smtp":{"id":%d},"groups":[{"id":%d}]}`,
		time.Now().UTC().Format(time.RFC3339), tpl.Id, pg.Id, sp.Id, g.Id)
	post := func(team int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/campaigns/", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+u.ApiKey)
		req.Header.Set("X-Team-Id", fmt.Sprint(team))
		w := httptest.NewRecorder()
		mid.GetContext(tc.apiServer).ServeHTTP(w, req)
		return w
	}
	if w := post(a.Id); w.Code != http.StatusForbidden || decodeMsg(t, w) != builderMsg {
		t.Fatalf("builder workspace: expected 403 with message, got %d %s", w.Code, w.Body.String())
	}
	w := post(b.Id)
	if w.Code != http.StatusCreated {
		t.Fatalf("operator workspace: expected 201, got %d %s", w.Code, w.Body.String())
	}
	created := models.Campaign{}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	got, err := models.GetCampaign(created.Id, sc)
	if err != nil {
		t.Fatalf("campaign not found in workspace B: %v", err)
	}
	if got.TeamId != b.Id || got.LaunchedBy != u.Id {
		t.Fatalf("expected team %d launched_by %d, got %d %d", b.Id, u.Id, got.TeamId, got.LaunchedBy)
	}
}

const profileMsg = "Only operators can manage sending profiles."

func TestBuilderCannotManageProfiles(t *testing.T) {
	tc, keys := builderSetup(t)
	smtp := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "host": "127.0.0.1:25", "from_address": "it@example.com"}
	}
	sms := func(n string) map[string]interface{} {
		return map[string]interface{}{"name": n, "provider": "twilio", "from": "+15550001111", "provider_config": twilioConfig("AC123", "tok")}
	}
	idOf := func(w *httptest.ResponseRecorder) int64 {
		v := struct {
			Id int64 `json:"id"`
		}{}
		json.Unmarshal(w.Body.Bytes(), &v)
		return v.Id
	}
	w := encryptionRequest(t, tc, keys.operator, http.MethodPost, "/api/smtp/", smtp("os"))
	if w.Code != http.StatusCreated {
		t.Fatalf("operator smtp create: %d %s", w.Code, w.Body.String())
	}
	smtpPath := fmt.Sprintf("/api/smtp/%d", idOf(w))
	w = encryptionRequest(t, tc, keys.operator, http.MethodPost, "/api/sms/", sms("osms"))
	if w.Code != http.StatusCreated {
		t.Fatalf("operator sms create: %d %s", w.Code, w.Body.String())
	}
	smsPath := fmt.Sprintf("/api/sms/%d", idOf(w))
	upd := smtp("os2")
	upd["id"] = idOf(encryptionRequest(t, tc, keys.operator, http.MethodGet, smtpPath, nil))
	updSMS := sms("osms2")
	updSMS["id"] = idOf(encryptionRequest(t, tc, keys.operator, http.MethodGet, smsPath, nil))

	blocked := []struct {
		method, path string
		body         interface{}
	}{
		{http.MethodPost, "/api/smtp/", smtp("bs")},
		{http.MethodPut, smtpPath, upd},
		{http.MethodDelete, smtpPath, nil},
		{http.MethodPost, "/api/sms/", sms("bsms")},
		{http.MethodPut, smsPath, updSMS},
		{http.MethodDelete, smsPath, nil},
		{http.MethodPost, smtpPath + "/dmi/certificate", nil},
		{http.MethodPut, smtpPath + "/dmi/certificate", nil},
		{http.MethodDelete, smtpPath + "/dmi/certificate", nil},
	}
	for _, c := range blocked {
		w := encryptionRequest(t, tc, keys.builder, c.method, c.path, c.body)
		if w.Code != http.StatusForbidden || decodeMsg(t, w) != profileMsg {
			t.Fatalf("builder %s %s: expected 403 with message, got %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/api/smtp/", smtpPath, "/api/sms/", smsPath} {
		if w := encryptionRequest(t, tc, keys.builder, http.MethodGet, p, nil); w.Code != http.StatusOK {
			t.Fatalf("builder GET %s: got %d %s", p, w.Code, w.Body.String())
		}
	}
	if w := encryptionRequest(t, tc, keys.operator, http.MethodPut, smtpPath, upd); w.Code != http.StatusOK {
		t.Fatalf("operator smtp update: %d %s", w.Code, w.Body.String())
	}
	if w := encryptionRequest(t, tc, keys.operator, http.MethodPut, smsPath, updSMS); w.Code != http.StatusOK {
		t.Fatalf("operator sms update: %d %s", w.Code, w.Body.String())
	}
	for _, p := range []string{smtpPath, smsPath} {
		if w := encryptionRequest(t, tc, keys.operator, http.MethodDelete, p, nil); w.Code != http.StatusOK {
			t.Fatalf("operator DELETE %s: %d %s", p, w.Code, w.Body.String())
		}
	}
}
