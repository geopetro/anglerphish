package models

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gophish/gomail"
	log "github.com/gophish/gophish/logger"
	"github.com/gophish/gophish/mailer"
)

// MaxSendAttempts set to 8 since we exponentially backoff after each failed send
// attempt. This will give us a maximum send delay of 256 minutes, or about 4.2 hours.
var MaxSendAttempts = 8

// ErrMaxSendAttempts is thrown when the maximum number of sending attempts for a given
// MailLog is exceeded.
var ErrMaxSendAttempts = errors.New("max send attempts exceeded")

// Attachments with these file extensions have inline disposition
var embeddedFileExtensions = []string{".jpg", ".jpeg", ".png", ".gif"}

// MailLog is a struct that holds information about an email that is to be
// sent out.
type MailLog struct {
	Id          int64     `json:"-"`
	UserId      int64     `json:"-"`
	TeamId      int64     `json:"-" gorm:"column:team_id"`
	CampaignId  int64     `json:"campaign_id"`
	RId         string    `json:"id"`
	SendDate    time.Time `json:"send_date"`
	SendAttempt int       `json:"send_attempt"`
	Processing  bool      `json:"-"`

	cachedCampaign *Campaign
}

// GenerateMailLog creates a new maillog for the given campaign and
// result. It sets the initial send date to match the campaign's launch date.
func GenerateMailLog(c *Campaign, r *Result, sendDate time.Time) error {
	m := &MailLog{
		UserId:     c.UserId,
		TeamId:     c.TeamId,
		CampaignId: c.Id,
		RId:        r.RId,
		SendDate:   sendDate,
	}
	return db.Save(m).Error
}

// Backoff sets the MailLog SendDate to be the next entry in an exponential
// backoff. ErrMaxRetriesExceeded is thrown if this maillog has been retried
// too many times. Backoff also unlocks the maillog so that it can be processed
// again in the future.
func (m *MailLog) Backoff(reason error) error {
	r, err := GetResult(m.RId)
	if err != nil {
		return err
	}
	if m.SendAttempt == MaxSendAttempts {
		r.HandleEmailError(ErrMaxSendAttempts)
		return ErrMaxSendAttempts
	}
	// Add an error, since we had to backoff because of a
	// temporary error of some sort during the SMTP transaction
	m.SendAttempt++
	backoffDuration := math.Pow(2, float64(m.SendAttempt))
	m.SendDate = m.SendDate.Add(time.Minute * time.Duration(backoffDuration))
	var hint interface{ RetryDelay() time.Duration }
	if errors.As(reason, &hint) {
		if earliest := time.Now().UTC().Add(hint.RetryDelay()); earliest.After(m.SendDate) {
			m.SendDate = earliest
		}
	}
	err = db.Save(m).Error
	if err != nil {
		return err
	}
	err = r.HandleEmailBackoff(reason, m.SendDate)
	if err != nil {
		return err
	}
	err = m.Unlock()
	return err
}

// Unlock removes the processing flag so the maillog can be processed again
func (m *MailLog) Unlock() error {
	m.Processing = false
	return db.Save(&m).Error
}

// Lock sets the processing flag so that other processes cannot modify the maillog
func (m *MailLog) Lock() error {
	m.Processing = true
	return db.Save(&m).Error
}

// Error sets the error status on the models.Result that the
// maillog refers to. Since MailLog errors are permanent,
// this action also deletes the maillog.
func (m *MailLog) Error(e error) error {
	r, err := GetResult(m.RId)
	if err != nil {
		log.Warn(err)
		return err
	}
	err = r.HandleEmailError(e)
	if err != nil {
		log.Warn(err)
		return err
	}
	err = db.Delete(m).Error
	return err
}

// Success deletes the maillog from the database and updates the underlying
// campaign result.
func (m *MailLog) Success() error {
	r, err := GetResult(m.RId)
	if err != nil {
		return err
	}
	err = r.HandleEmailSent()
	if err != nil {
		return err
	}
	err = db.Delete(m).Error
	return err
}

func (m *MailLog) scope() Scope {
	return Scope{TeamId: m.TeamId, UserId: m.UserId}
}

// GetDialer returns a dialer based on the maillog campaign's SMTP configuration
func (m *MailLog) GetDialer() (mailer.Dialer, error) {
	c := m.cachedCampaign
	if c == nil {
		campaign, err := GetCampaignMailContext(m.CampaignId, m.scope())
		if err != nil {
			return nil, err
		}
		c = &campaign
	}
	return c.SMTP.GetDialer()
}

// CacheCampaign allows bulk-mail workers to cache the otherwise expensive
// campaign lookup operation by providing a pointer to the campaign here.
func (m *MailLog) CacheCampaign(campaign *Campaign) error {
	if campaign.Id != m.CampaignId {
		return fmt.Errorf("incorrect campaign provided for caching. expected %d got %d", m.CampaignId, campaign.Id)
	}
	m.cachedCampaign = campaign
	return nil
}

func (m *MailLog) GetSmtpFrom() (string, error) {
	c, err := GetCampaign(m.CampaignId, m.scope())
	if err != nil {
		return "", err
	}

	f, err := mail.ParseAddress(c.SMTP.FromAddress)
	return f.Address, err
}

// Generate fills in the details of a gomail.Message instance with
// the correct headers and body from the campaign and recipient listed in
// the maillog. We accept the gomail.Message as an argument so that the caller
// can choose to re-use the message across recipients.
func (m *MailLog) Generate(msg *gomail.Message) error {
	r, err := GetResult(m.RId)
	if err != nil {
		return err
	}
	c := m.cachedCampaign
	if c == nil {
		campaign, err := GetCampaignMailContext(m.CampaignId, m.scope())
		if err != nil {
			return err
		}
		c = &campaign
	}

	f, err := mail.ParseAddress(c.Template.EnvelopeSender)
	if err != nil {
		f, err = mail.ParseAddress(c.SMTP.FromAddress)
		if err != nil {
			return err
		}
	}
	msg.SetAddressHeader("From", f.Address, f.Name)

	recipientForTemplate := r.BaseRecipient
	if gv, gvErr := GetGlobalVariables(m.scope()); gvErr == nil {
		gv.ApplyTo(&recipientForTemplate)
	}
	ptx, err := NewPhishingTemplateContext(c, recipientForTemplate, r.RId)
	if err != nil {
		return err
	}
	ptx.TrackAttachments = c.Template.TrackAttachments

	// Add Message-Id header as described in RFC 2822.
	messageID, err := m.generateMessageID()
	if err != nil {
		return err
	}
	msg.SetHeader("Message-Id", messageID)

	// Parse the customHeader templates
	for _, header := range c.SMTP.Headers {
		key, err := ExecuteTemplate(header.Key, ptx)
		if err != nil {
			log.Warn(err)
		}

		value, err := ExecuteTemplate(header.Value, ptx)
		if err != nil {
			log.Warn(err)
		}

		// Add our header immediately
		msg.SetHeader(key, value)
	}

	// Parse remaining templates
	subject, err := ExecuteTemplate(c.Template.Subject, ptx)

	if err != nil {
		log.Warn(err)
	}
	// don't set Subject header if the subject is empty
	if subject != "" {
		msg.SetHeader("Subject", subject)
	}

	msg.SetHeader("To", r.FormatAddress())
	if c.Template.Text != "" {
		text, err := ExecuteTemplate(c.Template.Text, ptx)
		if err != nil {
			log.Warn(err)
		}
		msg.SetBody("text/plain", text)
	}
	if c.Template.HTML != "" {
		html, err := ExecuteTemplate(c.Template.HTML, ptx)
		if err != nil {
			log.Warn(err)
		}
		// Optionally inline remote images as CID attachments so they render
		// even when the recipient's mail client blocks remote content. Only the
		// open-tracking pixel is left remote so that open tracking keeps working.
		if c.Template.EmbedRemoteImages {
			var inlined []inlineImage
			html, inlined = embedRemoteImages(html, ptx.TrackingURL, inlineImageHTTPClient())
			for _, img := range inlined {
				embedInlineImage(msg, img)
			}
		}
		if c.Template.Text == "" {
			msg.SetBody("text/html", html)
		} else {
			msg.AddAlternative("text/html", html)
		}
	}
	// Attach the files
	for i := range c.Template.Attachments {
		addAttachment(msg, &c.Template.Attachments[i], ptx)
	}
	// Attach QR code file if size was specified
	if c.QRSize != "" {
		attachment := Attachment{
			Name:        ptx.QRName,
			Content:     ptx.QRBase64,
			Type:        "image/png",
			vanillaFile: true,
		}
		addAttachment(msg, &attachment, ptx)
	}

	return nil
}

// GetQueuedMailLogs returns the mail logs that are queued up for the given minute.
func GetQueuedMailLogs(t time.Time) ([]*MailLog, error) {
	ms := []*MailLog{}
	err := db.Where("send_date <= ? AND processing = ?", t, false).
		Find(&ms).Error
	if err != nil {
		log.Warn(err)
	}
	return ms, err
}

// GetMailLogsByCampaign returns all of the mail logs for a given campaign.
func GetMailLogsByCampaign(cid int64) ([]*MailLog, error) {
	ms := []*MailLog{}
	err := db.Where("campaign_id = ?", cid).Find(&ms).Error
	return ms, err
}

// LockMailLogs locks or unlocks a slice of maillogs for processing.
func LockMailLogs(ms []*MailLog, lock bool) error {
	tx := db.Begin()
	for i := range ms {
		ms[i].Processing = lock
		err := tx.Save(ms[i]).Error
		if err != nil {
			tx.Rollback()
			return err
		}
	}
	tx.Commit()
	return nil
}

// UnlockAllMailLogs removes the processing lock for all maillogs
// in the database. This is intended to be called when Gophish is started
// so that any previously locked maillogs can resume processing.
func UnlockAllMailLogs() error {
	return db.Model(&MailLog{}).Update("processing", false).Error
}

var maxBigInt = big.NewInt(math.MaxInt64)

// generateMessageID generates and returns a string suitable for an RFC 2822
// compliant Message-ID, e.g.:
// <1444789264909237300.3464.1819418242800517193@DESKTOP01>
//
// The following parameters are used to generate a Message-ID:
// - The nanoseconds since Epoch
// - The calling PID
// - A cryptographically random int64
// - The sending hostname
func (m *MailLog) generateMessageID() (string, error) {
	t := time.Now().UnixNano()
	pid := os.Getpid()
	rint, err := rand.Int(rand.Reader, maxBigInt)
	if err != nil {
		return "", err
	}
	h, err := os.Hostname()
	// If we can't get the hostname, we'll use localhost
	if err != nil {
		h = "localhost.localdomain"
	}
	msgid := fmt.Sprintf("<%d.%d.%d@%s>", t, pid, rint, h)
	return msgid, nil
}

// sanitizeAttachmentFilename replaces characters that are illegal or
// problematic in filenames across common operating systems (path separators,
// Windows-reserved characters, and control characters) with underscores. This
// matters because a templated filename can embed recipient data that ends up
// written to the recipient's disk. Path separators are replaced too, which
// neutralizes directory-traversal sequences like "../". Dots are preserved so
// the file extension stays intact. If nothing usable remains, a default name
// is returned.
func sanitizeAttachmentFilename(name string) string {
	sanitized := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	sanitized = strings.TrimSpace(sanitized)
	if sanitized == "" {
		return "attachment"
	}
	return sanitized
}

// Check if an attachment should have inline disposition based on
// its file extension.
func shouldEmbedAttachment(name string) bool {
	ext := filepath.Ext(name)
	for _, v := range embeddedFileExtensions {
		if strings.EqualFold(ext, v) {
			return true
		}
	}
	return false
}

// Add an attachment to a gomail message, with the Content-Disposition
// header set to inline or attachment depending on its file extension.
//
// The attachment is passed by pointer so that the "vanillaFile" classification
// determined in ApplyTemplate persists back to the caller's Attachment. This
// lets repeated sends in the same campaign batch skip reprocessing a file that
// contains no template variables, rather than unzipping/re-templating it once
// per recipient.
func addAttachment(msg *gomail.Message, a *Attachment, ptx PhishingTemplateContext) {
	// The displayed filename itself supports template variables, e.g.
	// "Invoice_{{.LastName}}.pdf". The file content is still classified using
	// the original name's extension inside ApplyTemplate.
	filename := a.Name
	if rendered, err := ExecuteTemplate(a.Name, ptx); err == nil {
		filename = rendered
	}
	// Strip any illegal filename characters the template may have produced
	// (e.g. path separators from recipient data) before it reaches the
	// recipient's disk.
	filename = sanitizeAttachmentFilename(filename)
	copyFunc := gomail.SetCopyFunc(func(w io.Writer) error {
		reader, err := a.ApplyTemplate(ptx)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, reader)
		return err
	})
	if shouldEmbedAttachment(filename) {
		msg.Embed(filename, copyFunc)
	} else {
		msg.Attach(filename, copyFunc)
	}
}

// ResendFailedEmailsInCampaign re-queues all results in Error or Retrying status
// for the given campaign by replacing existing MailLog rows and resetting their
// status to StatusSending. Returns the number of emails re-queued.
func ResendFailedEmailsInCampaign(cid int64, s Scope) (int, error) {
	c, err := GetCampaign(cid, s)
	if err != nil {
		return 0, err
	}
	if c.Status != CampaignInProgress {
		return 0, errors.New("campaign must be In Progress to resend emails")
	}
	if c.Type == "sms" || c.Type == "generic" {
		return 0, errors.New("resend is only available for email campaigns")
	}

	var results []Result
	if err := db.Where("campaign_id = ? AND (status = ? OR status = ?)", cid, Error, StatusRetry).Find(&results).Error; err != nil {
		return 0, err
	}
	if len(results) == 0 {
		return 0, nil
	}

	tx := db.Begin()
	count := 0
	for _, r := range results {
		// If a MailLog already exists (Retrying case), delete it so we can re-queue immediately.
		var existing MailLog
		if err := tx.Where("r_id = ?", r.RId).First(&existing).Error; err == nil {
			if err := tx.Delete(&existing).Error; err != nil {
				tx.Rollback()
				return 0, err
			}
		}

		m := MailLog{
			UserId:      c.UserId,
			TeamId:      c.TeamId,
			CampaignId:  cid,
			RId:         r.RId,
			SendDate:    time.Now().UTC(),
			SendAttempt: 0,
			Processing:  false,
		}
		if err := tx.Save(&m).Error; err != nil {
			tx.Rollback()
			return 0, err
		}

		r.Status = StatusSending
		r.ModifiedDate = time.Now().UTC()
		if err := tx.Save(&r).Error; err != nil {
			tx.Rollback()
			return 0, err
		}
		count++
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	// Fire-and-forget event
	if err := AddEvent(&Event{Message: "Failed Emails Re-queued"}, cid); err != nil {
		log.Error(err)
	}

	return count, nil
}

// ResendFailedEmail re-queues a single failed email result (identified by rid)
// within the given campaign for re-sending. Works for both Error and Retrying results.
func ResendFailedEmail(cid int64, rid string, s Scope) error {
	c, err := GetCampaign(cid, s)
	if err != nil {
		return err
	}
	if c.Status != CampaignInProgress {
		return errors.New("campaign must be In Progress to resend emails")
	}
	if c.Type == "sms" || c.Type == "generic" {
		return errors.New("resend is only available for email campaigns")
	}

	var r Result
	if err := db.Where("r_id = ? AND campaign_id = ?", rid, cid).First(&r).Error; err != nil {
		return err
	}
	if r.Status != Error && r.Status != StatusRetry {
		return errors.New("result is not in a failed state")
	}

	tx := db.Begin()

	// If a MailLog already exists (Retrying case), delete it so we can re-queue immediately.
	var existing MailLog
	if err := tx.Where("r_id = ?", rid).First(&existing).Error; err == nil {
		if err := tx.Delete(&existing).Error; err != nil {
			tx.Rollback()
			return err
		}
	}

	m := MailLog{
		UserId:      c.UserId,
		TeamId:      c.TeamId,
		CampaignId:  cid,
		RId:         r.RId,
		SendDate:    time.Now().UTC(),
		SendAttempt: 0,
		Processing:  false,
	}
	if err := tx.Save(&m).Error; err != nil {
		tx.Rollback()
		return err
	}

	r.Status = StatusSending
	r.ModifiedDate = time.Now().UTC()
	if err := tx.Save(&r).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Fire-and-forget event
	if err := AddEvent(&Event{Message: "Email Re-queued", Email: r.Email}, cid); err != nil {
		log.Error(err)
	}

	return nil
}
