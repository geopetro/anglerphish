package models

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/url"
	"regexp"
	"sort"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/gophish/gophish/webhook"
	"github.com/jinzhu/gorm"
	"github.com/sirupsen/logrus"
)

// Campaign is a struct representing a created campaign
type Campaign struct {
	Id                 int64       `json:"id"`
	UserId             int64       `json:"-"`
	CreatedBy          int64       `json:"created_by" gorm:"-"`
	LaunchedBy         int64       `json:"launched_by"`
	TeamId             int64       `json:"-" gorm:"column:team_id"`
	Name               string      `json:"name" sql:"not null"`
	CreatedDate        time.Time   `json:"created_date"`
	LaunchDate         time.Time   `json:"launch_date"`
	SendByDate         time.Time   `json:"send_by_date"`
	CompletedDate      time.Time   `json:"completed_date"`
	Type               string      `json:"type" sql:"default:'email'"`
	TemplateId         int64       `json:"-"`
	Template           Template    `json:"template"`
	SMSTemplateId      int64       `json:"-"`
	SMSTemplate        SMSTemplate `json:"sms_template,omitempty"`
	PageId             int64       `json:"-"`
	Page               Page        `json:"page"`
	Status             string      `json:"status"`
	Results            []Result    `json:"results,omitempty"`
	Groups             []Group     `json:"groups,omitempty"`
	Events             []Event     `json:"timeline,omitempty"`
	SMTPId             int64       `json:"-"`
	SMTP               SMTP        `json:"smtp"`
	SMSId              int64       `json:"-"`
	SMS                SMS         `json:"sms,omitempty"`
	URL                string      `json:"url"`
	URLParam           string      `json:"urlparam" sql:"column:url_param"`
	QRSize             string      `json:"qrsize" sql:"column:qr_size"`
	HTTPAuth           bool        `json:"basicauth" sql:"column:http_auth"`
	CampaignSetId      int64       `json:"campaign_set_id,omitempty"`
	RandomizeSendOrder bool        `json:"randomize_send_order" sql:"default:false"`
	MFALinkBudget      int         `json:"mfa_link_budget" sql:"default:50"`
}

// CampaignResults is a struct representing the results from a campaign
type CampaignResults struct {
	Id       int64    `json:"id"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Type     string   `json:"type"`
	URL      string   `json:"url"`
	URLParam string   `json:"urlparam"`
	Results  []Result `json:"results,omitempty"`
	Events   []Event  `json:"timeline,omitempty"`

	PageMFAEnabled bool `json:"page_mfa_enabled" gorm:"-"`
	MFALinkBudget  int  `json:"mfa_link_budget"`

	CreatedBy  int64 `json:"created_by" gorm:"column:user_id"`
	LaunchedBy int64 `json:"launched_by"`
}

// CampaignSummaries is a struct representing the overview of campaigns
type CampaignSummaries struct {
	Total     int64             `json:"total"`
	Campaigns []CampaignSummary `json:"campaigns"`
}

// CampaignSummary is a struct representing the overview of a single camaign
type CampaignSummary struct {
	Id            int64         `json:"id"`
	CreatedDate   time.Time     `json:"created_date"`
	LaunchDate    time.Time     `json:"launch_date"`
	SendByDate    time.Time     `json:"send_by_date"`
	CompletedDate time.Time     `json:"completed_date"`
	Status        string        `json:"status"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	Stats         CampaignStats `json:"stats"`
}

// CampaignStats is a struct representing the statistics for a single campaign
type CampaignStats struct {
	Total            int64 `json:"total"`
	EmailsSent       int64 `json:"sent"`
	OpenedEmail      int64 `json:"opened"`
	OpenedAttachment int64 `json:"opened_attachment"`
	ClickedLink      int64 `json:"clicked"`
	MacroExecuted    int64 `json:"macro_executed"`
	SubmittedData    int64 `json:"submitted_data"`
	Replied          int64 `json:"replied"`
	EmailReported    int64 `json:"email_reported"`
	Error            int64 `json:"error"`
}

// Event contains the fields for an event
// that occurs during the campaign
type Event struct {
	Id         int64     `json:"-"`
	CampaignId int64     `json:"campaign_id"`
	Email      string    `json:"email"`
	Time       time.Time `json:"time"`
	Message    string    `json:"message"`
	Details    string    `json:"details"`
	// DetailsLocked is true when Details is stored encrypted and could not be
	// decrypted (encryption key unavailable or wrong).
	DetailsLocked bool `json:"details_locked,omitempty" gorm:"-"`
}

// BeforeSave encrypts sensitive Event fields before saving to database
func (e *Event) BeforeSave() error {
	// Only encrypt Details if it's not empty and not already encrypted
	if e.Details != "" && !isFieldEncrypted(e.Details) {
		encrypted, err := encryptField(e.Details)
		if err != nil {
			// Log but don't fail - encryption is optional
			log.Warnf("Failed to encrypt event details: %v", err)
		} else {
			e.Details = encrypted
		}
	}
	return nil
}

// AfterFind decrypts sensitive Event fields after loading from database.
//
// On failure the field is cleared rather than left as ciphertext. Details is
// serialized to the admin UI as `details`, so returning the raw blob would put
// stored ciphertext into API responses. Events are append-only — every save
// builds a fresh Event, none writes back one that was loaded — so clearing
// here cannot destroy the stored row.
func (e *Event) AfterFind() error {
	// Only decrypt Details if it's encrypted
	if e.Details != "" && isFieldEncrypted(e.Details) {
		decrypted, err := decryptField(e.Details)
		if err != nil {
			log.Warnf("Failed to decrypt event details: %v", err)
			e.Details = ""
			e.DetailsLocked = true
		} else {
			e.Details = decrypted
		}
	}
	return nil
}

// EventDetails is a struct that wraps common attributes we want to store
// in an event
type EventDetails struct {
	Payload url.Values        `json:"payload"`
	Browser map[string]string `json:"browser"`
	// Message is the captured body of a reply, when capture is enabled.
	// omitempty keeps existing events serializing exactly as before.
	Message *MessageContent `json:"message,omitempty"`
}

// EventError is a struct that wraps an error that occurs when sending an
// email to a recipient
type EventError struct {
	Error string `json:"error"`
}

// ErrCampaignNameNotSpecified indicates there was no template given by the user
var ErrCampaignNameNotSpecified = errors.New("Campaign name not specified")

// ErrGroupNotSpecified indicates there was no template given by the user
var ErrGroupNotSpecified = errors.New("No groups specified")

// ErrTemplateNotSpecified indicates there was no template given by the user
var ErrTemplateNotSpecified = errors.New("No email template specified")

// ErrPageNotSpecified indicates a landing page was not provided for the campaign
var ErrPageNotSpecified = errors.New("No landing page specified")

// ErrSMTPNotSpecified indicates a sending profile was not provided for the campaign
var ErrSMTPNotSpecified = errors.New("No sending profile specified")

// ErrSMSNotSpecified indicates an SMS sending profile was not provided for the campaign
var ErrSMSNotSpecified = errors.New("No SMS sending profile specified")

// ErrSMSTemplateNotSpecified indicates there was no SMS template given by the user
var ErrSMSTemplateNotSpecified = errors.New("No SMS template specified")

// ErrIDRequired indicates a template, page, profile or group was given with neither an id nor a name
var ErrIDRequired = errors.New("Select templates, pages, sending profiles and groups by id, or by a name that only one of your items has.")

// ErrAmbiguousName indicates a name given without an id matches more than one item
var ErrAmbiguousName = errors.New("More than one item has this name. Select it by id instead.")

// resolveRefID returns the id to use for a reference. The id wins. Without one,
// a name is accepted for API scripts when exactly one of the team's items has it.
func resolveRefID(tx *gorm.DB, table string, id int64, name string, sc Scope, notFound error) (int64, error) {
	if id != 0 {
		return id, nil
	}
	if name == "" {
		return 0, ErrIDRequired
	}
	var ids []int64
	if err := tx.Table(table).Where("name = ? AND team_id = ?", name, sc.TeamId).Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	switch len(ids) {
	case 0:
		return 0, notFound
	case 1:
		return ids[0], nil
	}
	return 0, ErrAmbiguousName
}

// ResolveRefID is resolveRefID outside a transaction.
func ResolveRefID(table string, id int64, name string, sc Scope, notFound error) (int64, error) {
	return resolveRefID(db, table, id, name, sc, notFound)
}

// ErrTemplateNotFound indicates the template specified does not exist in the database
var ErrTemplateNotFound = errors.New("Template not found")

// ErrSMSTemplateNotFound indicates the SMS template specified does not exist in the database
var ErrSMSTemplateNotFound = errors.New("SMS template not found")

// ErrGroupNotFound indicates a group specified by the user does not exist in the database
var ErrGroupNotFound = errors.New("Group not found")

// ErrPageNotFound indicates a page specified by the user does not exist in the database
var ErrPageNotFound = errors.New("Page not found")

// ErrSMTPNotFound indicates a sending profile specified by the user does not exist in the database
var ErrSMTPNotFound = errors.New("Sending profile not found")

// ErrSMSNotFound indicates an SMS sending profile specified by the user does not exist in the database
var ErrSMSNotFound = errors.New("SMS sending profile not found")

// ErrInvalidSendByDate indicates that the user specified a send by date that occurs before the
// launch date
var ErrInvalidSendByDate = errors.New("The launch date must be before the \"send emails by\" date")

// RecipientParameter is the URL parameter that points to the result ID for a recipient.
var RecipientParameter = "rid"

// ErrInvalidTargetType indicates that the campaign contains targets that don't match the campaign type
var ErrInvalidTargetType = errors.New("Campaign contains targets that don't match the campaign type")

// ErrCampaignNotGeneric indicates that an operation specific to generic campaigns was attempted on a non-generic campaign
var ErrCampaignNotGeneric = errors.New("Campaign is not a generic campaign")

// ErrCampaignCompleted indicates that the campaign has already been completed
var ErrCampaignCompleted = errors.New("Campaign has already been completed")

// ErrURLPlaceholder indicates the URL still has a placeholder from a URL template, such as [DOMAIN]
var ErrURLPlaceholder = errors.New("Replace the [DOMAIN] placeholder in the URL with your phishing domain")

// urlPlaceholder matches a URL template placeholder. Links cannot be built from such a URL.
var urlPlaceholder = regexp.MustCompile(`\[[A-Z_]+\]`)

// Validate checks to make sure there are no invalid fields in a submitted campaign
func (c *Campaign) Validate() error {
	// Common validation for all campaign types
	switch {
	case c.Name == "":
		return ErrCampaignNameNotSpecified
	case !c.SendByDate.IsZero() && !c.LaunchDate.IsZero() && c.SendByDate.Before(c.LaunchDate):
		return ErrInvalidSendByDate
	case urlPlaceholder.MatchString(c.URL):
		return ErrURLPlaceholder
	}

	// Type-specific validation
	switch c.Type {
	case "generic":
		// Generic campaigns don't require groups
		if err := c.validateGeneric(); err != nil {
			return err
		}
	case "sms":
		c.MFALinkBudget = DefaultMFALinkBudget
		// SMS campaigns require groups
		if len(c.Groups) == 0 {
			return ErrGroupNotSpecified
		}
		if err := c.validateSMS(); err != nil {
			return err
		}
	default: // Default to email validation
		c.MFALinkBudget = DefaultMFALinkBudget
		// Email campaigns require groups
		if len(c.Groups) == 0 {
			return ErrGroupNotSpecified
		}
		if err := c.validateEmail(); err != nil {
			return err
		}
	}

	// Validate that targets match campaign type (only for email/sms campaigns)
	if c.Type != "generic" {
		for _, g := range c.Groups {
			for _, t := range g.Targets {
				if c.Type == "sms" {
					// For SMS campaigns, targets should have a phone number
					if t.Phone == "" {
						return ErrInvalidTargetType
					}
				} else {
					// For email campaigns, targets should have an email address
					if t.Email == "" {
						return ErrInvalidTargetType
					}
				}
			}
		}
	}

	return nil
}

// validateEmail validates an email campaign
func (c *Campaign) validateEmail() error {
	switch {
	case c.Template.Name == "" && c.Template.Id == 0:
		return ErrTemplateNotSpecified
	case c.Page.Name == "" && c.Page.Id == 0:
		return ErrPageNotSpecified
	case c.SMTP.Name == "" && c.SMTP.Id == 0:
		return ErrSMTPNotSpecified
	}
	return nil
}

// validateSMS validates an SMS campaign
func (c *Campaign) validateSMS() error {
	switch {
	case c.SMSTemplate.Name == "" && c.SMSTemplate.Id == 0:
		return ErrSMSTemplateNotSpecified
	case c.Page.Name == "" && c.Page.Id == 0:
		return ErrPageNotSpecified
	case c.SMS.Name == "" && c.SMS.Id == 0:
		return ErrSMSNotSpecified
	}
	return nil
}

// validateGeneric validates a generic campaign (landing page only, no email/SMS)
func (c *Campaign) validateGeneric() error {
	if c.Page.Name == "" && c.Page.Id == 0 {
		return ErrPageNotSpecified
	}
	switch {
	case c.MFALinkBudget == 0:
		c.MFALinkBudget = DefaultMFALinkBudget
	case c.MFALinkBudget < 0:
		return ErrInvalidMFALinkBudget
	case c.MFALinkBudget > MaxMFALinkBudget:
		return ErrMFALinkBudgetTooHigh
	}
	return nil
}

// GetActiveCampaigns returns all campaigns that are either in progress or queued.
// This is used by the IMAP monitor to check for custom URL parameters.
func GetActiveCampaigns() ([]Campaign, error) {
	cs := []Campaign{}
	err := db.Where("status IN (?)", []string{CampaignInProgress}).Find(&cs).Error
	if err != nil {
		log.Error(err)
	}
	return cs, err
}

// UpdateStatus changes the campaign status appropriately
func (c *Campaign) UpdateStatus(s string) error {
	// This could be made simpler, but I think there's a bug in gorm
	return db.Table("campaigns").Where("id=?", c.Id).Update("status", s).Error
}

// AddEvent creates a new campaign event in the database
func AddEvent(e *Event, campaignID int64) error {
	e.CampaignId = campaignID
	e.Time = time.Now().UTC()

	whs, err := GetActiveWebhooks()
	if err == nil {
		whEndPoints := []webhook.EndPoint{}
		for _, wh := range whs {
			whEndPoints = append(whEndPoints, webhook.EndPoint{
				URL:    wh.URL,
				Secret: wh.Secret,
			})
		}
		webhook.SendAll(whEndPoints, e)
	} else {
		log.Errorf("error getting active webhooks: %v", err)
	}

	return db.Save(e).Error
}

// getDetails retrieves the related attributes of the campaign
// from the database. If the Events and the Results are not available,
// an error is returned. Otherwise, the attribute name is set to [Deleted],
// indicating the user deleted the attribute (template, smtp, etc.)
func (c *Campaign) getDetails() error {
	c.CreatedBy = c.UserId
	err := db.Model(c).Related(&c.Results).Error
	if err != nil {
		log.Warnf("%s: results not found for campaign", err)
		return err
	}
	err = db.Model(c).Related(&c.Events).Error
	if err != nil {
		log.Warnf("%s: events not found for campaign", err)
		return err
	}

	// Generic campaigns don't have templates - skip template lookup
	if c.Type != "generic" {
		err = db.Table("templates").Where("id=?", c.TemplateId).Find(&c.Template).Error
		if err != nil {
			if err != gorm.ErrRecordNotFound {
				return err
			}
			c.Template = Template{Name: "[Deleted]"}
			log.Warnf("%s: template not found for campaign", err)
		}
		err = db.Where("template_id=?", c.Template.Id).Find(&c.Template.Attachments).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			log.Warn(err)
			return err
		}
	}

	err = db.Table("pages").Where("id=?", c.PageId).Find(&c.Page).Error
	if err != nil {
		if err != gorm.ErrRecordNotFound {
			return err
		}
		c.Page = Page{Name: "[Deleted]"}
		log.Warnf("%s: page not found for campaign", err)
	}

	// Look for sending profiles based on campaign type
	switch c.Type {
	case "sms":
		// For SMS campaigns, look for SMS profile
		err = db.Table("sms_profiles").Where("id=?", c.SMSId).Find(&c.SMS).Error
		if err != nil {
			// Check if the SMS profile was deleted
			if err != gorm.ErrRecordNotFound {
				return err
			}
			c.SMS = SMS{Name: "[Deleted]"}
			log.Warnf("%s: SMS sending profile not found for campaign", err)
		}
	case "generic":
		// Generic campaigns don't have sending profiles - skip
	default:
		// For email campaigns, look for SMTP profile
		err = db.Table("smtp").Where("id=?", c.SMTPId).Find(&c.SMTP).Error
		if err != nil {
			// Check if the SMTP was deleted
			if err != gorm.ErrRecordNotFound {
				return err
			}
			c.SMTP = SMTP{Name: "[Deleted]"}
			log.Warnf("%s: sending profile not found for campaign", err)
		}
		err = db.Where("smtp_id=?", c.SMTP.Id).Find(&c.SMTP.Headers).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			log.Warn(err)
			return err
		}
	}
	return nil
}

// getCampaignSummary loads only id+name for template/page/smtp without fetching
// Results or Events. Used when displaying campaigns inside a campaign set view.
func (c *Campaign) getCampaignSummary() error {
	c.CreatedBy = c.UserId
	if c.Type != "generic" && c.TemplateId != 0 {
		if err := db.Table("templates").Select("id, name").Where("id = ?", c.TemplateId).First(&c.Template).Error; err != nil && err != gorm.ErrRecordNotFound {
			return err
		}
	}
	if c.SMSTemplateId != 0 {
		db.Table("sms_templates").Select("id, name").Where("id = ?", c.SMSTemplateId).First(&c.SMSTemplate)
	}
	if c.PageId != 0 {
		if err := db.Table("pages").Select("id, name").Where("id = ?", c.PageId).First(&c.Page).Error; err != nil && err != gorm.ErrRecordNotFound {
			return err
		}
	}
	switch c.Type {
	case "sms":
		if c.SMSId != 0 {
			db.Table("sms_profiles").Select("id, name").Where("id = ?", c.SMSId).First(&c.SMS)
		}
	case "generic":
		// no sending profile
	default:
		if c.SMTPId != 0 {
			db.Table("smtp").Select("id, name").Where("id = ?", c.SMTPId).First(&c.SMTP)
		}
	}
	return nil
}

// getBaseURL returns the Campaign's configured URL.
// This is used to implement the TemplateContext interface.
func (c *Campaign) getBaseURL() string {
	return c.URL
}

// getFromAddress returns the Campaign's configured SMTP "From" address.
// This is used to implement the TemplateContext interface.
func (c *Campaign) getFromAddress() string {
	return c.SMTP.FromAddress
}

// getQRSize returns the Campaign's configured SMTP "From" address.
// This is used to implement the TemplateContext interface.
func (c *Campaign) getQRSize() string {
	return c.QRSize
}

// generateSendDate creates a sendDate
func (c *Campaign) generateSendDate(idx int, totalRecipients int) time.Time {
	// If no send date is specified, just return the launch date
	if c.SendByDate.IsZero() || c.SendByDate.Equal(c.LaunchDate) {
		return c.LaunchDate
	}
	// Otherwise, we can calculate the range of minutes to send emails
	// (since we only poll once per minute)
	totalMinutes := c.SendByDate.Sub(c.LaunchDate).Minutes()

	// Next, we can determine how many minutes should elapse between emails
	minutesPerEmail := totalMinutes / float64(totalRecipients)

	// Then, we can calculate the offset for this particular email
	offset := int(minutesPerEmail * float64(idx))

	// Finally, we can just add this offset to the launch date to determine
	// when the email should be sent
	return c.LaunchDate.Add(time.Duration(offset) * time.Minute)
}

// recipientFlags records which actions a single recipient took during a campaign.
type recipientFlags map[string]bool

// newRecipientFlags returns a zeroed flag set for one recipient.
func newRecipientFlags() recipientFlags {
	return recipientFlags{
		"sent":              false,
		"opened":            false,
		"attachment_opened": false,
		"clicked":           false,
		"macro_executed":    false,
		"submitted_data":    false,
		"replied":           false,
		"reported":          false,
		"error":             false,
	}
}

// applyRecipientImplications applies the logical implications between a
// recipient's flags in place. They are monotonic: they only ever set flags to
// true.
func applyRecipientImplications(f recipientFlags) {
	if f["submitted_data"] {
		f["clicked"] = true
		f["opened"] = true
	}
	if f["clicked"] {
		f["opened"] = true
	}
	if f["replied"] {
		f["opened"] = true
	}
	if f["macro_executed"] {
		f["attachment_opened"] = true
	}
	if f["attachment_opened"] {
		f["opened"] = true
	}
	// Note: "reported" remains standalone - no implications
}

// eventRecipientFlags maps each recipient-tracking event message to the flags
// it sets. Messages not listed here don't affect recipient stats.
var eventRecipientFlags = map[string][]string{
	EventSent:             {"sent"},
	EventSMSSent:          {"sent"},
	EventOpened:           {"opened"},
	EventAttachmentOpened: {"attachment_opened", "opened"},
	EventMacroExecuted:    {"macro_executed"},
	EventClicked:          {"clicked"},
	EventDataSubmit:       {"submitted_data"},
	EventReplied:          {"replied"},
	EventReported:         {"reported"},
}

// trackedEventMessages returns the event messages in eventRecipientFlags,
// sorted, for use in SQL filters.
func trackedEventMessages() []string {
	messages := make([]string, 0, len(eventRecipientFlags))
	for m := range eventRecipientFlags {
		messages = append(messages, m)
	}
	sort.Strings(messages)
	return messages
}

// applyEventFlag sets the flags implied by a single event message.
func applyEventFlag(f recipientFlags, message string) {
	for _, flag := range eventRecipientFlags[message] {
		f[flag] = true
	}
}

// applyResultFlags sets the flags recorded on a result row itself.
func applyResultFlags(f recipientFlags, reported, replied bool, status string) {
	if reported {
		f["reported"] = true
	}
	if replied {
		f["replied"] = true
	}
	if status == Error || status == StatusRetry {
		f["error"] = true
	}
}

// buildRecipientStats loads the results and events for a campaign and returns a
// per-recipient map of action flags, plus the number of result rows (the
// campaign's target count).
//
// Recipients are keyed by email address, falling back to phone number for SMS
// campaigns. SMS events store the phone number in the event's email column, so
// for an SMS target that also has an email, events for its phone are mapped
// back to its email key.
//
// Logical implications are applied before returning. They are monotonic — they
// only ever set flags to true — which is what makes it safe to union these maps
// across campaigns to get a set-wide unique rollup.
func buildRecipientStats(cid int64) (map[string]recipientFlags, int64, error) {
	var results []Result
	err := db.Where("campaign_id = ?", cid).Find(&results).Error
	if err != nil {
		return nil, 0, err
	}

	var events []Event
	err = db.Where("campaign_id = ?", cid).Order("time ASC").Find(&events).Error
	if err != nil {
		return nil, 0, err
	}

	recipientStats := make(map[string]recipientFlags)
	// SMS events are recorded against the phone number, while a target with
	// both an email and a phone is keyed by email. alias maps such phones to
	// the recipient's key so both sides land on one recipient.
	alias := make(map[string]string)

	for _, result := range results {
		email := result.Email
		if email == "" {
			email = result.Phone // For SMS campaigns
		}
		if email == "" {
			continue
		}
		if result.SMSTarget && result.Phone != "" && result.Phone != email {
			alias[result.Phone] = email
		}
		if recipientStats[email] == nil {
			recipientStats[email] = newRecipientFlags()
		}
		applyResultFlags(recipientStats[email], result.Reported, result.Replied, result.Status)
	}

	for _, event := range events {
		email := event.Email
		if email == "" {
			// System events (e.g. "Campaign Created", "Failed Emails
			// Re-queued") describe the campaign, not a recipient, and
			// carry a blank email. Skip them so they don't become a
			// phantom "" recipient key.
			continue
		}
		if a, ok := alias[email]; ok {
			email = a
		}
		if recipientStats[email] == nil {
			recipientStats[email] = newRecipientFlags()
		}
		applyEventFlag(recipientStats[email], event.Message)
	}

	for _, stats := range recipientStats {
		applyRecipientImplications(stats)
	}

	return recipientStats, int64(len(results)), nil
}

// collapseRecipientStats counts a per-recipient flag map into a CampaignStats.
//
// Total is deliberately left zero. Its meaning differs by caller: for a single
// campaign it is the number of result rows, while for a set-wide rollup it is
// the number of unique recipients.
func collapseRecipientStats(recipientStats map[string]recipientFlags) CampaignStats {
	s := CampaignStats{}
	for _, stats := range recipientStats {
		if stats["sent"] {
			s.EmailsSent++
		}
		if stats["opened"] {
			s.OpenedEmail++
		}
		if stats["attachment_opened"] {
			s.OpenedAttachment++
		}
		if stats["clicked"] {
			s.ClickedLink++
		}
		if stats["macro_executed"] {
			s.MacroExecuted++
		}
		if stats["submitted_data"] {
			s.SubmittedData++
		}
		if stats["replied"] {
			s.Replied++
		}
		if stats["reported"] {
			s.EmailReported++
		}
		if stats["error"] {
			s.Error++
		}
	}
	return s
}

func getCampaignStats(cid int64) (CampaignStats, error) {
	recipientStats, total, err := buildRecipientStats(cid)
	if err != nil {
		return CampaignStats{}, err
	}
	s := collapseRecipientStats(recipientStats)
	s.Total = total
	return s, nil
}

// GetCampaigns returns the campaigns of the scope's team.
func GetCampaigns(sc Scope) ([]Campaign, error) {
	cs := []Campaign{}
	err := db.Where("team_id = ?", sc.TeamId).Find(&cs).Error
	if err != nil {
		log.Error(err)
	}
	for i := range cs {
		err = cs[i].getDetails()
		if err != nil {
			log.Error(err)
		}
	}
	return cs, err
}

// GetCampaignSummaries gets the summary objects for all the campaigns
// of the scope's team
func GetCampaignSummaries(sc Scope) (CampaignSummaries, error) {
	overview := CampaignSummaries{}
	cs := []CampaignSummary{}
	// Get the basic campaign information
	query := db.Table("campaigns").Where("team_id = ?", sc.TeamId)
	query = query.Select("id, name, created_date, launch_date, send_by_date, completed_date, status, type")
	err := query.Scan(&cs).Error
	if err != nil {
		log.Error(err)
		return overview, err
	}
	for i := range cs {
		s, err := getCampaignStats(cs[i].Id)
		if err != nil {
			log.Error(err)
			return overview, err
		}
		cs[i].Stats = s
	}
	overview.Total = int64(len(cs))
	overview.Campaigns = cs
	return overview, nil
}

// GetCampaignSummary gets the summary object for a campaign specified by the campaign ID
func GetCampaignSummary(id int64, sc Scope) (CampaignSummary, error) {
	cs := CampaignSummary{}
	query := db.Table("campaigns").Where("team_id = ? AND id = ?", sc.TeamId, id)
	query = query.Select("id, name, created_date, launch_date, send_by_date, completed_date, status, type")
	err := query.Scan(&cs).Error
	if err != nil {
		log.Error(err)
		return cs, err
	}
	s, err := getCampaignStats(cs.Id)
	if err != nil {
		log.Error(err)
		return cs, err
	}
	cs.Stats = s
	return cs, nil
}

// GetCampaignMailContext returns a campaign object with just the relevant
// data needed to generate and send emails. This includes the top-level
// metadata, the template, and the sending profile.
//
// This should only ever be used if you specifically want this lightweight
// context, since it returns a non-standard campaign object.
// ref: #1726
func GetCampaignMailContext(id int64, sc Scope) (Campaign, error) {
	c := Campaign{}
	err := db.Where("id = ?", id).Where("team_id = ?", sc.TeamId).Find(&c).Error
	if err != nil {
		return c, err
	}

	// Verify this is an email campaign
	if c.Type == "sms" {
		return c, errors.New("attempted to get email context for an SMS campaign")
	}

	err = db.Table("smtp").Where("id=?", c.SMTPId).Find(&c.SMTP).Error
	if err != nil {
		return c, err
	}
	err = db.Where("smtp_id=?", c.SMTP.Id).Find(&c.SMTP.Headers).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return c, err
	}
	err = db.Table("templates").Where("id=?", c.TemplateId).Find(&c.Template).Error
	if err != nil {
		return c, err
	}
	err = db.Where("template_id=?", c.Template.Id).Find(&c.Template.Attachments).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return c, err
	}
	return c, nil
}

// GetCampaignSMSContext returns a campaign object with just the relevant
// data needed to generate and send SMS messages. This includes the top-level
// metadata, the SMS template, and the SMS sending profile.
//
// This should only ever be used if you specifically want this lightweight
// context, since it returns a non-standard campaign object.
func GetCampaignSMSContext(id int64, sc Scope) (Campaign, error) {
	c := Campaign{}
	err := db.Where("id = ?", id).Where("team_id = ?", sc.TeamId).Find(&c).Error
	if err != nil {
		return c, err
	}

	// Verify this is an SMS campaign
	if c.Type != "sms" {
		return c, errors.New("attempted to get SMS context for a non-SMS campaign")
	}

	err = db.Table("sms_profiles").Where("id=?", c.SMSId).Find(&c.SMS).Error
	if err != nil {
		return c, err
	}
	err = db.Table("sms_templates").Where("id=?", c.SMSTemplateId).Find(&c.SMSTemplate).Error
	if err != nil {
		return c, err
	}
	return c, nil
}

// GetCampaign returns the campaign with the given id in the scope's team.
func GetCampaign(id int64, sc Scope) (Campaign, error) {
	c := Campaign{}
	err := db.Where("id = ?", id).Where("team_id = ?", sc.TeamId).Find(&c).Error
	if err != nil {
		log.Errorf("%s: campaign not found", err)
		return c, err
	}
	err = c.getDetails()
	return c, err
}

// GetCampaignResults returns just the campaign results for the given campaign
func GetCampaignResults(id int64, sc Scope) (CampaignResults, error) {
	cr := CampaignResults{}
	err := db.Table("campaigns").Where("id=? and team_id=?", id, sc.TeamId).Find(&cr).Error
	if err != nil {
		log.WithFields(logrus.Fields{
			"campaign_id": id,
			"error":       err,
		}).Error(err)
		return cr, err
	}
	err = db.Table("pages").Joins("JOIN campaigns ON campaigns.page_id = pages.id").
		Where("campaigns.id=? and campaigns.team_id=?", cr.Id, sc.TeamId).
		Select("pages.enable_mfa").Row().Scan(&cr.PageMFAEnabled)
	if err != nil && err != sql.ErrNoRows {
		log.Errorf("%s: page not found for campaign", err)
		return cr, err
	}
	err = db.Table("results").Where("campaign_id=? and team_id=?", cr.Id, sc.TeamId).Find(&cr.Results).Error
	if err != nil {
		log.Errorf("%s: results not found for campaign", err)
		return cr, err
	}
	err = db.Table("events").Where("campaign_id=?", cr.Id).Find(&cr.Events).Error
	if err != nil {
		log.Errorf("%s: events not found for campaign", err)
		return cr, err
	}
	return cr, err
}

// GetQueuedCampaigns returns the campaigns that are queued up for this given minute
func GetQueuedCampaigns(t time.Time) ([]Campaign, error) {
	cs := []Campaign{}
	err := db.Where("launch_date <= ?", t).
		Where("status = ?", CampaignQueued).Find(&cs).Error
	if err != nil {
		log.Error(err)
	}
	log.Infof("Found %d Campaigns to run\n", len(cs))
	for i := range cs {
		err = cs[i].getDetails()
		if err != nil {
			log.Error(err)
		}
	}
	return cs, err
}

// PostCampaign inserts a campaign and all associated records into the database.
func PostCampaign(c *Campaign, sc Scope) error {
	var err error
	c.Id = 0

	// Set the campaign type if not specified
	if c.Type == "" {
		c.Type = "email"
	}

	// Set the custom parameter provided for the URL
	if c.URLParam == "" {
		RecipientParameter = "rid" // Default to "rid" if empty
		log.Infof("Using default URL parameter 'rid' for campaign %s", c.Name)
	} else {
		RecipientParameter = c.URLParam
	}

	// Fill in the details
	c.TeamId = sc.TeamId
	c.UserId = sc.UserId
	c.LaunchedBy = sc.UserId
	c.CreatedDate = time.Now().UTC()
	c.CompletedDate = time.Time{}
	c.Status = CampaignQueued
	if c.LaunchDate.IsZero() {
		c.LaunchDate = c.CreatedDate
	} else {
		c.LaunchDate = c.LaunchDate.UTC()
	}
	if !c.SendByDate.IsZero() {
		c.SendByDate = c.SendByDate.UTC()
	}
	if c.LaunchDate.Before(c.CreatedDate) || c.LaunchDate.Equal(c.CreatedDate) {
		c.Status = CampaignInProgress
	}

	// Handle generic campaigns separately - they don't need groups
	if c.Type == "generic" {
		return postGenericCampaign(c, sc)
	}

	// Check to make sure all the groups already exist
	// Also, later we'll need to know the total number of recipients (counting
	// duplicates is ok for now), so we'll do that here to save a loop.
	totalRecipients := 0
	for i, g := range c.Groups {
		if g.Id, err = resolveRefID(db, "groups", g.Id, g.Name, sc, ErrGroupNotFound); err != nil {
			return err
		}
		c.Groups[i], err = GetGroup(g.Id, sc)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"group": g.Id,
			}).Error("Group does not exist")
			return ErrGroupNotFound
		} else if err != nil {
			log.Error(err)
			return err
		}
		totalRecipients += len(c.Groups[i].Targets)
	}

	// Now that we have loaded all the groups with their targets,
	// validate the campaign to ensure targets match the campaign type
	err = c.Validate()
	if err != nil {
		return err
	}

	// Check to make sure the page exists
	if c.Page.Id, err = resolveRefID(db, "pages", c.Page.Id, c.Page.Name, sc, ErrPageNotFound); err != nil {
		return err
	}
	p, err := GetPage(c.Page.Id, sc)
	if err == gorm.ErrRecordNotFound {
		log.WithFields(logrus.Fields{
			"page": c.Page.Id,
		}).Error("Page does not exist")
		return ErrPageNotFound
	} else if err != nil {
		log.Error(err)
		return err
	}
	c.Page = p
	c.PageId = p.Id

	// Type-specific setup
	switch c.Type {
	case "sms":
		// Check to make sure the SMS template exists
		if c.SMSTemplate.Id, err = resolveRefID(db, "sms_templates", c.SMSTemplate.Id, c.SMSTemplate.Name, sc, ErrSMSTemplateNotFound); err != nil {
			return err
		}
		st, err := GetSMSTemplate(c.SMSTemplate.Id, sc)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"sms_template": c.SMSTemplate.Id,
			}).Error("SMS template does not exist")
			return ErrSMSTemplateNotFound
		} else if err != nil {
			log.Error(err)
			return err
		}
		c.SMSTemplate = st
		c.SMSTemplateId = st.Id

		// Check to make sure the SMS sending profile exists
		if c.SMS.Id, err = resolveRefID(db, "sms_profiles", c.SMS.Id, c.SMS.Name, sc, ErrSMSNotFound); err != nil {
			return err
		}
		s, err := GetSMS(c.SMS.Id, sc)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"sms": c.SMS.Id,
			}).Error("SMS sending profile does not exist")
			return ErrSMSNotFound
		} else if err != nil {
			log.Error(err)
			return err
		}
		c.SMS = s
		c.SMSId = s.Id
	default: // Default to email campaign setup
		// Check to make sure the template exists
		if c.Template.Id, err = resolveRefID(db, "templates", c.Template.Id, c.Template.Name, sc, ErrTemplateNotFound); err != nil {
			return err
		}
		t, err := GetTemplate(c.Template.Id, sc)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"template": c.Template.Id,
			}).Error("Template does not exist")
			return ErrTemplateNotFound
		} else if err != nil {
			log.Error(err)
			return err
		}
		c.Template = t
		c.TemplateId = t.Id

		// Check to make sure the sending profile exists
		if c.SMTP.Id, err = resolveRefID(db, "smtp", c.SMTP.Id, c.SMTP.Name, sc, ErrSMTPNotFound); err != nil {
			return err
		}
		s, err := GetSMTP(c.SMTP.Id, sc)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"smtp": c.SMTP.Id,
			}).Error("Sending profile does not exist")
			return ErrSMTPNotFound
		} else if err != nil {
			log.Error(err)
			return err
		}
		c.SMTP = s
		c.SMTPId = s.Id
	}

	// Insert into the DB
	err = db.Save(c).Error
	if err != nil {
		log.Error(err)
		return err
	}
	if err = saveCampaignGroups(db, c.Id, c.Groups); err != nil {
		log.Error(err)
		return err
	}
	err = AddEvent(&Event{Message: "Campaign Created"}, c.Id)
	if err != nil {
		log.Error(err)
	}

	// Collect all the unique targets across the campaign's groups. We
	// deduplicate here so that the recipient index (and therefore the
	// send date) is only assigned once per unique recipient.
	resultMap := make(map[string]bool)
	targets := []Target{}
	for _, g := range c.Groups {
		for _, t := range g.Targets {
			// Remove duplicate results - we should only
			// send messages to unique addresses.
			// For SMS campaigns, use phone number as the deduplication key
			// For email campaigns, use email address
			dedupKey := t.Email
			if c.Type == "sms" {
				dedupKey = t.Phone
			}

			if _, ok := resultMap[dedupKey]; ok {
				continue
			}
			resultMap[dedupKey] = true
			targets = append(targets, t)
		}
	}

	// If requested, randomize the order in which recipients are sent
	// messages, rather than the default order derived from the groups.
	if c.RandomizeSendOrder {
		rand.Shuffle(len(targets), func(i, j int) {
			targets[i], targets[j] = targets[j], targets[i]
		})
	}

	// Insert all the results
	recipientIndex := 0
	tx := db.Begin()
	for _, t := range targets {
		sendDate := c.generateSendDate(recipientIndex, totalRecipients)
		r := &Result{
			BaseRecipient: BaseRecipient{
				Email:     t.Email,
				Phone:     t.Phone,
				Position:  t.Position,
				FirstName: t.FirstName,
				LastName:  t.LastName,
				Custom:    t.Custom,
			},
			Status:       StatusScheduled,
			CampaignId:   c.Id,
			UserId:       c.UserId,
			TeamId:       c.TeamId,
			SendDate:     sendDate,
			Reported:     false,
			ModifiedDate: c.CreatedDate,
			SMSTarget:    c.Type == "sms",
		}

		// For SMS campaigns, we require the Phone field to be set
		// We no longer use the Email field to store phone numbers
		err = r.GenerateId(tx)
		if err != nil {
			log.Error(err)
			tx.Rollback()
			return err
		}
		processing := false
		if r.SendDate.Before(c.CreatedDate) || r.SendDate.Equal(c.CreatedDate) {
			r.Status = StatusSending
			processing = true
		}
		err = tx.Save(r).Error
		if err != nil {
			log.WithFields(logrus.Fields{
				"email": t.Email,
			}).Errorf("error creating result: %v", err)
			tx.Rollback()
			return err
		}
		c.Results = append(c.Results, *r)

		// Create the appropriate log entry based on campaign type
		if c.Type == "sms" {
			// Create SMS log entry
			s := &SMSLog{
				UserId:     c.UserId,
				TeamId:     c.TeamId,
				CampaignId: c.Id,
				RId:        r.RId,
				SendDate:   sendDate,
				Processing: processing,
			}
			err = tx.Save(s).Error
			if err != nil {
				log.WithFields(logrus.Fields{
					"phone": t.Email, // Phone number is stored in Email field
				}).Errorf("error creating smslog entry: %v", err)
				tx.Rollback()
				return err
			}
		} else {
			// Create mail log entry
			m := &MailLog{
				UserId:     c.UserId,
				TeamId:     c.TeamId,
				CampaignId: c.Id,
				RId:        r.RId,
				SendDate:   sendDate,
				Processing: processing,
			}
			err = tx.Save(m).Error
			if err != nil {
				log.WithFields(logrus.Fields{
					"email": t.Email,
				}).Errorf("error creating maillog entry: %v", err)
				tx.Rollback()
				return err
			}
		}
		recipientIndex++
	}
	return tx.Commit().Error
}

// postGenericCampaign handles the creation of a generic campaign.
// Generic campaigns don't require groups, templates, or sending profiles.
// They only need a landing page and create a single anonymous Result for tracking.
func postGenericCampaign(c *Campaign, sc Scope) error {
	// Validate the campaign
	err := c.Validate()
	if err != nil {
		return err
	}

	// Check to make sure the page exists
	if c.Page.Id, err = resolveRefID(db, "pages", c.Page.Id, c.Page.Name, sc, ErrPageNotFound); err != nil {
		return err
	}
	p, err := GetPage(c.Page.Id, sc)
	if err == gorm.ErrRecordNotFound {
		log.WithFields(logrus.Fields{
			"page": c.Page.Id,
		}).Error("Page does not exist")
		return ErrPageNotFound
	} else if err != nil {
		log.Error(err)
		return err
	}
	c.Page = p
	c.PageId = p.Id

	// Insert the campaign into the DB
	err = db.Save(c).Error
	if err != nil {
		log.Error(err)
		return err
	}
	err = AddEvent(&Event{Message: "Campaign Created"}, c.Id)
	if err != nil {
		log.Error(err)
	}

	// Create a single anonymous Result for tracking
	tx := db.Begin()
	r := &Result{
		BaseRecipient: BaseRecipient{
			FirstName: "Link 1",
			LastName:  "",
			Email:     "",
			Phone:     "",
		},
		Status:       StatusSending,
		CampaignId:   c.Id,
		UserId:       c.UserId,
		TeamId:       c.TeamId,
		SendDate:     c.CreatedDate,
		Reported:     false,
		ModifiedDate: c.CreatedDate,
		SMSTarget:    false,
	}

	err = r.GenerateId(tx)
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return err
	}

	err = tx.Save(r).Error
	if err != nil {
		log.WithFields(logrus.Fields{
			"campaign_id": c.Id,
		}).Errorf("error creating result for generic campaign: %v", err)
		tx.Rollback()
		return err
	}
	c.Results = append(c.Results, *r)

	// Note: We do NOT create MailLog or SMSLog entries for generic campaigns
	// because there is nothing to send - users distribute the links manually

	log.WithFields(logrus.Fields{
		"campaign_id": c.Id,
		"rid":         r.RId,
	}).Info("Created generic campaign with tracking link")

	return tx.Commit().Error
}

// GenerateCampaignLink creates a new tracking link (Result) for a generic campaign.
// This allows users to generate additional unique URLs on demand.
// If customName is provided, it will be used as the link name; otherwise auto-generates (Link 1, Link 2, etc.)
func GenerateCampaignLink(campaignId int64, sc Scope, customName string) (*Result, error) {
	// Get the campaign
	c, err := GetCampaign(campaignId, sc)
	if err != nil {
		return nil, err
	}

	// Verify this is a generic campaign
	if c.Type != "generic" {
		return nil, ErrCampaignNotGeneric
	}

	// Verify the campaign is not completed
	if c.Status == CampaignComplete {
		return nil, ErrCampaignCompleted
	}

	// Count existing results to determine the link number
	var count int64
	err = db.Model(&Result{}).Where("campaign_id = ?", campaignId).Count(&count).Error
	if err != nil {
		return nil, err
	}

	// Use custom name if provided, otherwise auto-generate
	var linkName string
	if customName != "" {
		linkName = customName
	} else {
		// Create link name using simple string concatenation
		linkNumber := count + 1
		linkName = "Link "
		// Convert number to string manually for simple cases
		if linkNumber < 10 {
			linkName += string(rune('0' + linkNumber))
		} else if linkNumber < 100 {
			linkName += string(rune('0'+linkNumber/10)) + string(rune('0'+linkNumber%10))
		} else {
			// For larger numbers, just use the count
			linkName += string(rune('0'+linkNumber/100)) + string(rune('0'+(linkNumber/10)%10)) + string(rune('0'+linkNumber%10))
		}
	}

	// Create a new Result
	tx := db.Begin()
	r := &Result{
		BaseRecipient: BaseRecipient{
			FirstName: linkName,
			LastName:  "",
			Email:     "",
			Phone:     "",
		},
		Status:       StatusSending,
		CampaignId:   campaignId,
		UserId:       c.UserId,
		TeamId:       c.TeamId,
		SendDate:     time.Now().UTC(),
		Reported:     false,
		ModifiedDate: time.Now().UTC(),
		SMSTarget:    false,
	}

	err = r.GenerateId(tx)
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return nil, err
	}

	err = tx.Save(r).Error
	if err != nil {
		log.WithFields(logrus.Fields{
			"campaign_id": campaignId,
		}).Errorf("error creating new link for generic campaign: %v", err)
		tx.Rollback()
		return nil, err
	}

	err = tx.Commit().Error
	if err != nil {
		return nil, err
	}

	// Add a "Link Created" event with the RId as the email field for timeline matching
	err = AddEvent(&Event{Message: "Link Created", Email: r.RId}, campaignId)
	if err != nil {
		log.Warnf("error adding Link Created event: %v", err)
	}

	log.WithFields(logrus.Fields{
		"campaign_id": campaignId,
		"rid":         r.RId,
		"link_number": count + 1,
	}).Info("Generated new tracking link for generic campaign")

	return r, nil
}

// saveCampaignGroups records the groups a campaign was created with, so it can be copied later.
func saveCampaignGroups(tx *gorm.DB, cid int64, groups []Group) error {
	seen := map[int64]bool{}
	for _, g := range groups {
		if seen[g.Id] {
			continue
		}
		seen[g.Id] = true
		if err := tx.Exec("INSERT INTO campaign_groups (campaign_id, group_id) VALUES (?, ?)", cid, g.Id).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetCampaignGroups returns the id and name of the groups a campaign was
// created with that still exist in the scope's team.
func GetCampaignGroups(cid int64, sc Scope) ([]Group, error) {
	gs := []Group{}
	err := db.Table("groups").Select("groups.id, groups.name").
		Joins("JOIN campaign_groups cg ON cg.group_id = groups.id").
		Where("cg.campaign_id = ? AND groups.team_id = ?", cid, sc.TeamId).
		Scan(&gs).Error
	return gs, err
}

// DeleteCampaign deletes the specified campaign
func DeleteCampaign(id int64) error {
	log.WithFields(logrus.Fields{
		"campaign_id": id,
	}).Info("Deleting campaign")
	if err := db.Exec("DELETE FROM campaign_groups WHERE campaign_id = ?", id).Error; err != nil {
		log.Error(err)
		return err
	}
	// Delete all the campaign results
	err := db.Where("campaign_id=?", id).Delete(&Result{}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	err = db.Where("campaign_id=?", id).Delete(&Event{}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	err = db.Where("campaign_id=?", id).Delete(&MailLog{}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	err = db.Where("campaign_id=?", id).Delete(&SMSLog{}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	// Delete the campaign
	err = db.Delete(&Campaign{Id: id}).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// DeleteCampaigns deletes multiple campaigns of the scope's team by their IDs.
func DeleteCampaigns(ids []int64, sc Scope) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	log.WithFields(logrus.Fields{
		"campaign_ids": ids,
		"team_id":      sc.TeamId,
	}).Info("Bulk deleting campaigns")

	var campaigns []Campaign
	err := db.Where("id IN (?) AND team_id = ?", ids, sc.TeamId).Find(&campaigns).Error
	if err != nil {
		log.Error(err)
		return 0, err
	}

	// Get the IDs of campaigns that actually belong to this team
	validIds := make([]int64, 0, len(campaigns))
	for _, c := range campaigns {
		validIds = append(validIds, c.Id)
	}

	if len(validIds) == 0 {
		return 0, nil
	}

	// Start a transaction
	tx := db.Begin()

	// Delete all related records for the valid campaigns
	err = tx.Where("campaign_id IN (?)", validIds).Delete(&Result{}).Error
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return 0, err
	}

	err = tx.Where("campaign_id IN (?)", validIds).Delete(&Event{}).Error
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return 0, err
	}

	err = tx.Where("campaign_id IN (?)", validIds).Delete(&MailLog{}).Error
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return 0, err
	}

	err = tx.Where("campaign_id IN (?)", validIds).Delete(&SMSLog{}).Error
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return 0, err
	}

	// Delete the campaigns
	err = tx.Where("id IN (?)", validIds).Delete(&Campaign{}).Error
	if err != nil {
		log.Error(err)
		tx.Rollback()
		return 0, err
	}

	err = tx.Commit().Error
	if err != nil {
		log.Error(err)
		return 0, err
	}

	return len(validIds), nil
}

// CompleteCampaign effectively "ends" a campaign.
// Any future emails clicked will return a simple "404" page.
func CompleteCampaign(id int64, sc Scope) error {
	log.WithFields(logrus.Fields{
		"campaign_id": id,
	}).Info("Marking campaign as complete")
	c, err := GetCampaign(id, sc)
	if err != nil {
		return err
	}
	// Delete any maillogs still set to be sent out, preventing future emails
	err = db.Where("campaign_id=?", id).Delete(&MailLog{}).Error
	if err != nil {
		log.Error(err)
		return err
	}

	// Delete any smslogs still set to be sent out, preventing future SMS messages
	err = db.Where("campaign_id=?", id).Delete(&SMSLog{}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	// Don't overwrite original completed time
	if c.Status == CampaignComplete {
		return nil
	}
	// Mark the campaign as complete
	c.CompletedDate = time.Now().UTC()
	c.Status = CampaignComplete
	err = db.Model(&Campaign{}).Where("id=? and team_id=?", id, sc.TeamId).
		Select([]string{"completed_date", "status"}).UpdateColumns(&c).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// ReplyRecord is a single reply event, joined to its campaign for display.
type ReplyRecord struct {
	EventId      int64           `json:"event_id"`
	CampaignId   int64           `json:"campaign_id"`
	CampaignName string          `json:"campaign_name"`
	Email        string          `json:"email"`
	Time         time.Time       `json:"time"`
	Message      *MessageContent `json:"message,omitempty"`
}

// GetReplies returns reply events across the team's campaigns, most recent
// first. A campaignId above zero narrows to a single campaign.
func GetReplies(sc Scope, campaignId int64, limit int) ([]ReplyRecord, error) {
	replies := []ReplyRecord{}

	// Load through the Event model rather than scanning into an anonymous
	// struct. A raw Scan bypasses the AfterFind hook, which is what decrypts
	// Details, and reimplementing that here would mean two decrypt paths to
	// keep in agreement. Campaign names are resolved in a second query below.
	events := []Event{}
	query := db.Table("events").
		Select("events.*").
		Joins("JOIN campaigns ON campaigns.id = events.campaign_id").
		Where("campaigns.team_id = ? AND events.message = ?", sc.TeamId, EventReplied)

	if campaignId > 0 {
		query = query.Where("events.campaign_id = ?", campaignId)
	}

	err := query.Order("events.time DESC").Limit(limit).Find(&events).Error
	if err != nil {
		return replies, err
	}

	names, err := campaignNamesForEvents(events)
	if err != nil {
		return replies, err
	}

	for _, e := range events {
		record := ReplyRecord{
			EventId:      e.Id,
			CampaignId:   e.CampaignId,
			CampaignName: names[e.CampaignId],
			Email:        e.Email,
			Time:         e.Time,
		}
		// Details is already decrypted by AfterFind, and cleared by it if the
		// value could not be read, so an unreadable row yields no message.
		if e.Details != "" {
			details := EventDetails{}
			if jerr := json.Unmarshal([]byte(e.Details), &details); jerr == nil {
				record.Message = details.Message
			}
		}
		replies = append(replies, record)
	}

	return replies, nil
}

// campaignNamesForEvents maps campaign id to name for the campaigns referenced
// by the given events.
func campaignNamesForEvents(events []Event) (map[int64]string, error) {
	names := map[int64]string{}
	ids := []int64{}
	for _, e := range events {
		if _, ok := names[e.CampaignId]; !ok {
			names[e.CampaignId] = ""
			ids = append(ids, e.CampaignId)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}

	rows := []struct {
		Id   int64
		Name string
	}{}
	err := db.Table("campaigns").Select("id, name").Where("id IN (?)", ids).Scan(&rows).Error
	if err != nil {
		return names, err
	}
	for _, r := range rows {
		names[r.Id] = r.Name
	}
	return names, nil
}

// CampaignRef identifies a campaign in an in-use listing.
type CampaignRef struct {
	Id   int64  `json:"id"`
	Name string `json:"name"`
}

var inUseColumns = map[string]string{
	"page":         "page_id",
	"template":     "template_id",
	"sms_template": "sms_template_id",
	"smtp":         "smtp_id",
	"sms":          "sms_id",
}

// RunningCampaignsUsing lists the workspace's unfinished campaigns that read the given item live.
func RunningCampaignsUsing(kind string, id int64, s Scope) ([]CampaignRef, error) {
	col, ok := inUseColumns[kind]
	if !ok {
		return nil, fmt.Errorf("unknown kind %q", kind)
	}
	cond := "campaigns." + col + " = ?"
	args := []interface{}{s.TeamId, CampaignComplete, id}
	if kind == "sms" {
		cond = "(" + cond + " OR campaigns.page_id IN (SELECT id FROM pages WHERE mfa_sms_profile_id = ?))"
		args = append(args, id)
	}
	refs := []CampaignRef{}
	err := db.Table("campaigns").Select("DISTINCT campaigns.id, campaigns.name").
		Where("campaigns.team_id = ? AND campaigns.status <> ? AND "+cond, args...).
		Order("campaigns.name, campaigns.id").Scan(&refs).Error
	return refs, err
}
