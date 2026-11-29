package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gophish/gophish/config"
	"github.com/gophish/gophish/models"
)

func getFirstCampaign(t *testing.T) models.Campaign {
	campaigns, err := models.GetCampaigns(defaultScope())
	if err != nil {
		t.Fatalf("error getting first campaign from database: %v", err)
	}
	return campaigns[0]
}

func getFirstEmailRequest(t *testing.T) models.EmailRequest {
	campaign := getFirstCampaign(t)
	req := models.EmailRequest{
		TemplateId:    campaign.TemplateId,
		Template:      campaign.Template,
		PageId:        campaign.PageId,
		Page:          campaign.Page,
		URL:           "http://localhost.localdomain",
		UserId:        1,
		TeamId:        defaultScope().TeamId,
		BaseRecipient: campaign.Results[0].BaseRecipient,
		SMTP:          campaign.SMTP,
		FromAddress:   campaign.SMTP.FromAddress,
	}
	err := models.PostEmailRequest(&req)
	if err != nil {
		t.Fatalf("error creating email request: %v", err)
	}
	return req
}

func openEmail(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/track?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	defer resp.Body.Close()
	got, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("error reading response body from /track endpoint: %v", err)
	}
	expected, err := ioutil.ReadFile("static/images/pixel.png")
	if err != nil {
		t.Fatalf("error reading local transparent pixel: %v", err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatalf("unexpected tracking pixel data received. expected %#v got %#v", expected, got)
	}
}

func openEmail404(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/track?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	defer resp.Body.Close()
	got := resp.StatusCode
	expected := http.StatusNotFound
	if got != expected {
		t.Fatalf("invalid status code received for /track endpoint. expected %d got %d", expected, got)
	}
}

func openAttachment(t *testing.T, ctx *testContext, rid string) {
	// Marker placed before rid so rid remains the last query parameter, which
	// is how NewPhishingTemplateContext builds the URL (url.Values.Encode sorts
	// "a" before "rid") and what setupContext relies on to find the rid.
	resp, err := http.Get(fmt.Sprintf("%s/track?a=1&%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	defer resp.Body.Close()
}

// executeMacro mimics the VBA snippet: extra fields first, rid last so
// setupContext still finds the recipient parameter.
func executeMacro(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/track?m=1&user=jdoe&host=PC01&%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	defer resp.Body.Close()
}

func reportedEmail(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/report?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /report endpoint: %v", err)
	}
	got := resp.StatusCode
	expected := http.StatusNoContent
	if got != expected {
		t.Fatalf("invalid status code received for /report endpoint. expected %d got %d", expected, got)
	}
}

func reportEmail404(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/report?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting /report endpoint: %v", err)
	}
	got := resp.StatusCode
	expected := http.StatusNotFound
	if got != expected {
		t.Fatalf("invalid status code received for /report endpoint. expected %d got %d", expected, got)
	}
}

func clickLink(t *testing.T, ctx *testContext, rid string, expectedHTML string) {
	resp, err := http.Get(fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting / endpoint: %v", err)
	}
	defer resp.Body.Close()
	got, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("error reading payload from / endpoint response: %v", err)
	}
	if !bytes.Equal(got, []byte(expectedHTML)) {
		t.Fatalf("invalid response received from / endpoint. expected %s got %s", got, expectedHTML)
	}
}

func clickLink404(t *testing.T, ctx *testContext, rid string) {
	resp, err := http.Get(fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid))
	if err != nil {
		t.Fatalf("error requesting / endpoint: %v", err)
	}
	defer resp.Body.Close()
	got := resp.StatusCode
	expected := http.StatusNotFound
	if got != expected {
		t.Fatalf("invalid status code received for / endpoint. expected %d got %d", expected, got)
	}
}

func TestOpenedPhishingEmail(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]
	if result.Status != models.StatusSending {
		t.Fatalf("unexpected result status received. expected %s got %s", models.StatusSending, result.Status)
	}

	openEmail(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	lastEvent := campaign.Events[len(campaign.Events)-1]
	if result.Status != models.EventOpened {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventOpened, result.Status)
	}
	if lastEvent.Message != models.EventOpened {
		t.Fatalf("unexpected event status received. expected %s got %s", lastEvent.Message, models.EventOpened)
	}
	if result.ModifiedDate != lastEvent.Time {
		t.Fatalf("unexpected result modified date received. expected %s got %s", lastEvent.Time, result.ModifiedDate)
	}
}

func TestOpenedAttachment(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]

	openAttachment(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	lastEvent := campaign.Events[len(campaign.Events)-1]
	if result.Status != models.EventAttachmentOpened {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventAttachmentOpened, result.Status)
	}
	if lastEvent.Message != models.EventAttachmentOpened {
		t.Fatalf("unexpected event status received. expected %s got %s", models.EventAttachmentOpened, lastEvent.Message)
	}
}

func TestEmailOpenDoesNotDowngradeAttachmentOpen(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]

	openAttachment(t, ctx, result.RId)
	openEmail(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	if result.Status != models.EventAttachmentOpened {
		t.Fatalf("email open downgraded status. expected %s got %s", models.EventAttachmentOpened, result.Status)
	}
}

func TestXTrackedRequestRecorded(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)

	// A request with no valid rid but carrying the X-Tracked header is logged
	// to the tracked_requests table rather than the old CSV file.
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/callback?user=jdoe&host=PC01", ctx.phishServer.URL), nil)
	if err != nil {
		t.Fatalf("error building request: %v", err)
	}
	req.Header.Set("X-Tracked", "true")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("error requesting phish server: %v", err)
	}
	resp.Body.Close()

	reqs, err := models.GetTrackedRequests(10)
	if err != nil {
		t.Fatalf("error reading tracked requests: %v", err)
	}
	if len(reqs) != 1 {
		t.Fatalf("expected 1 tracked request, got %d", len(reqs))
	}
	if !strings.Contains(reqs[0].RawQuery, "jdoe") {
		t.Fatalf("tracked request missing query data: %q", reqs[0].RawQuery)
	}
}

func TestUntrackedInvalidRequestNotRecorded(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)

	// Without the X-Tracked header, an invalid request is a plain 404 and must
	// not create a tracked_requests row.
	resp, err := http.Get(fmt.Sprintf("%s/callback?user=jdoe", ctx.phishServer.URL))
	if err != nil {
		t.Fatalf("error requesting phish server: %v", err)
	}
	resp.Body.Close()

	reqs, err := models.GetTrackedRequests(10)
	if err != nil {
		t.Fatalf("error reading tracked requests: %v", err)
	}
	if len(reqs) != 0 {
		t.Fatalf("expected 0 tracked requests, got %d", len(reqs))
	}
}

func TestMacroExecuted(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]

	executeMacro(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	lastEvent := campaign.Events[len(campaign.Events)-1]
	if result.Status != models.EventMacroExecuted {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventMacroExecuted, result.Status)
	}
	if lastEvent.Message != models.EventMacroExecuted {
		t.Fatalf("unexpected event status received. expected %s got %s", models.EventMacroExecuted, lastEvent.Message)
	}
	// Extra fields sent by the macro are kept in the event details.
	if !strings.Contains(lastEvent.Details, "jdoe") || !strings.Contains(lastEvent.Details, "PC01") {
		t.Fatalf("macro fields missing from event details: %s", lastEvent.Details)
	}
}

func TestLowerEventsDoNotDowngradeMacroExecuted(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]

	executeMacro(t, ctx, result.RId)
	openEmail(t, ctx, result.RId)
	openAttachment(t, ctx, result.RId)
	clickLink(t, ctx, result.RId, campaign.Page.HTML)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	if result.Status != models.EventMacroExecuted {
		t.Fatalf("status downgraded. expected %s got %s", models.EventMacroExecuted, result.Status)
	}
}

func TestSubmitUpgradesMacroExecuted(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]

	executeMacro(t, ctx, result.RId)
	resp, err := http.PostForm(fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, result.RId), url.Values{"username": {"test"}, "password": {"test"}})
	if err != nil {
		t.Fatalf("error submitting data: %v", err)
	}
	resp.Body.Close()

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	if result.Status != models.EventDataSubmit {
		t.Fatalf("expected %s got %s", models.EventDataSubmit, result.Status)
	}
}

func TestReportedPhishingEmail(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]
	if result.Status != models.StatusSending {
		t.Fatalf("unexpected result status received. expected %s got %s", models.StatusSending, result.Status)
	}

	reportedEmail(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	lastEvent := campaign.Events[len(campaign.Events)-1]

	if result.Reported != true {
		t.Fatalf("unexpected result report status received. expected %v got %v", true, result.Reported)
	}
	if lastEvent.Message != models.EventReported {
		t.Fatalf("unexpected event status received. expected %s got %s", lastEvent.Message, models.EventReported)
	}
	if result.ModifiedDate != lastEvent.Time {
		t.Fatalf("unexpected result modified date received. expected %s got %s", lastEvent.Time, result.ModifiedDate)
	}
}

func TestClickedPhishingLinkAfterOpen(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]
	if result.Status != models.StatusSending {
		t.Fatalf("unexpected result status received. expected %s got %s", models.StatusSending, result.Status)
	}

	openEmail(t, ctx, result.RId)
	clickLink(t, ctx, result.RId, campaign.Page.HTML)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	lastEvent := campaign.Events[len(campaign.Events)-1]
	if result.Status != models.EventClicked {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventClicked, result.Status)
	}
	if lastEvent.Message != models.EventClicked {
		t.Fatalf("unexpected event status received. expected %s got %s", lastEvent.Message, models.EventClicked)
	}
	if result.ModifiedDate != lastEvent.Time {
		t.Fatalf("unexpected result modified date received. expected %s got %s", lastEvent.Time, result.ModifiedDate)
	}
}

func TestNoRecipientID(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	resp, err := http.Get(fmt.Sprintf("%s/track", ctx.phishServer.URL))
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	got := resp.StatusCode
	expected := http.StatusNotFound
	if got != expected {
		t.Fatalf("invalid status code received for /track endpoint. expected %d got %d", expected, got)
	}

	resp, err = http.Get(ctx.phishServer.URL)
	if err != nil {
		t.Fatalf("error requesting /track endpoint: %v", err)
	}
	got = resp.StatusCode
	if got != expected {
		t.Fatalf("invalid status code received for / endpoint. expected %d got %d", expected, got)
	}
}

func TestInvalidRecipientID(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	rid := "XXXXXXXXXX"
	openEmail404(t, ctx, rid)
	clickLink404(t, ctx, rid)
	reportEmail404(t, ctx, rid)
}

func TestCompletedCampaignClick(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := getFirstCampaign(t)
	result := campaign.Results[0]
	if result.Status != models.StatusSending {
		t.Fatalf("unexpected result status received. expected %s got %s", models.StatusSending, result.Status)
	}

	openEmail(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	if result.Status != models.EventOpened {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventOpened, result.Status)
	}

	models.CompleteCampaign(campaign.Id, defaultScope())
	openEmail404(t, ctx, result.RId)
	clickLink404(t, ctx, result.RId)

	campaign = getFirstCampaign(t)
	result = campaign.Results[0]
	if result.Status != models.EventOpened {
		t.Fatalf("unexpected result status received. expected %s got %s", models.EventOpened, result.Status)
	}
}

func TestRobotsHandler(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	resp, err := http.Get(fmt.Sprintf("%s/robots.txt", ctx.phishServer.URL))
	if err != nil {
		t.Fatalf("error requesting /robots.txt endpoint: %v", err)
	}
	defer resp.Body.Close()
	got := resp.StatusCode
	expectedStatus := http.StatusOK
	if got != expectedStatus {
		t.Fatalf("invalid status code received for /track endpoint. expected %d got %d", expectedStatus, got)
	}
	expected := []byte("User-agent: *\nDisallow: /\n")
	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("error reading response body from /robots.txt endpoint: %v", err)
	}
	if !bytes.Equal(body, expected) {
		t.Fatalf("invalid robots.txt response received. expected %s got %s", expected, body)
	}
}

func TestInvalidPreviewID(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	bogusRId := fmt.Sprintf("%sbogus", models.PreviewPrefix)
	openEmail404(t, ctx, bogusRId)
	clickLink404(t, ctx, bogusRId)
	reportEmail404(t, ctx, bogusRId)
}

func TestPreviewTrack(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	req := getFirstEmailRequest(t)
	openEmail(t, ctx, req.RId)
}

func TestPreviewClick(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	req := getFirstEmailRequest(t)
	clickLink(t, ctx, req.RId, req.Page.HTML)
}

func TestRedirectTemplating(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	p := models.Page{
		Name:        "Redirect Page",
		HTML:        "<html>Test</html>",
		UserId:      1,
		TeamId:      defaultScope().TeamId,
		RedirectURL: "http://example.com/{{.RId}}",
	}
	err := models.PostPage(&p)
	if err != nil {
		t.Fatalf("error posting new page: %v", err)
	}
	smtp, _ := models.GetSMTP(1, defaultScope())
	template, _ := models.GetTemplate(1, defaultScope())
	group, _ := models.GetGroup(1, defaultScope())

	campaign := models.Campaign{Name: "Redirect campaign"}
	campaign.UserId = 1
	campaign.TeamId = defaultScope().TeamId
	campaign.Template = template
	campaign.Page = p
	campaign.SMTP = smtp
	campaign.Groups = []models.Group{group}
	err = models.PostCampaign(&campaign, defaultScope())
	if err != nil {
		t.Fatalf("error creating campaign: %v", err)
	}

	client := http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	result := campaign.Results[0]
	resp, err := client.PostForm(fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, result.RId), url.Values{"username": {"test"}, "password": {"test"}})
	if err != nil {
		t.Fatalf("error requesting / endpoint: %v", err)
	}
	defer resp.Body.Close()
	got := resp.StatusCode
	expectedStatus := http.StatusFound
	if got != expectedStatus {
		t.Fatalf("invalid status code received for /track endpoint. expected %d got %d", expectedStatus, got)
	}
	expectedURL := fmt.Sprintf("http://example.com/%s", result.RId)
	gotURL, err := resp.Location()
	if err != nil {
		t.Fatalf("error getting Location header from response: %v", err)
	}
	if gotURL.String() != expectedURL {
		t.Fatalf("invalid redirect received. expected %s got %s", expectedURL, gotURL)
	}
}

func createBasicAuthCampaign(t *testing.T, capturePasswords bool) models.Campaign {
	p := models.Page{
		Name:               "Basic Auth Page",
		HTML:               "<html>Corporate Portal</html>",
		UserId:             1,
		TeamId:             defaultScope().TeamId,
		RedirectURL:        "http://example.com/{{.RId}}",
		CaptureCredentials: true,
		CapturePasswords:   capturePasswords,
	}
	if err := models.PostPage(&p); err != nil {
		t.Fatalf("error posting new page: %v", err)
	}
	smtp, _ := models.GetSMTP(1, defaultScope())
	template, _ := models.GetTemplate(1, defaultScope())
	group, _ := models.GetGroup(1, defaultScope())

	campaign := models.Campaign{Name: "Basic Auth campaign", HTTPAuth: true}
	campaign.UserId = 1
	campaign.TeamId = defaultScope().TeamId
	campaign.Template = template
	campaign.Page = p
	campaign.SMTP = smtp
	campaign.Groups = []models.Group{group}
	if err := models.PostCampaign(&campaign, defaultScope()); err != nil {
		t.Fatalf("error creating campaign: %v", err)
	}
	return campaign
}

// basicAuthRequest requests the landing page, optionally with an
// Authorization header, without following redirects.
func basicAuthRequest(t *testing.T, ctx *testContext, rid string, withAuth bool, username, password string) *http.Response {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid), nil)
	if err != nil {
		t.Fatalf("error building request: %v", err)
	}
	if withAuth {
		req.SetBasicAuth(username, password)
	}
	client := http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("error requesting / endpoint: %v", err)
	}
	resp.Body.Close()
	return resp
}

func getCampaignEvents(t *testing.T, id int64) []models.Event {
	c, err := models.GetCampaign(id, defaultScope())
	if err != nil {
		t.Fatalf("error getting campaign: %v", err)
	}
	return c.Events
}

func TestBasicAuthNoHeaderRecordsClick(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := createBasicAuthCampaign(t, true)
	result := campaign.Results[0]

	resp := basicAuthRequest(t, ctx, result.RId, false, "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status %d got %d", http.StatusUnauthorized, resp.StatusCode)
	}
	if got := resp.Header.Get("WWW-Authenticate"); got != `Basic realm="Corporate Portal"` {
		t.Fatalf("unexpected WWW-Authenticate header, got %q", got)
	}
	events := getCampaignEvents(t, campaign.Id)
	if last := events[len(events)-1]; last.Message != models.EventClicked {
		t.Fatalf("expected last event %s got %s", models.EventClicked, last.Message)
	}
}

func TestBasicAuthRealm(t *testing.T) {
	long := strings.Repeat("a", maxRealmLength+50)
	tests := []struct {
		name     string
		html     string
		expected string
	}{
		{"plain text", "Corporate VPN", "Corporate VPN"},
		{"tags stripped and whitespace collapsed", "<html><body>\n  <h1>Corporate</h1>\n\t<p>VPN</p>\n</body></html>", "Corporate VPN"},
		{"quotes escaped", `Say "hi"`, `Say \"hi\"`},
		{"backslashes escaped", `DOMAIN\user \`, `DOMAIN\\user \\`},
		{"entities decoded", "Tom &amp; Jerry&#39;s", "Tom & Jerry's"},
		{"control characters removed", "a\x00b\x07c", "a b c"},
		{"length capped", long, long[:maxRealmLength]},
		{"cap applied before escaping", strings.Repeat(`"`, maxRealmLength+5), strings.Repeat(`\"`, maxRealmLength)},
		{"empty page", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := basicAuthRealm(tc.html); got != tc.expected {
				t.Fatalf("expected %q got %q", tc.expected, got)
			}
		})
	}
}

func TestBasicAuthEmptyCredentialsNotRecorded(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := createBasicAuthCampaign(t, true)
	result := campaign.Results[0]
	before := len(getCampaignEvents(t, campaign.Id))

	for _, creds := range [][2]string{{"", ""}, {"user", ""}, {"", "pass"}} {
		resp := basicAuthRequest(t, ctx, result.RId, true, creds[0], creds[1])
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("credentials %q: expected status %d got %d", creds, http.StatusUnauthorized, resp.StatusCode)
		}
	}
	if after := len(getCampaignEvents(t, campaign.Id)); after != before {
		t.Fatalf("expected no new events for empty credentials, got %d new", after-before)
	}
}

func TestBasicAuthCredentialsSubmitted(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := createBasicAuthCampaign(t, true)
	result := campaign.Results[0]

	resp := basicAuthRequest(t, ctx, result.RId, true, "jdoe", "hunter2")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected status %d got %d", http.StatusFound, resp.StatusCode)
	}
	expectedURL := fmt.Sprintf("http://example.com/%s", result.RId)
	if got := resp.Header.Get("Location"); got != expectedURL {
		t.Fatalf("expected redirect to %s got %s", expectedURL, got)
	}

	events := getCampaignEvents(t, campaign.Id)
	last := events[len(events)-1]
	if last.Message != models.EventDataSubmit {
		t.Fatalf("expected last event %s got %s", models.EventDataSubmit, last.Message)
	}
	var details models.EventDetails
	if err := json.Unmarshal([]byte(last.Details), &details); err != nil {
		t.Fatalf("error decoding event details: %v", err)
	}
	if details.Payload.Get("Username") != "jdoe" || details.Payload.Get("Password") != "hunter2" {
		t.Fatalf("unexpected payload recorded: %v", details.Payload)
	}
}

func TestBasicAuthPasswordNotCaptured(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	campaign := createBasicAuthCampaign(t, false)
	result := campaign.Results[0]

	basicAuthRequest(t, ctx, result.RId, true, "jdoe", "hunter2")

	events := getCampaignEvents(t, campaign.Id)
	last := events[len(events)-1]
	if last.Message != models.EventDataSubmit {
		t.Fatalf("expected last event %s got %s", models.EventDataSubmit, last.Message)
	}
	var details models.EventDetails
	if err := json.Unmarshal([]byte(last.Details), &details); err != nil {
		t.Fatalf("error decoding event details: %v", err)
	}
	if details.Payload.Get("Username") != "jdoe" {
		t.Fatalf("expected username to be recorded, got %v", details.Payload)
	}
	if _, ok := details.Payload["Password"]; ok {
		t.Fatalf("password recorded although CapturePasswords is disabled: %v", details.Payload)
	}
}

type sentMFASMS struct {
	phone   string
	message string
}

// stubMFASMS records MFA SMS sends instead of calling a provider.
func stubMFASMS(t *testing.T) *[]sentMFASMS {
	sent := []sentMFASMS{}
	orig := sendMFASMSFunc
	sendMFASMSFunc = func(_ models.SMS, phone string, message string, _ string) error {
		sent = append(sent, sentMFASMS{phone: phone, message: message})
		return nil
	}
	t.Cleanup(func() { sendMFASMSFunc = orig })
	return &sent
}

const mfaPageWithPhone = `<html><body><form><input name="username"/><input name="Phone"/></form></body></html>`
const mfaPageWithoutPhone = `<html><body><form><input name="username"/></form></body></html>`

func createMFAPage(t *testing.T, html string) models.Page {
	sms := models.SMS{
		Name:           "MFA SMS",
		Provider:       "twilio",
		From:           "+15555555555",
		ProviderConfig: `{"account_sid": "sid", "auth_token": "token"}`,
		UserId:         1,
		TeamId:         defaultScope().TeamId,
	}
	if err := models.PostSMS(&sms); err != nil {
		t.Fatalf("error posting sms profile: %v", err)
	}
	p := models.Page{
		Name:               "MFA Page",
		HTML:               html,
		UserId:             1,
		TeamId:             defaultScope().TeamId,
		CaptureCredentials: true,
		EnableMFA:          true,
		MFASMSProfileId:    sms.Id,
		MFAInjectPage:      true,
	}
	if err := models.PostPage(&p); err != nil {
		t.Fatalf("error posting mfa page: %v", err)
	}
	return p
}

func createMFACampaign(t *testing.T, html string, targetPhone string) models.Campaign {
	p := createMFAPage(t, html)
	group := models.Group{Name: "MFA Group", UserId: 1, TeamId: defaultScope().TeamId}
	group.Targets = []models.Target{
		{BaseRecipient: models.BaseRecipient{Email: "mfa@example.com", FirstName: "Mfa", Phone: targetPhone}},
	}
	if err := models.PostGroup(&group); err != nil {
		t.Fatalf("error posting group: %v", err)
	}
	smtp, _ := models.GetSMTP(1, defaultScope())
	template, _ := models.GetTemplate(1, defaultScope())
	campaign := models.Campaign{Name: "MFA campaign"}
	campaign.UserId = 1
	campaign.TeamId = defaultScope().TeamId
	campaign.Template = template
	campaign.Page = p
	campaign.SMTP = smtp
	campaign.Groups = []models.Group{group}
	if err := models.PostCampaign(&campaign, defaultScope()); err != nil {
		t.Fatalf("error creating campaign: %v", err)
	}
	return campaign
}

func submitLandingPage(t *testing.T, ctx *testContext, rid string, form url.Values) string {
	resp, err := http.PostForm(fmt.Sprintf("%s/?%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid), form)
	if err != nil {
		t.Fatalf("error posting landing page: %v", err)
	}
	defer resp.Body.Close()
	body, _ := ioutil.ReadAll(resp.Body)
	return string(body)
}

// mfaSentPhones returns the number recorded on each "MFA Code Sent" event.
func mfaSentPhones(t *testing.T, campaignId int64) []string {
	phones := []string{}
	for _, e := range getCampaignEvents(t, campaignId) {
		if e.Message != models.EventMFACodeSent {
			continue
		}
		var details models.EventDetails
		if err := json.Unmarshal([]byte(e.Details), &details); err != nil {
			t.Fatalf("error decoding event details: %v", err)
		}
		phones = append(phones, details.Payload.Get("mfa_phone"))
	}
	return phones
}

func TestMFAFormPhoneIgnoredWithoutPhoneInput(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithoutPhone, "")
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}, "phone": {"+15550001111"}})

	if len(*sent) != 0 {
		t.Fatalf("expected no MFA SMS for a page without a phone input, got %v", *sent)
	}
	if phones := mfaSentPhones(t, campaign.Id); len(phones) != 0 {
		t.Fatalf("expected no MFA sent events, got %v", phones)
	}
}

func TestMFAFormPhoneUsedWithPhoneInput(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithPhone, "")
	rid := campaign.Results[0].RId

	body := submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}, "Phone": {"+15550001111"}})

	if len(*sent) != 1 || (*sent)[0].phone != "+15550001111" {
		t.Fatalf("expected one MFA SMS to the form phone, got %v", *sent)
	}
	if !strings.Contains(body, "mfa_code") {
		t.Fatalf("expected the MFA verification page, got %s", body)
	}
	phones := mfaSentPhones(t, campaign.Id)
	if len(phones) != 1 || phones[0] != "+15550001111" {
		t.Fatalf("expected one MFA sent event with the form phone, got %v", phones)
	}
}

func TestMFAStoredPhoneWinsOverFormPhone(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithPhone, "+15559990000")
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}, "Phone": {"+15550001111"}})

	if len(*sent) != 1 || (*sent)[0].phone != "+15559990000" {
		t.Fatalf("expected one MFA SMS to the stored phone, got %v", *sent)
	}
	phones := mfaSentPhones(t, campaign.Id)
	if len(phones) != 1 || phones[0] != "+15559990000" {
		t.Fatalf("expected one MFA sent event with the stored phone, got %v", phones)
	}
}

func TestMFAPhoneLockedPerRecipient(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithPhone, "")
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	body := submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550002222"}})
	if len(*sent) != 1 {
		t.Fatalf("expected the second number to be refused, got sends %v", *sent)
	}
	if strings.Contains(body, "mfa_code") {
		t.Fatalf("expected MFA to be skipped for a different number, got %s", body)
	}

	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	if len(*sent) != 2 || (*sent)[1].phone != "+15550001111" {
		t.Fatalf("expected a resend to the locked number, got %v", *sent)
	}
	phones := mfaSentPhones(t, campaign.Id)
	if len(phones) != 2 || phones[0] != "+15550001111" || phones[1] != "+15550001111" {
		t.Fatalf("expected two MFA sent events to the locked number, got %v", phones)
	}
}

func TestMFASendCapPerRecipient(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithoutPhone, "+15559990000")
	rid := campaign.Results[0].RId

	for i := 0; i < models.MaxMFASMSPerRecipient; i++ {
		submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}})
	}
	body := submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}})

	if len(*sent) != models.MaxMFASMSPerRecipient {
		t.Fatalf("expected %d MFA SMS, got %d", models.MaxMFASMSPerRecipient, len(*sent))
	}
	if !strings.Contains(body, "mfa_code") {
		t.Fatalf("expected the verification page after the cap, got %s", body)
	}
	if phones := mfaSentPhones(t, campaign.Id); len(phones) != models.MaxMFASMSPerRecipient {
		t.Fatalf("expected %d MFA sent events, got %v", models.MaxMFASMSPerRecipient, phones)
	}

	code, err := models.GetLatestMFACode(rid)
	if err != nil {
		t.Fatalf("error getting mfa code: %v", err)
	}
	submitLandingPage(t, ctx, rid, url.Values{"mfa_code": {code.Code}})
	verified, err := models.IsMFACodeVerified(rid)
	if err != nil || !verified {
		t.Fatalf("expected the last code to verify after the cap, got %v %v", verified, err)
	}
}

func TestMFAQueryStringPhoneIgnored(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithPhone, "")
	rid := campaign.Results[0].RId

	resp, err := http.PostForm(fmt.Sprintf("%s/?Phone=%%2B15550001111&%s=%s", ctx.phishServer.URL, models.RecipientParameter, rid), url.Values{"username": {"jdoe"}})
	if err != nil {
		t.Fatalf("error posting landing page: %v", err)
	}
	resp.Body.Close()

	if len(*sent) != 0 {
		t.Fatalf("expected a query string phone to be ignored, got %v", *sent)
	}
}

func TestMFAFailedSendKeepsPreviousCode(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithoutPhone, "+15559990000")
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}})
	if len(*sent) != 1 {
		t.Fatalf("expected one MFA SMS, got %v", *sent)
	}
	first, err := models.GetLatestMFACode(rid)
	if err != nil {
		t.Fatalf("error getting mfa code: %v", err)
	}

	sendMFASMSFunc = func(_ models.SMS, _ string, _ string, _ string) error {
		return fmt.Errorf("provider down")
	}
	submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}})

	latest, err := models.GetLatestMFACode(rid)
	if err != nil {
		t.Fatalf("error getting mfa code: %v", err)
	}
	if latest.Code != first.Code {
		t.Fatalf("expected the delivered code %s to stay valid after a failed send, got %s", first.Code, latest.Code)
	}
	if latest.SendCount != 2 {
		t.Fatalf("expected the failed send to count toward the cap, got %d", latest.SendCount)
	}
	if phones := mfaSentPhones(t, campaign.Id); len(phones) != 1 {
		t.Fatalf("expected one MFA sent event, got %v", phones)
	}
}

func createGenericMFACampaign(t *testing.T, budget int) models.Campaign {
	p := createMFAPage(t, mfaPageWithPhone)
	campaign := models.Campaign{Name: "Generic MFA campaign", Type: "generic", MFALinkBudget: budget}
	campaign.UserId = 1
	campaign.TeamId = defaultScope().TeamId
	campaign.Page = p
	if err := models.PostCampaign(&campaign, defaultScope()); err != nil {
		t.Fatalf("error creating generic campaign: %v", err)
	}
	return campaign
}

func mfaVerifiedCount(t *testing.T, campaignId int64) int {
	n := 0
	for _, e := range getCampaignEvents(t, campaignId) {
		if e.Message == models.EventMFACodeVerified {
			n++
		}
	}
	return n
}

func codeSentTo(sent []sentMFASMS, phone string) string {
	for _, s := range sent {
		if s.phone == phone {
			return regexp.MustCompile(`\d{6}`).FindString(s.message)
		}
	}
	return ""
}

func TestGenericMFATwoVisitorsVerify(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createGenericMFACampaign(t, 0)
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550002222"}})
	if len(*sent) != 2 || (*sent)[0].phone != "+15550001111" || (*sent)[1].phone != "+15550002222" {
		t.Fatalf("expected one SMS per number, got %v", *sent)
	}
	codeA := codeSentTo(*sent, "+15550001111")
	codeB := codeSentTo(*sent, "+15550002222")
	if codeA == "" || codeB == "" {
		t.Fatalf("could not read the codes from %v", *sent)
	}

	submitLandingPage(t, ctx, rid, url.Values{"mfa_code": {codeA}})
	submitLandingPage(t, ctx, rid, url.Values{"mfa_code": {codeB}})
	if n := mfaVerifiedCount(t, campaign.Id); n != 2 {
		t.Fatalf("expected two verification events, got %d", n)
	}
}

func TestGenericMFABudgetStopsSending(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createGenericMFACampaign(t, 1)
	rid := campaign.Results[0].RId

	first := submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	second := submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550002222"}})

	if len(*sent) != 1 || (*sent)[0].phone != "+15550001111" {
		t.Fatalf("expected only the first number to get an SMS, got %v", *sent)
	}
	if !strings.Contains(first, "mfa_code") {
		t.Fatalf("expected the MFA page for the first number, got %s", first)
	}
	if strings.Contains(second, "mfa_code") {
		t.Fatalf("expected the normal landing flow once the budget is reached, got %s", second)
	}
}

func TestGenericMFAPerNumberCap(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createGenericMFACampaign(t, 0)
	rid := campaign.Results[0].RId

	var body string
	for i := 0; i < models.MaxMFASMSPerRecipient+1; i++ {
		body = submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	}
	if len(*sent) != models.MaxMFASMSPerRecipient {
		t.Fatalf("expected %d SMS, got %d", models.MaxMFASMSPerRecipient, len(*sent))
	}
	if !strings.Contains(body, "mfa_code") {
		t.Fatalf("expected the verification page after the cap, got %s", body)
	}
}

func TestGenericMFANoPhoneField(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createGenericMFACampaign(t, 0)
	campaign.Page.HTML = mfaPageWithoutPhone
	if err := models.PutPage(&campaign.Page); err != nil {
		t.Fatalf("error updating page: %v", err)
	}
	rid := campaign.Results[0].RId

	body := submitLandingPage(t, ctx, rid, url.Values{"username": {"jdoe"}, "Phone": {"+15550001111"}})
	if len(*sent) != 0 {
		t.Fatalf("expected no SMS without a phone field, got %v", *sent)
	}
	if strings.Contains(body, "mfa_code") {
		t.Fatalf("expected MFA to be skipped, got %s", body)
	}
}

func TestEmailMFAUnaffectedByGenericBranch(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createMFACampaign(t, mfaPageWithPhone, "")
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	body := submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550002222"}})
	if len(*sent) != 1 {
		t.Fatalf("expected the second number to be refused, got %v", *sent)
	}
	if strings.Contains(body, "mfa_code") {
		t.Fatalf("expected MFA to be skipped for a different number, got %s", body)
	}
}

func TestGenericMFAFailedSendCounts(t *testing.T) {
	ctx := setupTest(t)
	defer tearDown(t, ctx)
	sent := stubMFASMS(t)
	campaign := createGenericMFACampaign(t, 0)
	rid := campaign.Results[0].RId

	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})
	code := codeSentTo(*sent, "+15550001111")
	sendMFASMSFunc = func(_ models.SMS, _ string, _ string, _ string) error {
		return fmt.Errorf("provider down")
	}
	submitLandingPage(t, ctx, rid, url.Values{"Phone": {"+15550001111"}})

	submitLandingPage(t, ctx, rid, url.Values{"mfa_code": {code}})
	if n := mfaVerifiedCount(t, campaign.Id); n != 1 {
		t.Fatalf("expected the first code to stay valid, got %d verifications", n)
	}
	r, err := models.GetResult(rid)
	if err != nil {
		t.Fatalf("error getting result: %v", err)
	}
	if r.MFALinkSent != 2 {
		t.Fatalf("expected the failed send to count toward the budget, got %d", r.MFALinkSent)
	}
}

func TestPhishingServerStartReturnsAfterShutdown(t *testing.T) {
	ps := NewPhishingServer(config.PhishServer{ListenURL: "127.0.0.1:0"})
	done := make(chan struct{})
	go func() {
		ps.Start()
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	if err := ps.Shutdown(); err != nil {
		t.Fatalf("unexpected shutdown error: %v", err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after Shutdown")
	}
}
