package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"golang.org/x/crypto/bcrypt"

	ctx "github.com/gophish/gophish/context"
	"github.com/gophish/gophish/models"
)

func createUnpriviledgedUser(t *testing.T, slug string) *models.User {
	role, err := models.GetRoleBySlug(slug)
	if err != nil {
		t.Fatalf("error getting role by slug: %v", err)
	}
	unauthorizedUser := &models.User{
		Username: "foo",
		Hash:     "bar",
		ApiKey:   "12345",
		Role:     role,
		RoleID:   role.ID,
	}
	err = models.PutUser(unauthorizedUser)
	if err != nil {
		t.Fatalf("error saving unpriviledged user: %v", err)
	}
	dt, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatalf("error getting default team: %v", err)
	}
	if err = models.PutTeamMember(&models.TeamMember{TeamId: dt.Id, UserId: unauthorizedUser.Id, Role: models.TeamRoleOperator}); err != nil {
		t.Fatalf("error adding user to default team: %v", err)
	}
	return unauthorizedUser
}

func TestGetUsers(t *testing.T) {
	testCtx := setupTest(t)
	r := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()

	testCtx.apiServer.Users(w, r)
	expected := http.StatusOK
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}

	got := []models.User{}
	err := json.NewDecoder(w.Body).Decode(&got)
	if err != nil {
		t.Fatalf("error decoding users data: %v", err)
	}

	// We only expect one user
	expectedUsers := 1
	if len(got) != expectedUsers {
		t.Fatalf("unexpected number of users returned. expected %d got %d", expectedUsers, len(got))
	}
	// And it should be the admin user
	if testCtx.admin.Id != got[0].Id {
		t.Fatalf("unexpected user received. expected %d got %d", testCtx.admin.Id, got[0].Id)
	}
}

func TestCreateUser(t *testing.T) {
	testCtx := setupTest(t)
	payload := &userRequest{
		Username: "foo",
		Password: "validpassword",
		Role:     models.RoleUser,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("error marshaling userRequest payload: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBuffer(body))
	r.Header.Set("Content-Type", "application/json")
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()

	testCtx.apiServer.Users(w, r)
	expected := http.StatusOK
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}

	got := &models.User{}
	err = json.NewDecoder(w.Body).Decode(got)
	if err != nil {
		t.Fatalf("error decoding user payload: %v", err)
	}
	if got.Username != payload.Username {
		t.Fatalf("unexpected username received. expected %s got %s", payload.Username, got.Username)
	}
	if got.Role.Slug != payload.Role {
		t.Fatalf("unexpected role received. expected %s got %s", payload.Role, got.Role.Slug)
	}
}

// TestModifyUser tests that a user with the appropriate access is able to
// modify their username and password.
func TestModifyUser(t *testing.T) {
	testCtx := setupTest(t)
	unpriviledgedUser := createUnpriviledgedUser(t, models.RoleUser)
	newPassword := "new-password"
	newUsername := "new-username"
	payload := userRequest{
		Username: newUsername,
		Password: newPassword,
		Role:     unpriviledgedUser.Role.Slug,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("error marshaling userRequest payload: %v", err)
	}
	url := fmt.Sprintf("/api/users/%d", unpriviledgedUser.Id)
	r := httptest.NewRequest(http.MethodPut, url, bytes.NewBuffer(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", unpriviledgedUser.ApiKey))
	w := httptest.NewRecorder()

	testCtx.apiServer.ServeHTTP(w, r)
	response := &models.User{}
	err = json.NewDecoder(w.Body).Decode(response)
	if err != nil {
		t.Fatalf("error decoding user payload: %v", err)
	}
	expected := http.StatusOK
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}
	if response.Username != newUsername {
		t.Fatalf("unexpected username received. expected %s got %s", newUsername, response.Username)
	}
	got, err := models.GetUser(unpriviledgedUser.Id)
	if err != nil {
		t.Fatalf("error getting unpriviledged user: %v", err)
	}
	if response.Username != got.Username {
		t.Fatalf("unexpected username received. expected %s got %s", response.Username, got.Username)
	}
	err = bcrypt.CompareHashAndPassword([]byte(got.Hash), []byte(newPassword))
	if err != nil {
		t.Fatalf("incorrect hash received for created user. expected %s got %s", []byte(newPassword), []byte(got.Hash))
	}
}

// TestUnauthorizedListUsers ensures that users without the ModifySystem
// permission are unable to list the users registered in Gophish.
func TestUnauthorizedListUsers(t *testing.T) {
	testCtx := setupTest(t)
	// First, let's create a standard user which doesn't
	// have ModifySystem permissions.
	unauthorizedUser := createUnpriviledgedUser(t, models.RoleUser)
	// We'll try to make a request to the various users API endpoints to
	// ensure that they fail. Previously, we could hit the handlers directly
	// but we need to go through the router for this test to ensure the
	// middleware gets applied.
	r := httptest.NewRequest(http.MethodGet, "/api/users/", nil)
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", unauthorizedUser.ApiKey))
	w := httptest.NewRecorder()

	testCtx.apiServer.ServeHTTP(w, r)
	expected := http.StatusForbidden
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}
}

// TestUnauthorizedModifyUsers verifies that users without ModifySystem
// permission (a "standard" user) can only get or modify their own information.
func TestUnauthorizedGetUser(t *testing.T) {
	testCtx := setupTest(t)
	// First, we'll make sure that a user with the "user" role is unable to
	// get the information of another user (in this case, the main admin).
	unauthorizedUser := createUnpriviledgedUser(t, models.RoleUser)
	url := fmt.Sprintf("/api/users/%d", testCtx.admin.Id)
	r := httptest.NewRequest(http.MethodGet, url, nil)
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", unauthorizedUser.ApiKey))
	w := httptest.NewRecorder()

	testCtx.apiServer.ServeHTTP(w, r)
	expected := http.StatusForbidden
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}
}

// TestUnauthorizedModifyRole ensures that users without the ModifySystem
// privilege are unable to modify their own role, preventing a potential
// privilege escalation issue.
func TestUnauthorizedSetRole(t *testing.T) {
	testCtx := setupTest(t)
	unauthorizedUser := createUnpriviledgedUser(t, models.RoleUser)
	url := fmt.Sprintf("/api/users/%d", unauthorizedUser.Id)
	payload := &userRequest{
		Username: unauthorizedUser.Username,
		Role:     models.RoleAdmin,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("error marshaling userRequest payload: %v", err)
	}
	r := httptest.NewRequest(http.MethodPut, url, bytes.NewBuffer(body))
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", unauthorizedUser.ApiKey))
	w := httptest.NewRecorder()

	testCtx.apiServer.ServeHTTP(w, r)
	expected := http.StatusBadRequest
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}
	response := &models.Response{}
	err = json.NewDecoder(w.Body).Decode(response)
	if err != nil {
		t.Fatalf("error decoding response payload: %v", err)
	}
	if response.Message != ErrInsufficientPermission.Error() {
		t.Fatalf("incorrect error received when setting role. expected %s got %s", ErrInsufficientPermission.Error(), response.Message)
	}
}

// TestModifyWithExistingUsername verifies that it's not possible to modify
// an user's username to one which already exists.
func TestModifyWithExistingUsername(t *testing.T) {
	testCtx := setupTest(t)
	unauthorizedUser := createUnpriviledgedUser(t, models.RoleUser)
	payload := &userRequest{
		Username: testCtx.admin.Username,
		Role:     unauthorizedUser.Role.Slug,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("error marshaling userRequest payload: %v", err)
	}
	url := fmt.Sprintf("/api/users/%d", unauthorizedUser.Id)
	r := httptest.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	r.Header.Set("Authorization", fmt.Sprintf("Bearer %s", unauthorizedUser.ApiKey))
	w := httptest.NewRecorder()

	testCtx.apiServer.ServeHTTP(w, r)
	expected := http.StatusBadRequest
	if w.Code != expected {
		t.Fatalf("unexpected error code received. expected %d got %d", expected, w.Code)
	}
	expectedResponse := &models.Response{
		Message: ErrUsernameTaken.Error(),
		Success: false,
	}
	got := &models.Response{}
	err = json.NewDecoder(w.Body).Decode(got)
	if err != nil {
		t.Fatalf("error decoding response payload: %v", err)
	}
	if got.Message != expectedResponse.Message {
		t.Fatalf("incorrect error received when setting role. expected %s got %s", expectedResponse.Message, got.Message)
	}
}

func createUserViaAPI(t *testing.T, testCtx *testContext, slug string) models.User {
	t.Helper()
	body, err := json.Marshal(&userRequest{Username: "newbie-" + slug, Password: "validpassword", Role: slug})
	if err != nil {
		t.Fatalf("error marshaling payload: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBuffer(body))
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()
	testCtx.apiServer.Users(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
	}
	got := models.User{}
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("error decoding user: %v", err)
	}
	return got
}

func postUser(t *testing.T, testCtx *testContext, ur *userRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(ur)
	if err != nil {
		t.Fatalf("error marshaling payload: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBuffer(body))
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()
	testCtx.apiServer.Users(w, r)
	return w
}

func TestCreateUserJoinsDefaultTeam(t *testing.T) {
	testCtx := setupTest(t)
	dt, err := models.GetDefaultTeam()
	if err != nil {
		t.Fatalf("error getting default team: %v", err)
	}
	dt.Name = "Main"
	if err = models.PutTeam(&dt); err != nil {
		t.Fatalf("error renaming default team: %v", err)
	}
	u := createUserViaAPI(t, testCtx, models.RoleUser)
	ms, err := models.GetUserMemberships(u.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 1 || ms[0].TeamId != dt.Id || ms[0].Role != models.TeamRoleOperator || ms[0].TeamName != "Main" {
		t.Fatalf("expected one operator membership in the renamed default team, got %+v", ms)
	}
}

func TestCreateUserWithTeams(t *testing.T) {
	testCtx := setupTest(t)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	w := postUser(t, testCtx, &userRequest{
		Username: "multi", Password: "validpassword", Role: models.RoleUser,
		Teams: []models.TeamMember{{TeamId: b.Id, Role: models.TeamRoleBuilder}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
	}
	got := userResponse{}
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("error decoding user: %v", err)
	}
	ms, err := models.GetUserMemberships(got.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 1 || ms[0].TeamId != b.Id || ms[0].Role != models.TeamRoleBuilder {
		t.Fatalf("expected exactly the builder membership in B, got %+v", ms)
	}
	if len(got.Teams) != 1 || got.Teams[0].TeamName != "B" {
		t.Fatalf("expected the response to carry the teams, got %+v", got.Teams)
	}
}

func TestCreateUserInvalidTeam(t *testing.T) {
	testCtx := setupTest(t)
	for _, tm := range []models.TeamMember{
		{TeamId: 9999, Role: models.TeamRoleOperator},
		{TeamId: defaultScope().TeamId, Role: "owner"},
	} {
		w := postUser(t, testCtx, &userRequest{
			Username: "ghost", Password: "validpassword", Role: models.RoleUser,
			Teams: []models.TeamMember{tm},
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
		}
		if _, err := models.GetUserByUsername("ghost"); err == nil {
			t.Fatalf("user was created despite the invalid team")
		}
	}
}

func putUser(t *testing.T, testCtx *testContext, id int64, payload string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/users/%d", id), bytes.NewBufferString(payload))
	r = mux.SetURLVars(r, map[string]string{"id": fmt.Sprintf("%d", id)})
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()
	testCtx.apiServer.User(w, r)
	return w
}

func TestUpdateUserTeamsOmitted(t *testing.T) {
	testCtx := setupTest(t)
	u := createUserViaAPI(t, testCtx, models.RoleUser)
	w := putUser(t, testCtx, u.Id, `{"username":"renamed","role":"user"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
	}
	ms, err := models.GetUserMemberships(u.Id)
	if err != nil || len(ms) != 1 {
		t.Fatalf("expected the membership to be kept, got %+v (%v)", ms, err)
	}
}

func TestUpdateUserTeams(t *testing.T) {
	testCtx := setupTest(t)
	u := createUserViaAPI(t, testCtx, models.RoleUser)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	w := putUser(t, testCtx, u.Id, fmt.Sprintf(`{"username":"x","role":"user","teams":[{"team_id":%d,"role":"builder"}]}`, b.Id))
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
	}
	ms, err := models.GetUserMemberships(u.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 1 || ms[0].TeamId != b.Id {
		t.Fatalf("expected the list to replace memberships, got %+v", ms)
	}
	w = putUser(t, testCtx, u.Id, `{"username":"x2","role":"user","teams":[{"team_id":9999,"role":"builder"}]}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	got, err := models.GetUser(u.Id)
	if err != nil {
		t.Fatalf("error getting user: %v", err)
	}
	if got.Username != "x" {
		t.Fatalf("user changed despite the invalid team: %s", got.Username)
	}
	w = putUser(t, testCtx, u.Id, `{"username":"x","role":"user","teams":[]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
	}
	ms, err = models.GetUserMemberships(u.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 0 {
		t.Fatalf("expected an empty list to remove memberships, got %+v", ms)
	}
}

func TestUsersListIncludesTeams(t *testing.T) {
	testCtx := setupTest(t)
	u := createUserViaAPI(t, testCtx, models.RoleUser)
	r := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	r = ctx.Set(r, "user", testCtx.admin)
	w := httptest.NewRecorder()
	testCtx.apiServer.Users(w, r)
	list := []userResponse{}
	if err := json.NewDecoder(w.Body).Decode(&list); err != nil {
		t.Fatalf("error decoding users: %v", err)
	}
	found := false
	for _, e := range list {
		if e.Id == u.Id {
			found = true
			if len(e.Teams) != 1 || e.Teams[0].TeamName == "" {
				t.Fatalf("expected one team with a name, got %+v", e.Teams)
			}
		}
	}
	if !found {
		t.Fatalf("created user missing from the list")
	}

	r = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/users/%d", u.Id), nil)
	r = mux.SetURLVars(r, map[string]string{"id": fmt.Sprintf("%d", u.Id)})
	r = ctx.Set(r, "user", testCtx.admin)
	w = httptest.NewRecorder()
	testCtx.apiServer.User(w, r)
	one := userResponse{}
	if err := json.NewDecoder(w.Body).Decode(&one); err != nil {
		t.Fatalf("error decoding user: %v", err)
	}
	if one.Id != u.Id || len(one.Teams) != 1 {
		t.Fatalf("expected the single user to carry its teams, got %+v", one)
	}
}

func TestCreateAdminHasNoMembership(t *testing.T) {
	testCtx := setupTest(t)
	u := createUserViaAPI(t, testCtx, models.RoleAdmin)
	ms, err := models.GetUserMemberships(u.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 0 {
		t.Fatalf("expected no memberships for an admin, got %+v", ms)
	}
}

func TestSelfEditCannotChangeTeams(t *testing.T) {
	testCtx := setupTest(t)
	self := createUnpriviledgedUser(t, models.RoleUser)
	b := models.Team{Name: "B"}
	if err := models.PostTeam(&b); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	put := func(payload string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/users/%d", self.Id), bytes.NewBufferString(payload))
		r = mux.SetURLVars(r, map[string]string{"id": fmt.Sprintf("%d", self.Id)})
		r = ctx.Set(r, "user", *self)
		w := httptest.NewRecorder()
		testCtx.apiServer.User(w, r)
		return w
	}
	w := put(fmt.Sprintf(`{"username":"foo","role":"user","teams":[{"team_id":%d,"role":"builder"}]}`, b.Id))
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
	ms, err := models.GetUserMemberships(self.Id)
	if err != nil {
		t.Fatalf("error getting memberships: %v", err)
	}
	if len(ms) != 1 || ms[0].TeamId == b.Id {
		t.Fatalf("memberships changed by a non-admin: %+v", ms)
	}
	w = put(`{"username":"foo2","role":"user"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected self edit without teams to work, got %d: %s", w.Code, w.Body.String())
	}
}
