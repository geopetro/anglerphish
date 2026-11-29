package models

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
	"github.com/oschwald/maxminddb-golang"
)

type mmCity struct {
	GeoPoint mmGeoPoint `maxminddb:"location"`
}

type mmGeoPoint struct {
	Latitude  float64 `maxminddb:"latitude"`
	Longitude float64 `maxminddb:"longitude"`
}

// Result contains the fields for a result object,
// which is a representation of a target in a campaign.
type Result struct {
	Id           int64     `json:"-"`
	CampaignId   int64     `json:"-"`
	UserId       int64     `json:"-"`
	TeamId       int64     `json:"-" gorm:"column:team_id"`
	RId          string    `json:"id"`
	Status       string    `json:"status" sql:"not null"`
	IP           string    `json:"ip"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	SendDate     time.Time `json:"send_date"`
	Reported     bool      `json:"reported" sql:"not null"`
	Replied      bool      `json:"replied" sql:"not null;default:false"`
	ModifiedDate time.Time `json:"modified_date"`
	SMSTarget    bool      `json:"sms_target" sql:"default:false"`
	MFALinkSent  int       `json:"mfa_link_sent" sql:"default:0"`
	BaseRecipient
}

// BeforeSave keeps full-row saves from overwriting the counter that
// ReserveLinkMFASend increments atomically.
func (r *Result) BeforeSave(scope *gorm.Scope) error {
	scope.Search.Omit(append(scope.OmitAttrs(), "mfa_link_sent")...)
	return nil
}

func (r *Result) createEvent(status string, details interface{}) (*Event, error) {
	// Choose the contact field based on the campaign type
	contactField := r.Email
	if r.SMSTarget {
		// For SMS campaigns, use the phone number
		contactField = r.Phone
	}
	// For generic campaigns (no email or phone), use the RId to identify events
	if contactField == "" {
		contactField = r.RId
	}

	e := &Event{Email: contactField, Message: status}
	if details != nil {
		dj, err := json.Marshal(details)
		if err != nil {
			return nil, err
		}
		e.Details = string(dj)
	}
	AddEvent(e, r.CampaignId)
	return e, nil
}

// HandleEmailSent updates a Result to indicate that the email has been
// successfully sent to the remote SMTP server
func (r *Result) HandleEmailSent() error {
	event, err := r.createEvent(EventSent, nil)
	if err != nil {
		return err
	}
	r.SendDate = event.Time
	r.Status = EventSent
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleSMSSent updates a Result to indicate that the SMS has been
// successfully sent to the remote SMS provider
func (r *Result) HandleSMSSent() error {
	event, err := r.createEvent(EventSMSSent, nil)
	if err != nil {
		return err
	}
	r.SendDate = event.Time
	r.Status = EventSMSSent
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleSMSError updates a Result to indicate that there was an error when
// attempting to send the SMS to the remote SMS provider.
func (r *Result) HandleSMSError(err error) error {
	event, err := r.createEvent(EventSMSError, EventError{Error: err.Error()})
	if err != nil {
		return err
	}
	r.Status = Error
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleSMSBackoff updates a Result to indicate that the SMS received a
// temporary error and needs to be retried
func (r *Result) HandleSMSBackoff(err error, sendDate time.Time) error {
	event, err := r.createEvent(EventSMSError, EventError{Error: err.Error()})
	if err != nil {
		return err
	}
	r.Status = StatusRetry
	r.SendDate = sendDate
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleEmailError updates a Result to indicate that there was an error when
// attempting to send the email to the remote SMTP server.
func (r *Result) HandleEmailError(err error) error {
	event, err := r.createEvent(EventSendingError, EventError{Error: err.Error()})
	if err != nil {
		return err
	}
	r.Status = Error
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleEmailBackoff updates a Result to indicate that the email received a
// temporary error and needs to be retried
func (r *Result) HandleEmailBackoff(err error, sendDate time.Time) error {
	event, err := r.createEvent(EventSendingError, EventError{Error: err.Error()})
	if err != nil {
		return err
	}
	r.Status = StatusRetry
	r.SendDate = sendDate
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleEmailOpened updates a Result in the case where the recipient opened the
// email.
func (r *Result) HandleEmailOpened(details EventDetails) error {
	event, err := r.createEvent(EventOpened, details)
	if err != nil {
		return err
	}
	// Don't update the status if the user already clicked the link,
	// submitted data, opened a tracked attachment or ran a macro (which rank higher).
	if r.Status == EventClicked || r.Status == EventDataSubmit || r.Status == EventAttachmentOpened || r.Status == EventMacroExecuted {
		return nil
	}
	r.Status = EventOpened
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleAttachmentOpened updates a Result when the recipient opened a tracked
// attachment. Opening an attachment implies the email was opened, so this ranks
// above Email Opened but never downgrades a Clicked/MacroExecuted/DataSubmit result.
func (r *Result) HandleAttachmentOpened(details EventDetails) error {
	event, err := r.createEvent(EventAttachmentOpened, details)
	if err != nil {
		return err
	}
	if r.Status == EventClicked || r.Status == EventDataSubmit || r.Status == EventMacroExecuted {
		return nil
	}
	r.Status = EventAttachmentOpened
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleMacroExecuted updates a Result when a macro in an attachment called
// back with the recipient's id. It ranks above Clicked Link and below
// Submitted Data, and implies the attachment and email were opened.
func (r *Result) HandleMacroExecuted(details EventDetails) error {
	event, err := r.createEvent(EventMacroExecuted, details)
	if err != nil {
		return err
	}
	if r.Status == EventDataSubmit {
		return nil
	}
	r.Status = EventMacroExecuted
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleClickedLink updates a Result in the case where the recipient clicked
// the link in an email.
func (r *Result) HandleClickedLink(details EventDetails) error {
	event, err := r.createEvent(EventClicked, details)
	if err != nil {
		return err
	}
	// Don't update the status if the user has already submitted data via the
	// landing page form or ran a macro.
	if r.Status == EventDataSubmit || r.Status == EventMacroExecuted {
		return nil
	}
	r.Status = EventClicked
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleFormSubmit updates a Result in the case where the recipient submitted
// credentials to the form on a Landing Page.
func (r *Result) HandleFormSubmit(details EventDetails) error {
	event, err := r.createEvent(EventDataSubmit, details)
	if err != nil {
		return err
	}
	r.Status = EventDataSubmit
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleEmailReport updates a Result in the case where they report a simulated
// phishing email using the HTTP handler.
func (r *Result) HandleEmailReport(details EventDetails) error {
	event, err := r.createEvent(EventReported, details)
	if err != nil {
		return err
	}
	r.Reported = true
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleMFACodeSent records when an MFA code is sent to the target
func (r *Result) HandleMFACodeSent(details EventDetails) error {
	event, err := r.createEvent(EventMFACodeSent, details)
	if err != nil {
		return err
	}
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleMFACodeSendError records when an MFA SMS failed to be delivered to the provider.
// The error reason is stored using the same EventError struct as email/SMS errors
// so it renders identically in the campaign results timeline (expandable "View Details").
func (r *Result) HandleMFACodeSendError(err error) error {
	event, createErr := r.createEvent(EventMFACodeSendError, EventError{Error: err.Error()})
	if createErr != nil {
		return createErr
	}
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleMFACodeVerified records when an MFA code is successfully verified
func (r *Result) HandleMFACodeVerified(details EventDetails) error {
	event, err := r.createEvent(EventMFACodeVerified, details)
	if err != nil {
		return err
	}
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleMFACodeFailed records when an MFA code verification fails
func (r *Result) HandleMFACodeFailed(details EventDetails) error {
	event, err := r.createEvent(EventMFACodeFailed, details)
	if err != nil {
		return err
	}
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// HandleEmailReply updates a Result in the case where they reply to a simulated
// phishing email.
func (r *Result) HandleEmailReply(details EventDetails) error {
	event, err := r.createEvent(EventReplied, details)
	if err != nil {
		return err
	}

	// Store IP and geolocation if provided in details
	if details.Browser != nil {
		if ip, ok := details.Browser["address"]; ok && ip != "" {
			if err := r.UpdateGeo(ip); err != nil {
				log.Warnf("Failed to update geo for reply IP: %v", err)
				// Continue anyway - don't fail the reply recording
			}
		}
	}

	r.Replied = true
	// Don't update the status if the user has already submitted data via the
	// landing page form or ran a macro.
	if r.Status != EventDataSubmit && r.Status != EventMacroExecuted {
		r.Status = EventReplied
	}
	r.ModifiedDate = event.Time
	return db.Save(r).Error
}

// UpdateGeo updates the latitude and longitude of the result in
// the database given an IP address
func (r *Result) UpdateGeo(addr string) error {
	// Open a connection to the maxmind db
	mmdb, err := maxminddb.Open("static/db/geolite2-city.mmdb")
	if err != nil {
		log.Fatal(err)
	}
	defer mmdb.Close()
	ip := net.ParseIP(addr)
	var city mmCity
	// Get the record
	err = mmdb.Lookup(ip, &city)
	if err != nil {
		return err
	}
	// Update the database with the record information
	r.IP = addr
	r.Latitude = city.GeoPoint.Latitude
	r.Longitude = city.GeoPoint.Longitude
	return db.Save(r).Error
}

func generateResultId() (string, error) {
	const alphaNum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	k := make([]byte, 7)
	for i := range k {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphaNum))))
		if err != nil {
			return "", err
		}
		k[i] = alphaNum[idx.Int64()]
	}
	return string(k), nil
}

// GenerateId generates a unique key to represent the result
// in the database
func (r *Result) GenerateId(tx *gorm.DB) error {
	// Keep trying until we generate a unique key (shouldn't take more than one or two iterations)
	for {
		rid, err := generateResultId()
		if err != nil {
			return err
		}
		r.RId = rid
		err = tx.Table("results").Where("r_id=?", r.RId).First(&Result{}).Error
		if err == gorm.ErrRecordNotFound {
			break
		}
	}
	return nil
}

// GetResult returns the Result object from the database
// given the ResultId
func GetResult(rid string) (Result, error) {
	r := Result{}
	err := db.Where("r_id=?", rid).First(&r).Error
	if err != nil {
		// Log detailed information for debugging
		log.Errorf("Failed to find result with rid='%s': %v", rid, err)

		// Try looking up with a LIKE query in case there's minor formatting issues
		var count int
		db.Model(&Result{}).Where("r_id LIKE ?", "%"+rid+"%").Count(&count)
		if count > 0 {
			log.Infof("Found %d potential matches for rid '%s' using LIKE query", count, rid)

			// Grab the first match as a fallback
			var results []Result
			err2 := db.Where("r_id LIKE ?", "%"+rid+"%").Limit(1).Find(&results).Error
			if err2 == nil && len(results) > 0 {
				r = results[0]
				log.Infof("Using closest match: rid='%s' for reported rid='%s'", r.RId, rid)
				return r, nil
			}
		}
	}
	return r, err
}
