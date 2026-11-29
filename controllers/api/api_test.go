package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gophish/gophish/config"
	"github.com/gophish/gophish/models"
)

type testContext struct {
	apiKey    string
	config    *config.Config
	apiServer *Server
	admin     models.User
	scope     models.Scope
}

func setupTest(t *testing.T) *testContext {
	conf := &config.Config{
		DBName:         "sqlite3",
		DBPath:         ":memory:",
		MigrationsPath: "../../db/db_sqlite3/migrations/",
	}
	err := models.Setup(conf)
	if err != nil {
		t.Fatalf("Failed creating database: %v", err)
	}
	ctx := &testContext{}
	ctx.config = conf
	// Get the API key to use for these tests
	u, err := models.GetUser(1)
	if err != nil {
		t.Fatalf("error getting admin user: %v", err)
	}
	ctx.apiKey = u.ApiKey
	ctx.admin = u
	ctx.scope = defaultScope()
	ctx.apiServer = NewServer()
	return ctx
}

// defaultScope acts in the Default team as the admin user.
func defaultScope() models.Scope {
	team, err := models.GetDefaultTeam()
	if err != nil {
		panic(err)
	}
	return models.Scope{TeamId: team.Id, UserId: 1}
}

func createTestData(t *testing.T) {
	// Add a group
	group := models.Group{Name: "Test Group"}
	group.Targets = []models.Target{
		models.Target{BaseRecipient: models.BaseRecipient{Email: "test1@example.com", FirstName: "First", LastName: "Example"}},
		models.Target{BaseRecipient: models.BaseRecipient{Email: "test2@example.com", FirstName: "Second", LastName: "Example"}},
	}
	group.UserId = 1
	group.TeamId = defaultScope().TeamId
	models.PostGroup(&group)

	// Add a template
	template := models.Template{Name: "Test Template"}
	template.Subject = "Test subject"
	template.Text = "Text text"
	template.HTML = "<html>Test</html>"
	template.UserId = 1
	template.TeamId = defaultScope().TeamId
	models.PostTemplate(&template)

	// Add a landing page
	p := models.Page{Name: "Test Page"}
	p.HTML = "<html>Test</html>"
	p.UserId = 1
	p.TeamId = defaultScope().TeamId
	models.PostPage(&p)

	// Add a sending profile
	smtp := models.SMTP{Name: "Test Page"}
	smtp.UserId = 1
	smtp.TeamId = defaultScope().TeamId
	smtp.Host = "example.com"
	smtp.FromAddress = "test@test.com"
	models.PostSMTP(&smtp)

	// Setup and "launch" our campaign
	// Set the status such that no emails are attempted
	c := models.Campaign{Name: "Test campaign"}
	c.UserId = 1
	c.TeamId = defaultScope().TeamId
	c.Template = template
	c.Page = p
	c.SMTP = smtp
	c.Groups = []models.Group{group}
	models.PostCampaign(&c, defaultScope())
	c.UpdateStatus(models.CampaignEmailsSent)
}

func TestSiteImportBaseHref(t *testing.T) {
	ctx := setupTest(t)
	h := "<html><head></head><body><img src=\"/test.png\"/></body></html>"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, h)
	}))
	expected := fmt.Sprintf("<html><head><base href=\"%s\"/></head><body><img src=\"/test.png\"/>\n</body></html>", ts.URL)
	defer ts.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/import/site",
		bytes.NewBuffer([]byte(fmt.Sprintf(`
			{
				"url" : "%s",
				"include_resources" : false
			}
		`, ts.URL))))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	ctx.apiServer.ImportSite(response, req)
	cs := cloneResponse{}
	err := json.NewDecoder(response.Body).Decode(&cs)
	if err != nil {
		t.Fatalf("error decoding response: %v", err)
	}
	if cs.HTML != expected {
		t.Fatalf("unexpected response received. expected %s got %s", expected, cs.HTML)
	}
}

func TestPageMFAMessageRejected(t *testing.T) {
	ctx := setupTest(t)
	page := models.Page{Name: "MFA API Page", HTML: "<html></html>", EnableMFA: true, MFAMessage: "no code here"}
	response := httptest.NewRecorder()
	ctx.apiServer.Pages(response, reportRequest(http.MethodPost, "/api/pages/", page, ctx.admin, nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected %d for a message without the code, got %d", http.StatusBadRequest, response.Code)
	}

	page.MFAMessage = ""
	response = httptest.NewRecorder()
	ctx.apiServer.Pages(response, reportRequest(http.MethodPost, "/api/pages/", page, ctx.admin, nil))
	if response.Code != http.StatusCreated {
		t.Fatalf("expected %d for an empty message, got %d", http.StatusCreated, response.Code)
	}
	json.NewDecoder(response.Body).Decode(&page)

	page.MFAMessage = "{{.Code}}" + string(bytes.Repeat([]byte("x"), 160))
	id := fmt.Sprintf("%d", page.Id)
	response = httptest.NewRecorder()
	ctx.apiServer.Page(response, reportRequest(http.MethodPut, "/api/pages/"+id, page, ctx.admin, map[string]string{"id": id}))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected %d for an overlong message, got %d", http.StatusBadRequest, response.Code)
	}
}
