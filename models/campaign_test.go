package models

import (
	"encoding/json"
	"fmt"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/gophish/gophish/crypto"
	"github.com/jinzhu/gorm"
	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestGenerateSendDate(c *check.C) {
	campaign := s.createCampaignDependencies(c)
	// Test that if no launch date is provided, the campaign's creation date
	// is used.
	err := PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(campaign.LaunchDate, check.Equals, campaign.CreatedDate)

	// For comparing the dates, we need to fetch the campaign again. This is
	// to solve an issue where the campaign object right now has time down to
	// the microsecond, while in MySQL it's rounded down to the second.
	campaign, _ = GetCampaign(campaign.Id, s.scope())

	ms, err := GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	for _, m := range ms {
		c.Assert(m.SendDate, check.Equals, campaign.CreatedDate)
	}

	// Test that if no send date is provided, all the emails are sent at the
	// campaign's launch date
	campaign = s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	err = PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)

	campaign, _ = GetCampaign(campaign.Id, s.scope())

	ms, err = GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	for _, m := range ms {
		c.Assert(m.SendDate, check.Equals, campaign.LaunchDate)
	}

	// Finally, test that if a send date is provided, the emails are staggered
	// correctly.
	campaign = s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	campaign.SendByDate = campaign.LaunchDate.Add(2 * time.Minute)
	err = PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)

	campaign, _ = GetCampaign(campaign.Id, s.scope())

	ms, err = GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	sendingOffset := 2 / float64(len(ms))
	for i, m := range ms {
		expectedOffset := int(sendingOffset * float64(i))
		expectedDate := campaign.LaunchDate.Add(time.Duration(expectedOffset) * time.Minute)
		c.Assert(m.SendDate, check.Equals, expectedDate)
	}
}

func (s *ModelsSuite) TestCampaignDateValidation(c *check.C) {
	campaign := s.createCampaignDependencies(c)
	// If both are zero, then the campaign should start immediately with no
	// send by date
	err := campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// If the launch date is specified, then the send date is optional
	campaign = s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	err = campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// If the send date is greater than the launch date, then there's no
	//problem
	campaign = s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	campaign.SendByDate = campaign.LaunchDate.Add(1 * time.Minute)
	err = campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// If the send date is less than the launch date, then there's an issue
	campaign = s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	campaign.SendByDate = campaign.LaunchDate.Add(-1 * time.Minute)
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrInvalidSendByDate)
}

func (s *ModelsSuite) TestCampaignURLPlaceholderValidation(c *check.C) {
	for _, u := range []string{"https://[DOMAIN]/login", "https://login.example.com/x?src=https://[DOMAIN]/doc"} {
		campaign := s.createCampaignDependencies(c)
		campaign.URL = u
		c.Assert(campaign.Validate(), check.Equals, ErrURLPlaceholder)
	}
	// Real domains, IPv6 hosts and template tags are fine
	for _, u := range []string{"https://login.example.com/common/oauth2?x=1", "http://[::1]:8080/", "https://example.com/{{.RId}}"} {
		campaign := s.createCampaignDependencies(c)
		campaign.URL = u
		c.Assert(campaign.Validate(), check.Equals, nil)
	}
}

func (s *ModelsSuite) TestSMSCampaignValidation(c *check.C) {
	// Test that an SMS campaign with valid phone numbers passes validation
	campaign := s.createSMSCampaignDependencies(c)
	err := campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// Test that an SMS campaign with missing phone numbers fails validation
	campaign = s.createSMSCampaignDependencies(c)
	// Create a group with targets that don't have phone numbers
	group := Group{Name: "Test Invalid SMS Group"}
	group.Targets = []Target{
		Target{BaseRecipient: BaseRecipient{Email: "test1@example.com", FirstName: "First", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test2@example.com", FirstName: "Second", LastName: "Example"}},
	}
	group.UserId = 1
	group.TeamId = s.scope().TeamId
	c.Assert(PostGroup(&group), check.Equals, nil)
	campaign.Groups = []Group{group}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrInvalidTargetType)
}

func (s *ModelsSuite) TestLaunchCampaignMaillogStatus(c *check.C) {
	// For the first test, ensure that campaigns created with the zero date
	// (and therefore are set to launch immediately) have maillogs that are
	// locked to prevent race conditions.
	campaign := s.createCampaign(c)
	ms, err := GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	for _, m := range ms {
		c.Assert(m.Processing, check.Equals, true)
	}

	// Next, verify that campaigns scheduled in the future do not lock the
	// maillogs so that they can be picked up by the background worker.
	campaign = s.createCampaignDependencies(c)
	campaign.Name = "New Campaign"
	campaign.LaunchDate = time.Now().Add(1 * time.Hour)
	c.Assert(PostCampaign(&campaign, s.scope()), check.Equals, nil)
	ms, err = GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	for _, m := range ms {
		c.Assert(m.Processing, check.Equals, false)
	}
}

func (s *ModelsSuite) TestLaunchSMSCampaignSMSlogStatus(c *check.C) {
	// For the first test, ensure that SMS campaigns created with the zero date
	// (and therefore are set to launch immediately) have smslogs that are
	// locked to prevent race conditions.
	campaign := s.createSMSCampaign(c)
	ms, err := GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	for _, m := range ms {
		c.Assert(m.Processing, check.Equals, true)
	}

	// Next, verify that SMS campaigns scheduled in the future do not lock the
	// smslogs so that they can be picked up by the background worker.
	campaign = s.createSMSCampaignDependencies(c)
	campaign.Name = "New SMS Campaign"
	campaign.LaunchDate = time.Now().Add(1 * time.Hour)
	c.Assert(PostCampaign(&campaign, s.scope()), check.Equals, nil)
	ms, err = GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	for _, m := range ms {
		c.Assert(m.Processing, check.Equals, false)
	}
}

func (s *ModelsSuite) TestDeleteCampaignAlsoDeletesMailLogs(c *check.C) {
	campaign := s.createCampaign(c)
	ms, err := GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, len(campaign.Results))

	err = DeleteCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	ms, err = GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, 0)
}

func (s *ModelsSuite) TestDeleteSMSCampaignAlsoDeletesSMSLogs(c *check.C) {
	campaign := s.createSMSCampaign(c)
	ms, err := GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, len(campaign.Results))

	err = DeleteCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)

	ms, err = GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, 0)
}

func (s *ModelsSuite) TestCompleteCampaignAlsoDeletesMailLogs(c *check.C) {
	campaign := s.createCampaign(c)
	ms, err := GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, len(campaign.Results))

	err = CompleteCampaign(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	ms, err = GetMailLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, 0)
}

func (s *ModelsSuite) TestCompleteSMSCampaignAlsoDeletesSMSLogs(c *check.C) {
	campaign := s.createSMSCampaign(c)
	ms, err := GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, len(campaign.Results))

	err = CompleteCampaign(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	ms, err = GetSMSLogsByCampaign(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ms), check.Equals, 0)
}

func (s *ModelsSuite) TestCampaignGetResults(c *check.C) {
	campaign := s.createCampaign(c)
	got, err := GetCampaign(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(campaign.Results), check.Equals, len(got.Results))
}

func (s *ModelsSuite) TestCampaignNewFields(c *check.C) {
	// Test new campaign fields: URLParam, QRSize, HTTPAuth
	campaign := s.createCampaignDependencies(c)
	campaign.URLParam = "custom_param"
	campaign.QRSize = "256x256"
	campaign.HTTPAuth = true

	err := PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)

	// Fetch the campaign and verify the new fields are saved
	saved, err := GetCampaign(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(saved.URLParam, check.Equals, "custom_param")
	c.Assert(saved.QRSize, check.Equals, "256x256")
	c.Assert(saved.HTTPAuth, check.Equals, true)
}

func (s *ModelsSuite) TestCampaignDefaultURLParam(c *check.C) {
	// Test that URLParam defaults to "rid" when empty
	campaign := s.createCampaignDependencies(c)
	// Don't set URLParam, should default to "rid"

	err := PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)

	// The RecipientParameter should be set to "rid" by default
	c.Assert(RecipientParameter, check.Equals, "rid")
}

func (s *ModelsSuite) TestCampaignSendOrderNotRandomized(c *check.C) {
	// With RandomizeSendOrder left at its default (false), recipients must
	// be scheduled in exactly the order they appear in the group's targets.
	campaign := s.createCampaignDependencies(c)
	campaign.LaunchDate = time.Now().UTC()
	campaign.SendByDate = campaign.LaunchDate.Add(4 * time.Minute)

	err := PostCampaign(&campaign, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(campaign.Results), check.Equals, 4)

	expectedOrder := []string{"test1@example.com", "test2@example.com", "test3@example.com", "test4@example.com"}
	for i, r := range campaign.Results {
		c.Assert(r.Email, check.Equals, expectedOrder[i])
	}

	// The send dates should be staggered in the same, non-decreasing order.
	for i := 1; i < len(campaign.Results); i++ {
		c.Assert(campaign.Results[i].SendDate.Before(campaign.Results[i-1].SendDate), check.Equals, false)
	}
}

func (s *ModelsSuite) TestCampaignRandomizeSendOrder(c *check.C) {
	// With RandomizeSendOrder enabled, the recipient -> send date mapping
	// should not always follow the group's target order across multiple
	// campaigns using the same targets.
	baselineOrder := []string{"test1@example.com", "test2@example.com", "test3@example.com", "test4@example.com"}

	sawDifferentOrder := false
	for i := 0; i < 25 && !sawDifferentOrder; i++ {
		campaign := s.createCampaignDependencies(c)
		campaign.RandomizeSendOrder = true
		campaign.LaunchDate = time.Now().UTC()
		campaign.SendByDate = campaign.LaunchDate.Add(4 * time.Minute)

		err := PostCampaign(&campaign, s.scope())
		c.Assert(err, check.Equals, nil)
		c.Assert(len(campaign.Results), check.Equals, 4)

		for j, r := range campaign.Results {
			if r.Email != baselineOrder[j] {
				sawDifferentOrder = true
				break
			}
		}
	}
	c.Assert(sawDifferentOrder, check.Equals, true)
}

func (s *ModelsSuite) TestGetCampaignMailContext(c *check.C) {
	// Test the GetCampaignMailContext function
	campaign := s.createCampaign(c)

	mailContext, err := GetCampaignMailContext(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(mailContext.Id, check.Equals, campaign.Id)
	c.Assert(mailContext.Name, check.Equals, campaign.Name)
	c.Assert(mailContext.Template.Name, check.Equals, campaign.Template.Name)
	c.Assert(mailContext.SMTP.Name, check.Equals, campaign.SMTP.Name)
}

func (s *ModelsSuite) TestGetCampaignSMSContext(c *check.C) {
	// Test the GetCampaignSMSContext function
	campaign := s.createSMSCampaign(c)

	smsContext, err := GetCampaignSMSContext(campaign.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(smsContext.Id, check.Equals, campaign.Id)
	c.Assert(smsContext.Name, check.Equals, campaign.Name)
	c.Assert(smsContext.SMSTemplate.Name, check.Equals, "Test SMS Template")
	c.Assert(smsContext.SMS.Name, check.Equals, "Test SMS Profile")
}

func (s *ModelsSuite) TestGetCampaignMailContextWithSMSCampaign(c *check.C) {
	// Test that GetCampaignMailContext returns error for SMS campaigns
	campaign := s.createSMSCampaign(c)

	_, err := GetCampaignMailContext(campaign.Id, s.scope())
	c.Assert(err, check.NotNil)
	c.Assert(err.Error(), check.Equals, "attempted to get email context for an SMS campaign")
}

func (s *ModelsSuite) TestGetCampaignSMSContextWithEmailCampaign(c *check.C) {
	// Test that GetCampaignSMSContext returns error for email campaigns
	campaign := s.createCampaign(c)

	_, err := GetCampaignSMSContext(campaign.Id, s.scope())
	c.Assert(err, check.NotNil)
	c.Assert(err.Error(), check.Equals, "attempted to get SMS context for a non-SMS campaign")
}

func (s *ModelsSuite) TestCampaignValidateEmailType(c *check.C) {
	// Test email campaign validation
	campaign := s.createCampaignDependencies(c)
	campaign.Type = "email" // Explicitly set type

	err := campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// Test missing template
	campaign.Template = Template{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrTemplateNotSpecified)

	// Reset template and test missing page
	campaign.Template.Name = "Test Template"
	campaign.Page = Page{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrPageNotSpecified)

	// Reset page and test missing SMTP
	campaign.Page.Name = "Test Page"
	campaign.SMTP = SMTP{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrSMTPNotSpecified)
}

func (s *ModelsSuite) TestCampaignValidateSMSType(c *check.C) {
	// Test SMS campaign validation
	campaign := s.createSMSCampaignDependencies(c)

	err := campaign.Validate()
	c.Assert(err, check.Equals, nil)

	// Test missing SMS template
	campaign.SMSTemplate = SMSTemplate{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrSMSTemplateNotSpecified)

	// Reset SMS template and test missing page
	campaign.SMSTemplate.Name = "Test SMS Template"
	campaign.Page = Page{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrPageNotSpecified)

	// Reset page and test missing SMS profile
	campaign.Page.Name = "Test Page"
	campaign.SMS = SMS{}
	err = campaign.Validate()
	c.Assert(err, check.Equals, ErrSMSNotSpecified)
}

func setupCampaignDependencies(b *testing.B, size int) Campaign {
	group := Group{Name: "Test Group"}
	// Create a large group of 5000 members
	for i := 0; i < size; i++ {
		group.Targets = append(group.Targets, Target{BaseRecipient: BaseRecipient{Email: fmt.Sprintf("test%d@example.com", i), FirstName: "User", LastName: fmt.Sprintf("%d", i)}})
	}
	group.UserId = 1
	group.TeamId = defaultScope().TeamId
	err := PostGroup(&group)
	if err != nil {
		b.Fatalf("error posting group: %v", err)
	}

	// Add a template
	template := Template{Name: "Test Template"}
	template.Subject = "{{.RId}} - Subject"
	template.Text = "{{.RId}} - Text"
	template.HTML = "{{.RId}} - HTML"
	template.UserId = 1
	template.TeamId = defaultScope().TeamId
	err = PostTemplate(&template)
	if err != nil {
		b.Fatalf("error posting template: %v", err)
	}

	// Add a landing page
	p := Page{Name: "Test Page"}
	p.HTML = "<html>Test</html>"
	p.UserId = 1
	p.TeamId = defaultScope().TeamId
	err = PostPage(&p)
	if err != nil {
		b.Fatalf("error posting page: %v", err)
	}

	// Add a sending profile
	smtp := SMTP{Name: "Test Page"}
	smtp.UserId = 1
	smtp.TeamId = defaultScope().TeamId
	smtp.Host = "example.com"
	smtp.FromAddress = "test@test.com"
	err = PostSMTP(&smtp)
	if err != nil {
		b.Fatalf("error posting smtp: %v", err)
	}
	return Campaign{Name: "Test campaign", UserId: 1, TeamId: defaultScope().TeamId, Template: template, Page: p, SMTP: smtp, Groups: []Group{group}}
}

// setupCampaign sets up the campaign dependencies as well as posting the
// actual campaign
func setupCampaign(b *testing.B, size int) Campaign {
	campaign := setupCampaignDependencies(b, size)
	PostCampaign(&campaign, defaultScope())
	return campaign
}

func BenchmarkCampaign100(b *testing.B) {
	setupBenchmark(b)
	deps := setupCampaignDependencies(b, 100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		campaign := deps

		b.StartTimer()
		err := PostCampaign(&campaign, defaultScope())
		if err != nil {
			b.Fatalf("error posting campaign: %v", err)
		}
		b.StopTimer()
		db.Delete(Result{})
		db.Delete(MailLog{})
		db.Delete(Campaign{})
	}
	tearDownBenchmark(b)
}

func BenchmarkCampaign1000(b *testing.B) {
	setupBenchmark(b)
	deps := setupCampaignDependencies(b, 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		campaign := deps

		b.StartTimer()
		err := PostCampaign(&campaign, defaultScope())
		if err != nil {
			b.Fatalf("error posting campaign: %v", err)
		}
		b.StopTimer()
		db.Delete(Result{})
		db.Delete(MailLog{})
		db.Delete(Campaign{})
	}
	tearDownBenchmark(b)
}

func BenchmarkCampaign10000(b *testing.B) {
	setupBenchmark(b)
	deps := setupCampaignDependencies(b, 10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		campaign := deps

		b.StartTimer()
		err := PostCampaign(&campaign, defaultScope())
		if err != nil {
			b.Fatalf("error posting campaign: %v", err)
		}
		b.StopTimer()
		db.Delete(Result{})
		db.Delete(MailLog{})
		db.Delete(Campaign{})
	}
	tearDownBenchmark(b)
}

func BenchmarkGetCampaign100(b *testing.B) {
	setupBenchmark(b)
	campaign := setupCampaign(b, 100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := GetCampaign(campaign.Id, defaultScope())
		if err != nil {
			b.Fatalf("error getting campaign: %v", err)
		}
	}
	tearDownBenchmark(b)
}

func BenchmarkGetCampaign1000(b *testing.B) {
	setupBenchmark(b)
	campaign := setupCampaign(b, 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := GetCampaign(campaign.Id, defaultScope())
		if err != nil {
			b.Fatalf("error getting campaign: %v", err)
		}
	}
	tearDownBenchmark(b)
}

func BenchmarkGetCampaign5000(b *testing.B) {
	setupBenchmark(b)
	campaign := setupCampaign(b, 5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := GetCampaign(campaign.Id, defaultScope())
		if err != nil {
			b.Fatalf("error getting campaign: %v", err)
		}
	}
	tearDownBenchmark(b)
}

func BenchmarkGetCampaign10000(b *testing.B) {
	setupBenchmark(b)
	campaign := setupCampaign(b, 10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := GetCampaign(campaign.Id, defaultScope())
		if err != nil {
			b.Fatalf("error getting campaign: %v", err)
		}
	}
	tearDownBenchmark(b)
}

// TestCampaignStatsCountsAttachmentOpened pins that an Attachment Opened event
// is counted in OpenedAttachment and implies OpenedEmail.
func (s *ModelsSuite) TestCampaignStatsCountsAttachmentOpened(c *check.C) {
	campaign := s.createCampaign(c)
	result := campaign.Results[0]
	err := AddEvent(&Event{Email: result.Email, Message: EventAttachmentOpened}, campaign.Id)
	c.Assert(err, check.Equals, nil)

	stats, err := getCampaignStats(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(stats.OpenedAttachment, check.Equals, int64(1))
	c.Assert(stats.OpenedEmail, check.Equals, int64(1)) // implies opened
}

// TestCampaignStatsCountsMacroExecuted pins that a Macro Executed event is
// counted in MacroExecuted and implies both an attachment open and an email
// open, but not a click.
func (s *ModelsSuite) TestCampaignStatsCountsMacroExecuted(c *check.C) {
	campaign := s.createCampaign(c)
	result := campaign.Results[0]
	err := AddEvent(&Event{Email: result.Email, Message: EventMacroExecuted}, campaign.Id)
	c.Assert(err, check.Equals, nil)

	stats, err := getCampaignStats(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(stats.MacroExecuted, check.Equals, int64(1))
	c.Assert(stats.OpenedAttachment, check.Equals, int64(1))
	c.Assert(stats.OpenedEmail, check.Equals, int64(1))
	c.Assert(stats.ClickedLink, check.Equals, int64(0))
}

// TestGetCampaignStatsRegression pins the behavior of getCampaignStats so the
// refactor that extracts buildRecipientStats cannot silently change it.
func (s *ModelsSuite) TestGetCampaignStatsRegression(c *check.C) {
	campaign := s.createCampaign(c)

	// One recipient submits data. This must imply clicked and opened via the
	// logical backfill, even though no open or click event was recorded.
	err := AddEvent(&Event{Email: "test1@example.com", Message: EventSent}, campaign.Id)
	c.Assert(err, check.Equals, nil)
	err = AddEvent(&Event{Email: "test1@example.com", Message: EventDataSubmit}, campaign.Id)
	c.Assert(err, check.Equals, nil)

	// A second recipient only opens.
	err = AddEvent(&Event{Email: "test2@example.com", Message: EventSent}, campaign.Id)
	c.Assert(err, check.Equals, nil)
	err = AddEvent(&Event{Email: "test2@example.com", Message: EventOpened}, campaign.Id)
	c.Assert(err, check.Equals, nil)

	// Duplicate events for the same recipient must not double-count.
	err = AddEvent(&Event{Email: "test2@example.com", Message: EventOpened}, campaign.Id)
	c.Assert(err, check.Equals, nil)

	stats, err := getCampaignStats(campaign.Id)
	c.Assert(err, check.Equals, nil)

	c.Assert(stats.Total, check.Equals, int64(4)) // 4 targets from createCampaignDependencies
	c.Assert(stats.EmailsSent, check.Equals, int64(2))
	c.Assert(stats.OpenedEmail, check.Equals, int64(2)) // test2 opened, test1 backfilled
	c.Assert(stats.ClickedLink, check.Equals, int64(1)) // test1 backfilled from submit
	c.Assert(stats.SubmittedData, check.Equals, int64(1))
	c.Assert(stats.EmailReported, check.Equals, int64(0))
}

// TestCampaignStatsSMSWithEmailAndPhone pins that an SMS target with both an
// email and a phone counts as one recipient: its events (recorded against the
// phone) and its result row (keyed by the email) are merged.
func (s *ModelsSuite) TestCampaignStatsSMSWithEmailAndPhone(c *check.C) {
	campaign := s.createSMSCampaign(c)
	addPeopleEvents(c, campaign.Id, "+15551234567", EventSMSSent, EventClicked)
	addPeopleEvents(c, campaign.Id, "+15552345678", EventSMSSent)
	c.Assert(db.Model(&Result{}).Where("campaign_id = ? AND email = ?", campaign.Id, "test2@example.com").
		Update("reported", true).Error, check.Equals, nil)

	recipients, total, err := buildRecipientStats(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(total, check.Equals, int64(4))
	c.Assert(len(recipients), check.Equals, 4)
	c.Assert(recipients["test1@example.com"]["sent"], check.Equals, true)
	c.Assert(recipients["test1@example.com"]["clicked"], check.Equals, true)
	c.Assert(recipients["test2@example.com"]["sent"], check.Equals, true)
	c.Assert(recipients["test2@example.com"]["reported"], check.Equals, true)

	stats, err := getCampaignStats(campaign.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(stats.Total, check.Equals, int64(4))
	c.Assert(stats.EmailsSent, check.Equals, int64(2))
	c.Assert(stats.ClickedLink, check.Equals, int64(1))
	c.Assert(stats.OpenedEmail, check.Equals, int64(1))
	c.Assert(stats.EmailReported, check.Equals, int64(1))
}

func (s *ModelsSuite) TestEventDetailsRoundTripsMessage(c *check.C) {
	details := EventDetails{
		Message: NewMessageContent("I sent my password", "<p>I sent my password</p>",
			textproto.MIMEHeader{"Subject": []string{"Re: Payroll"}}),
	}
	encoded, err := json.Marshal(details)
	c.Assert(err, check.Equals, nil)

	decoded := EventDetails{}
	c.Assert(json.Unmarshal(encoded, &decoded), check.Equals, nil)
	c.Assert(decoded.Message, check.NotNil)
	c.Assert(decoded.Message.Text, check.Equals, "I sent my password")
	c.Assert(decoded.Message.Headers, check.HasLen, 1)
	c.Assert(decoded.Message.Headers[0].Name, check.Equals, "Subject")
	c.Assert(decoded.Message.Headers[0].Value, check.Equals, "Re: Payroll")
}

// Events without captured content must serialize exactly as before.
func (s *ModelsSuite) TestEventDetailsOmitsAbsentMessage(c *check.C) {
	encoded, err := json.Marshal(EventDetails{})
	c.Assert(err, check.Equals, nil)
	c.Assert(strings.Contains(string(encoded), "message"), check.Equals, false)
}

func (s *ModelsSuite) TestGetRepliesScopedToUser(c *check.C) {
	replies, err := GetReplies(s.scope(), 0, 100)
	c.Assert(err, check.Equals, nil)
	for _, r := range replies {
		campaign, cerr := GetCampaign(r.CampaignId, s.scope())
		c.Assert(cerr, check.Equals, nil)
		c.Assert(campaign.UserId, check.Equals, int64(1))
	}
}

// GetReplies scans raw rows, which bypasses the Event AfterFind hook, so it has
// to decrypt details itself. This asserts captured content survives that path.
func (s *ModelsSuite) TestGetRepliesReturnsDecryptedMessage(c *check.C) {
	campaign := s.createCampaign(c)
	result := campaign.Results[0]
	details := EventDetails{
		Message: NewMessageContent("I sent my password", "<p>I sent my password</p>",
			textproto.MIMEHeader{"Message-Id": []string{"<abc@corp.com>"}}),
	}
	c.Assert(result.HandleEmailReply(details), check.Equals, nil)

	replies, err := GetReplies(s.scope(), campaign.Id, 100)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(replies), check.Equals, 1)
	c.Assert(replies[0].CampaignName, check.Equals, campaign.Name)
	c.Assert(replies[0].Email, check.Equals, result.Email)
	c.Assert(replies[0].Message, check.NotNil)
	c.Assert(replies[0].Message.Text, check.Equals, "I sent my password")
	c.Assert(replies[0].Message.Headers, check.HasLen, 1)
	c.Assert(replies[0].Message.Headers[0].Value, check.Equals, "<abc@corp.com>")
}

// Event.Details is serialized to the admin UI as `details`, so a blob that
// cannot be decrypted must never survive the read as ciphertext. Failing open
// would put ENC:v1: strings straight into campaign results.
func (s *ModelsSuite) TestEventDetailsNeverExposesCiphertext(c *check.C) {
	campaign := s.createCampaign(c)
	c.Assert(AddEvent(&Event{Email: "test@example.com", Message: EventSent, Details: "{}"}, campaign.Id), check.Equals, nil)

	// Simulate a row we cannot read back: wrong key, rotated key, corrupt value.
	// Written via a raw update so BeforeSave does not normalize it.
	err := db.Table("events").Where("campaign_id = ?", campaign.Id).
		Update("details", crypto.EncryptedPrefix+"not-a-valid-payload").Error
	c.Assert(err, check.Equals, nil)

	events := []Event{}
	c.Assert(db.Where("campaign_id = ?", campaign.Id).Find(&events).Error, check.Equals, nil)
	c.Assert(len(events) > 0, check.Equals, true)
	for _, e := range events {
		c.Assert(strings.HasPrefix(e.Details, crypto.EncryptedPrefix), check.Equals, false)
	}
}

// The same guarantee as above, held at the GetReplies boundary. This is the
// path that actually reaches the Replies tab, and it reads events differently
// from the rest of the codebase, so it is pinned separately.
func (s *ModelsSuite) TestGetRepliesNeverExposesCiphertext(c *check.C) {
	campaign := s.createCampaign(c)
	result := campaign.Results[0]
	details := EventDetails{Message: NewMessageContent("secret reply", "", nil)}
	c.Assert(result.HandleEmailReply(details), check.Equals, nil)

	err := db.Table("events").Where("campaign_id = ? AND message = ?", campaign.Id, EventReplied).
		Update("details", crypto.EncryptedPrefix+"not-a-valid-payload").Error
	c.Assert(err, check.Equals, nil)

	replies, err := GetReplies(s.scope(), campaign.Id, 100)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(replies), check.Equals, 1)
	// The row is still listed, but carries no unreadable content.
	c.Assert(replies[0].Message, check.IsNil)
}

func (s *ModelsSuite) TestApplyRecipientImplications(c *check.C) {
	cases := []struct {
		name string
		in   []string
		want []string
		not  []string
	}{
		{"submitted", []string{"submitted_data"}, []string{"clicked", "opened"}, nil},
		{"macro", []string{"macro_executed"}, []string{"attachment_opened", "opened"}, nil},
		{"replied", []string{"replied"}, []string{"opened"}, nil},
		{"reported", []string{"reported"}, nil, []string{"opened"}},
	}
	for _, tc := range cases {
		f := newRecipientFlags()
		for _, k := range tc.in {
			f[k] = true
		}
		applyRecipientImplications(f)
		for _, k := range tc.want {
			c.Assert(f[k], check.Equals, true, check.Commentf("%s: %s", tc.name, k))
		}
		for _, k := range tc.not {
			c.Assert(f[k], check.Equals, false, check.Commentf("%s: %s", tc.name, k))
		}
	}
}

func (s *ModelsSuite) postSecondTemplate(ch *check.C, sc Scope) Template {
	t := Template{Name: "Test Template second", Subject: "second", Text: "second", UserId: sc.UserId, TeamId: sc.TeamId}
	ch.Assert(PostTemplate(&t), check.Equals, nil)
	s.legacyName(ch, "templates", t.Id, "Test Template")
	return t
}

func (s *ModelsSuite) TestPostCampaignUsesTemplateId(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	second := s.postSecondTemplate(ch, s.scope())
	c.Template = Template{Id: second.Id}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	ch.Assert(c.TemplateId, check.Equals, second.Id)
}

func (s *ModelsSuite) TestPostCampaignAmbiguousNameRefused(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	s.postSecondTemplate(ch, s.scope())
	c.Template = Template{Name: "Test Template"}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestPostCampaignByUniqueNames(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	want := c.Template.Id
	c.Template = Template{Name: c.Template.Name}
	c.Page = Page{Name: c.Page.Name}
	c.SMTP = SMTP{Name: c.SMTP.Name}
	c.Groups = []Group{{Name: c.Groups[0].Name}}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	ch.Assert(c.TemplateId, check.Equals, want)
}

func (s *ModelsSuite) TestPostCampaignOtherTeamsNameNotFound(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	b := s.newTeamScope(ch, "B")
	other := Template{Name: "Only Team B", Subject: "x", Text: "x", UserId: b.UserId, TeamId: b.TeamId}
	ch.Assert(PostTemplate(&other), check.Equals, nil)
	c.Template = Template{Name: other.Name}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, ErrTemplateNotFound)
}

func (s *ModelsSuite) TestPostCampaignNoIdNoNameRefused(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	c.Template = Template{}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, ErrTemplateNotSpecified)
}

func (s *ModelsSuite) TestPostCampaignAmbiguousGroupNameRefused(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	dup := Group{Name: "Test Group other", UserId: 1, TeamId: s.scope().TeamId}
	dup.Targets = []Target{{BaseRecipient: BaseRecipient{Email: "dup@example.com"}}}
	ch.Assert(PostGroup(&dup), check.Equals, nil)
	s.legacyName(ch, "groups", dup.Id, "Test Group")
	c.Groups = []Group{{Name: "Test Group"}}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestPostCampaignOtherTeamsTemplateIdRefused(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	other := s.postSecondTemplate(ch, s.newTeamScope(ch, "B"))
	c.Template = Template{Id: other.Id}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, ErrTemplateNotFound)
}

func (s *ModelsSuite) TestPostCampaignGroupById(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	second := Group{Name: "Test Group other", UserId: 1, TeamId: s.scope().TeamId}
	second.Targets = []Target{{BaseRecipient: BaseRecipient{Email: "only@example.com", FirstName: "Only", LastName: "One"}}}
	ch.Assert(PostGroup(&second), check.Equals, nil)
	s.legacyName(ch, "groups", second.Id, "Test Group")
	c.Groups = []Group{{Id: second.Id}}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	got, err := GetCampaign(c.Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(len(got.Results), check.Equals, 1)
}

func (s *ModelsSuite) TestPostGenericCampaignPageById(ch *check.C) {
	p1 := Page{Name: "Test Page", HTML: "<html>one</html>", UserId: 1, TeamId: s.scope().TeamId}
	ch.Assert(PostPage(&p1), check.Equals, nil)
	p2 := Page{Name: "Test Page two", HTML: "<html>two</html>", UserId: 1, TeamId: s.scope().TeamId}
	ch.Assert(PostPage(&p2), check.Equals, nil)
	s.legacyName(ch, "pages", p2.Id, "Test Page")
	c := Campaign{Name: "Generic", Type: "generic", UserId: 1, TeamId: s.scope().TeamId, Page: Page{Id: p2.Id}}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	ch.Assert(c.PageId, check.Equals, p2.Id)
}

func (s *ModelsSuite) TestPostCampaignRecordsGroups(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	gs, err := GetCampaignGroups(c.Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(gs, check.HasLen, 1)
	ch.Assert(gs[0].Id, check.Equals, c.Groups[0].Id)
	ch.Assert(gs[0].Name, check.Equals, c.Groups[0].Name)
}

func (s *ModelsSuite) TestGetCampaignGroupsOtherTeam(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	gs, err := GetCampaignGroups(c.Id, s.newTeamScope(ch, "B"))
	ch.Assert(err, check.Equals, nil)
	ch.Assert(gs, check.HasLen, 0)
}

func (s *ModelsSuite) TestPostCampaignSetRecordsGroups(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	cs := CampaignSet{Name: "Groups Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.Campaigns = []Campaign{c}
	ch.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)
	gs, err := GetCampaignGroups(cs.Campaigns[0].Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(gs, check.HasLen, 1)
	ch.Assert(gs[0].Id, check.Equals, c.Groups[0].Id)
}

func (s *ModelsSuite) TestDeleteCampaignRemovesGroups(ch *check.C) {
	c := s.createCampaignDependencies(ch)
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	ch.Assert(DeleteCampaign(c.Id), check.Equals, nil)
	var n int
	ch.Assert(db.Table("campaign_groups").Where("campaign_id = ?", c.Id).Count(&n).Error, check.Equals, nil)
	ch.Assert(n, check.Equals, 0)
}

func (s *ModelsSuite) TestCampaignTeamIsolation(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	c := s.createScopedCampaignDependencies(ch, a)
	ch.Assert(PostCampaign(&c, a), check.IsNil)

	cs, err := GetCampaigns(b)
	ch.Assert(err, check.IsNil)
	ch.Assert(cs, check.HasLen, 0)
	sums, err := GetCampaignSummaries(b)
	ch.Assert(err, check.IsNil)
	ch.Assert(sums.Total, check.Equals, int64(0))
	_, err = GetCampaign(c.Id, b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetCampaignSummary(c.Id, b)
	ch.Assert(err, check.NotNil)
	_, err = GetCampaignResults(c.Id, b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetCampaignMailContext(c.Id, b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	ch.Assert(CompleteCampaign(c.Id, b), check.Equals, gorm.ErrRecordNotFound)
	n, err := DeleteCampaigns([]int64{c.Id}, b)
	ch.Assert(err, check.IsNil)
	ch.Assert(n, check.Equals, 0)

	got, err := GetCampaign(c.Id, a)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.Status, check.Equals, CampaignInProgress)
	ch.Assert(got.Results, check.HasLen, 4)
}

func (s *ModelsSuite) TestCampaignSharedInTeam(ch *check.C) {
	x := s.newTeamScope(ch, "A")
	y := s.newMemberScope(ch, x.TeamId, "Y")
	c := s.createScopedCampaignDependencies(ch, x)
	ch.Assert(PostCampaign(&c, x), check.IsNil)

	cs, err := GetCampaigns(y)
	ch.Assert(err, check.IsNil)
	ch.Assert(cs, check.HasLen, 1)
	got, err := GetCampaign(c.Id, y)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.UserId, check.Equals, x.UserId)
	ch.Assert(CompleteCampaign(c.Id, y), check.IsNil)

	again, err := GetCampaign(c.Id, x)
	ch.Assert(err, check.IsNil)
	ch.Assert(again.Status, check.Equals, CampaignComplete)
}

func (s *ModelsSuite) TestCampaignNameResolutionPerTeam(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	postScopedTemplate(ch, a, "Invoice", "from A")
	inB := postScopedTemplate(ch, b, "Invoice", "from B")

	c := s.createScopedCampaignDependencies(ch, b)
	c.Template = Template{Name: "Invoice"}
	ch.Assert(PostCampaign(&c, b), check.IsNil)
	ch.Assert(c.TemplateId, check.Equals, inB.Id)

	second := postScopedTemplate(ch, b, "Invoice second", "second in B")
	s.legacyName(ch, "templates", second.Id, "Invoice")
	byName := s.createScopedCampaignDependencies(ch, b)
	byName.Template = Template{Name: "Invoice"}
	byName.Groups = []Group{{Id: byName.Groups[0].Id}}
	byName.Page = Page{Id: byName.Page.Id}
	byName.SMTP = SMTP{Id: byName.SMTP.Id}
	ch.Assert(PostCampaign(&byName, b), check.Equals, ErrAmbiguousName)

	byName.Template = Template{Id: inB.Id}
	ch.Assert(PostCampaign(&byName, b), check.IsNil)
	ch.Assert(byName.TemplateId, check.Equals, inB.Id)
}

func (s *ModelsSuite) TestScopeUserInTwoTeams(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	ch.Assert(PutTeamMember(&TeamMember{TeamId: b.TeamId, UserId: a.UserId, Role: TeamRoleOperator}), check.IsNil)
	postScopedTemplate(ch, a, "Invoice", "a")

	ts, err := GetTemplates(Scope{TeamId: b.TeamId, UserId: a.UserId})
	ch.Assert(err, check.IsNil)
	ch.Assert(ts, check.HasLen, 0)
	ts, err = GetTemplates(a)
	ch.Assert(err, check.IsNil)
	ch.Assert(ts, check.HasLen, 1)
}

func (s *ModelsSuite) TestCampaignChildrenCarryTeam(ch *check.C) {
	b := s.newTeamScope(ch, "B")
	c := s.createScopedCampaignDependencies(ch, b)
	ch.Assert(PostCampaign(&c, b), check.IsNil)
	ch.Assert(c.TeamId, check.Equals, b.TeamId)

	results := []Result{}
	ch.Assert(db.Where("campaign_id = ?", c.Id).Find(&results).Error, check.IsNil)
	ch.Assert(results, check.HasLen, 4)
	for _, r := range results {
		ch.Assert(r.TeamId, check.Equals, b.TeamId)
	}
	logs := []MailLog{}
	ch.Assert(db.Where("campaign_id = ?", c.Id).Find(&logs).Error, check.IsNil)
	ch.Assert(logs, check.HasLen, 4)
	for _, m := range logs {
		ch.Assert(m.TeamId, check.Equals, b.TeamId)
	}
}

func (s *ModelsSuite) TestCampaignPostIgnoresForeignId(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	orig := s.createScopedCampaignDependencies(ch, a)
	orig.Name = "A campaign"
	ch.Assert(PostCampaign(&orig, a), check.IsNil)

	for _, kind := range []string{"email", "generic"} {
		c := s.createScopedCampaignDependencies(ch, b)
		c.Id, c.Name, c.Type = orig.Id, "Taken "+kind, kind
		ch.Assert(PostCampaign(&c, b), check.IsNil)
		ch.Assert(c.Id, check.Not(check.Equals), orig.Id)
		_, err := GetCampaign(orig.Id, b)
		ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	}

	got, err := GetCampaign(orig.Id, a)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.Name, check.Equals, "A campaign")
	ch.Assert(got.Results, check.HasLen, 4)
	cs, err := GetCampaigns(b)
	ch.Assert(err, check.IsNil)
	ch.Assert(cs, check.HasLen, 2)
}

func (s *ModelsSuite) TestLaunchedByDirect(ch *check.C) {
	sc := s.newTeamScope(ch, "LB")
	c := s.createScopedCampaignDependencies(ch, sc)
	ch.Assert(PostCampaign(&c, sc), check.IsNil)
	got, err := GetCampaign(c.Id, sc)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.LaunchedBy, check.Equals, sc.UserId)
	ch.Assert(got.CreatedBy, check.Equals, sc.UserId)
}

func (s *ModelsSuite) TestRunningCampaignsUsing(c *check.C) {
	run := s.createCampaignDependencies(c)
	run.Name = "Running one"
	c.Assert(PostCampaign(&run, s.scope()), check.IsNil)

	done := s.createCampaignDependencies(c)
	done.Name = "Done one"
	c.Assert(PostCampaign(&done, s.scope()), check.IsNil)
	c.Assert(db.Table("campaigns").Where("id = ?", done.Id).UpdateColumn("status", CampaignComplete).Error, check.IsNil)

	other := s.newTeamScope(c, "inuse-other")
	oc := s.createScopedCampaignDependencies(c, other)
	c.Assert(PostCampaign(&oc, other), check.IsNil)

	refs, err := RunningCampaignsUsing("page", run.Page.Id, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(refs, check.DeepEquals, []CampaignRef{{Id: run.Id, Name: "Running one"}})

	refs, err = RunningCampaignsUsing("page", done.Page.Id, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(refs, check.HasLen, 0)

	refs, err = RunningCampaignsUsing("page", oc.Page.Id, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(refs, check.HasLen, 0)
	refs, err = RunningCampaignsUsing("page", oc.Page.Id, other)
	c.Assert(err, check.IsNil)
	c.Assert(refs, check.HasLen, 1)

	for kind, id := range map[string]int64{"template": run.Template.Id, "smtp": run.SMTP.Id} {
		refs, err = RunningCampaignsUsing(kind, id, s.scope())
		c.Assert(err, check.IsNil)
		c.Assert(refs, check.HasLen, 1)
	}

	c.Assert(db.Table("pages").Where("id = ?", run.Page.Id).UpdateColumn("mfa_sms_profile_id", 4242).Error, check.IsNil)
	refs, err = RunningCampaignsUsing("sms", 4242, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(refs, check.HasLen, 1)
	c.Assert(refs[0].Id, check.Equals, run.Id)

	_, err = RunningCampaignsUsing("group", 1, s.scope())
	c.Assert(err, check.NotNil)
}

func (s *ModelsSuite) TestGenericCampaignBudgetDefaults(ch *check.C) {
	p := Page{Name: "Budget Page", HTML: "<html></html>", UserId: 1, TeamId: s.scope().TeamId}
	ch.Assert(PostPage(&p), check.Equals, nil)
	c := Campaign{Name: "Generic", Type: "generic", UserId: 1, TeamId: s.scope().TeamId, Page: Page{Id: p.Id}}
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)
	ch.Assert(c.MFALinkBudget, check.Equals, 50)
	got, err := GetCampaign(c.Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(got.MFALinkBudget, check.Equals, 50)

	bad := Campaign{Name: "Generic bad", Type: "generic", UserId: 1, TeamId: s.scope().TeamId, Page: Page{Id: p.Id}, MFALinkBudget: -1}
	ch.Assert(PostCampaign(&bad, s.scope()), check.Equals, ErrInvalidMFALinkBudget)
	high := Campaign{Name: "Generic high", Type: "generic", UserId: 1, TeamId: s.scope().TeamId, Page: Page{Id: p.Id}, MFALinkBudget: MaxMFALinkBudget + 1}
	ch.Assert(PostCampaign(&high, s.scope()), check.Equals, ErrMFALinkBudgetTooHigh)
	max := Campaign{Name: "Generic max", Type: "generic", UserId: 1, TeamId: s.scope().TeamId, Page: Page{Id: p.Id}, MFALinkBudget: MaxMFALinkBudget}
	ch.Assert(PostCampaign(&max, s.scope()), check.Equals, nil)

	e := s.createCampaignDependencies(ch)
	e.MFALinkBudget = 7
	ch.Assert(PostCampaign(&e, s.scope()), check.Equals, nil)
	got, err = GetCampaign(e.Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(got.MFALinkBudget, check.Equals, 50)
}
