package middleware

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gophish/gophish/config"
	ctx "github.com/gophish/gophish/context"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/csrf"
	"github.com/gorilla/sessions"
)

var successHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("success"))
})

type testContext struct {
	apiKey string
}

func setupTest(t *testing.T) *testContext {
	conf := &config.Config{
		DBName:         "sqlite3",
		DBPath:         ":memory:",
		MigrationsPath: "../db/db_sqlite3/migrations/",
	}
	err := models.Setup(conf)
	if err != nil {
		t.Fatalf("Failed creating database: %v", err)
	}
	// Get the API key to use for these tests
	u, err := models.GetUser(1)
	if err != nil {
		t.Fatalf("error getting user: %v", err)
	}
	ctx := &testContext{}
	ctx.apiKey = u.ApiKey
	return ctx
}

// MiddlewarePermissionTest maps an expected HTTP Method to an expected HTTP
// status code
type MiddlewarePermissionTest map[string]int

// TestEnforceViewOnly ensures that only users with the ModifyObjects
// permission have the ability to send non-GET requests.
func TestEnforceViewOnly(t *testing.T) {
	setupTest(t)
	permissionTests := map[string]MiddlewarePermissionTest{
		models.RoleAdmin: MiddlewarePermissionTest{
			http.MethodGet:     http.StatusOK,
			http.MethodHead:    http.StatusOK,
			http.MethodOptions: http.StatusOK,
			http.MethodPost:    http.StatusOK,
			http.MethodPut:     http.StatusOK,
			http.MethodDelete:  http.StatusOK,
		},
		models.RoleUser: MiddlewarePermissionTest{
			http.MethodGet:     http.StatusOK,
			http.MethodHead:    http.StatusOK,
			http.MethodOptions: http.StatusOK,
			http.MethodPost:    http.StatusOK,
			http.MethodPut:     http.StatusOK,
			http.MethodDelete:  http.StatusOK,
		},
	}
	for r, checks := range permissionTests {
		role, err := models.GetRoleBySlug(r)
		if err != nil {
			t.Fatalf("error getting role by slug: %v", err)
		}

		for method, expected := range checks {
			req := httptest.NewRequest(method, "/", nil)
			response := httptest.NewRecorder()

			req = ctx.Set(req, "user", models.User{
				Role:   role,
				RoleID: role.ID,
			})

			EnforceViewOnly(successHandler).ServeHTTP(response, req)
			got := response.Code
			if got != expected {
				t.Fatalf("incorrect status code received. expected %d got %d", expected, got)
			}
		}
	}
}

func TestRequirePermission(t *testing.T) {
	setupTest(t)
	middleware := RequirePermission(models.PermissionModifySystem)
	handler := middleware(successHandler)

	permissionTests := map[string]int{
		models.RoleUser:  http.StatusForbidden,
		models.RoleAdmin: http.StatusOK,
	}

	for role, expected := range permissionTests {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		// Test that with the requested permission, the request succeeds
		role, err := models.GetRoleBySlug(role)
		if err != nil {
			t.Fatalf("error getting role by slug: %v", err)
		}
		req = ctx.Set(req, "user", models.User{
			Role:   role,
			RoleID: role.ID,
		})
		handler.ServeHTTP(response, req)
		got := response.Code
		if got != expected {
			t.Fatalf("incorrect status code received. expected %d got %d", expected, got)
		}
	}
}

func TestRequireAPIKey(t *testing.T) {
	setupTest(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	// Test that making a request without an API key is denied
	RequireAPIKey(successHandler).ServeHTTP(response, req)
	expected := http.StatusUnauthorized
	got := response.Code
	if got != expected {
		t.Fatalf("incorrect status code received. expected %d got %d", expected, got)
	}
}

func TestCORSHeaders(t *testing.T) {
	setupTest(t)
	req := httptest.NewRequest(http.MethodOptions, "/", nil)
	response := httptest.NewRecorder()
	RequireAPIKey(successHandler).ServeHTTP(response, req)
	expected := "POST, GET, OPTIONS, PUT, DELETE"
	got := response.Result().Header.Get("Access-Control-Allow-Methods")
	if got != expected {
		t.Fatalf("incorrect cors options received. expected %s got %s", expected, got)
	}
}

func TestInvalidAPIKey(t *testing.T) {
	setupTest(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	query := req.URL.Query()
	query.Set("api_key", "bogus-api-key")
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	RequireAPIKey(successHandler).ServeHTTP(response, req)
	expected := http.StatusUnauthorized
	got := response.Code
	if got != expected {
		t.Fatalf("incorrect status code received. expected %d got %d", expected, got)
	}
}

func TestBearerToken(t *testing.T) {
	testCtx := setupTest(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", testCtx.apiKey))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	RequireAPIKey(successHandler).ServeHTTP(response, req)
	expected := http.StatusOK
	got := response.Code
	if got != expected {
		t.Fatalf("incorrect status code received. expected %d got %d", expected, got)
	}
}

func TestPasswordResetRequired(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = ctx.Set(req, "user", models.User{
		PasswordChangeRequired: true,
	})
	response := httptest.NewRecorder()
	RequireLogin(successHandler).ServeHTTP(response, req)
	gotStatus := response.Code
	expectedStatus := http.StatusTemporaryRedirect
	if gotStatus != expectedStatus {
		t.Fatalf("incorrect status code received. expected %d got %d", expectedStatus, gotStatus)
	}
	expectedLocation := "/reset_password?next=%2F"
	gotLocation := response.Header().Get("Location")
	if gotLocation != expectedLocation {
		t.Fatalf("incorrect location header received. expected %s got %s", expectedLocation, gotLocation)
	}
}

func TestApplySecurityHeaders(t *testing.T) {
	expected := map[string]string{
		"Content-Security-Policy": "frame-ancestors 'none';",
		"X-Frame-Options":         "DENY",
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	ApplySecurityHeaders(successHandler).ServeHTTP(response, req)
	for header, value := range expected {
		got := response.Header().Get(header)
		if got != value {
			t.Fatalf("incorrect security header received for %s: expected %s got %s", header, value, got)
		}
	}
}

func csrfFailure(r *http.Request) error {
	var reason error
	protect := csrf.Protect([]byte("01234567890123456789012345678901"),
		csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reason = csrf.FailureReason(r)
			w.WriteHeader(http.StatusForbidden)
		})))
	Use(protect(successHandler).ServeHTTP, CSRFScheme).ServeHTTP(httptest.NewRecorder(), r)
	return reason
}

func TestCSRFSchemeOrigin(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		scheme string
		tls    bool
		want   error
	}{
		{"plain http same origin", "http://admin.local", "", false, csrf.ErrNoToken},
		{"plain http other origin", "http://evil.local", "", false, csrf.ErrBadOrigin},
		{"proxy https same origin", "https://admin.local", "https", false, csrf.ErrNoToken},
		{"proxy https with http origin", "http://admin.local", "https", false, csrf.ErrBadOrigin},
		{"tls with http origin", "http://admin.local", "", true, csrf.ErrBadOrigin},
		{"tls same origin", "https://admin.local", "", true, csrf.ErrNoToken},
	}
	for _, tc := range tests {
		r := httptest.NewRequest(http.MethodPost, "http://admin.local/login", nil)
		r.Header.Set("Origin", tc.origin)
		r.URL.Scheme = tc.scheme
		if tc.tls {
			r.TLS = &tls.ConnectionState{}
		}
		if got := csrfFailure(r); got != tc.want {
			t.Errorf("%s: expected %v, got %v", tc.name, tc.want, got)
		}
	}
}

func teamRequest(t *testing.T, u models.User, header string, session *sessions.Session) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if header != "" {
		req.Header.Set(TeamHeader, header)
	}
	req = ctx.Set(req, "user", u)
	if session != nil {
		req = ctx.Set(req, "session", session)
	}
	h := RequireTeam(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fmt.Sprint(ctx.Get(r, "team_id").(int64))))
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func teamUser(t *testing.T, name string, teams ...models.Team) models.User {
	t.Helper()
	role, err := models.GetRoleBySlug(models.RoleUser)
	if err != nil {
		t.Fatalf("error getting role: %v", err)
	}
	u := models.User{Username: name, Hash: "x", ApiKey: name + "-key", Role: role, RoleID: role.ID}
	if err := models.PutUser(&u); err != nil {
		t.Fatalf("error creating user: %v", err)
	}
	for _, tm := range teams {
		if err := models.PutTeamMember(&models.TeamMember{TeamId: tm.Id, UserId: u.Id, Role: models.TeamRoleOperator}); err != nil {
			t.Fatalf("error adding member: %v", err)
		}
	}
	return u
}

func newTeam(t *testing.T, name string) models.Team {
	t.Helper()
	tm := models.Team{Name: name}
	if err := models.PostTeam(&tm); err != nil {
		t.Fatalf("error creating team: %v", err)
	}
	return tm
}

func sessionFor(u models.User, teamID int64) *sessions.Session {
	s := sessions.NewSession(Store, "gophish")
	s.Values["id"] = u.Id
	s.Values["team_id"] = teamID
	return s
}

func TestRequireTeamDefaultsToFirstTeam(t *testing.T) {
	setupTest(t)
	admin, _ := models.GetUser(1)
	dt, _ := models.GetDefaultTeam()
	w := teamRequest(t, admin, "", nil)
	if w.Code != http.StatusOK || w.Body.String() != fmt.Sprint(dt.Id) {
		t.Fatalf("expected default team %d, got %d %q", dt.Id, w.Code, w.Body.String())
	}
}

func TestRequireTeamHeader(t *testing.T) {
	setupTest(t)
	a := newTeam(t, "A")
	b := newTeam(t, "B")
	u := teamUser(t, "member", b)
	if w := teamRequest(t, u, fmt.Sprint(b.Id), nil); w.Code != http.StatusOK || w.Body.String() != fmt.Sprint(b.Id) {
		t.Fatalf("expected team B, got %d %q", w.Code, w.Body.String())
	}
	for _, h := range []string{fmt.Sprint(a.Id), "abc"} {
		w := teamRequest(t, u, h, nil)
		if w.Code != http.StatusForbidden {
			t.Fatalf("header %q: expected 403, got %d", h, w.Code)
		}
		if !strings.Contains(w.Body.String(), ErrTeamForbidden.Error()) {
			t.Fatalf("header %q: unexpected body %q", h, w.Body.String())
		}
	}
}

func TestRequireTeamSession(t *testing.T) {
	setupTest(t)
	dt, _ := models.GetDefaultTeam()
	b := newTeam(t, "B")
	u := teamUser(t, "member", dt, b)
	w := teamRequest(t, u, "", sessionFor(u, b.Id))
	if w.Code != http.StatusOK || w.Body.String() != fmt.Sprint(b.Id) {
		t.Fatalf("expected team B, got %d %q", w.Code, w.Body.String())
	}
}

func TestRequireTeamStaleSessionFallsBack(t *testing.T) {
	setupTest(t)
	dt, _ := models.GetDefaultTeam()
	b := newTeam(t, "B")
	u := teamUser(t, "member", dt, b)
	s := sessionFor(u, b.Id)
	if err := models.DeleteTeamMember(b.Id, u.Id); err != nil {
		t.Fatalf("error removing member: %v", err)
	}
	w := teamRequest(t, u, "", s)
	if w.Code != http.StatusOK || w.Body.String() != fmt.Sprint(dt.Id) {
		t.Fatalf("expected first team %d, got %d %q", dt.Id, w.Code, w.Body.String())
	}
}

func TestRequireTeamNoTeam(t *testing.T) {
	setupTest(t)
	u := teamUser(t, "loner")
	w := teamRequest(t, u, "", nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "You are not a member of any team.") {
		t.Fatalf("unexpected body %q", w.Body.String())
	}
}

func TestRequireTeamIgnoresOtherUsersSession(t *testing.T) {
	setupTest(t)
	dt, _ := models.GetDefaultTeam()
	b := newTeam(t, "B")
	a := teamUser(t, "usera", dt, b)
	c := teamUser(t, "userc", dt, b)
	w := teamRequest(t, c, "", sessionFor(a, b.Id))
	if w.Code != http.StatusOK || w.Body.String() != fmt.Sprint(dt.Id) {
		t.Fatalf("expected C's first team %d, got %d %q", dt.Id, w.Code, w.Body.String())
	}
}

func TestRequireSender(t *testing.T) {
	serve := func(role string, mw func(http.Handler) http.HandlerFunc, method string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/", nil)
		req = ctx.Set(req, "team_role", role)
		response := httptest.NewRecorder()
		mw(successHandler).ServeHTTP(response, req)
		return response
	}
	listed := RequireSender(http.MethodPost, http.MethodDelete)
	w := serve(models.TeamRoleBuilder, listed, http.MethodPost)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), models.ErrBuilderCannotSend.Error()) {
		t.Fatalf("expected 403 with message, got %d %s", w.Code, w.Body.String())
	}
	if w := serve(models.TeamRoleBuilder, listed, http.MethodGet); w.Code != http.StatusOK {
		t.Fatalf("expected unlisted method to pass, got %d", w.Code)
	}
	for _, role := range []string{models.TeamRoleOperator, models.TeamRoleAdmin} {
		for _, m := range []string{http.MethodPost, http.MethodDelete} {
			if w := serve(role, listed, m); w.Code != http.StatusOK {
				t.Fatalf("%s %s: expected 200, got %d", role, m, w.Code)
			}
		}
	}
	for _, role := range []string{"", "missing"} {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		if role == "" {
			req = ctx.Set(req, "team_role", "")
		}
		response := httptest.NewRecorder()
		listed(successHandler).ServeHTTP(response, req)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), models.ErrBuilderCannotSend.Error()) {
			t.Fatalf("role %q: expected 403 with message, got %d %s", role, response.Code, response.Body.String())
		}
	}
	all := RequireSender()
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		if w := serve(models.TeamRoleBuilder, all, m); w.Code != http.StatusForbidden {
			t.Fatalf("%s: expected 403, got %d", m, w.Code)
		}
	}
}

func TestRequireProfileManager(t *testing.T) {
	serve := func(role, method string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/", nil)
		req = ctx.Set(req, "team_role", role)
		response := httptest.NewRecorder()
		RequireProfileManager(http.MethodPost)(successHandler).ServeHTTP(response, req)
		return response
	}
	w := serve(models.TeamRoleBuilder, http.MethodPost)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), models.ErrBuilderCannotManageProfiles.Error()) {
		t.Fatalf("expected 403 with message, got %d %s", w.Code, w.Body.String())
	}
	if w := serve("", http.MethodPost); w.Code != http.StatusForbidden {
		t.Fatalf("empty role must fail closed, got %d", w.Code)
	}
	if w := serve(models.TeamRoleBuilder, http.MethodGet); w.Code != http.StatusOK {
		t.Fatalf("expected GET to pass, got %d", w.Code)
	}
	if w := serve(models.TeamRoleOperator, http.MethodPost); w.Code != http.StatusOK {
		t.Fatalf("expected operator to pass, got %d", w.Code)
	}
}
