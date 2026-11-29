package models

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	log "github.com/gophish/gophish/logger"
)

// Page contains the fields used for a Page model
type Page struct {
	Id                 int64     `json:"id" gorm:"column:id; primary_key:yes"`
	UserId             int64     `json:"created_by" gorm:"column:user_id"`
	TeamId             int64     `json:"-" gorm:"column:team_id"`
	Name               string    `json:"name"`
	HTML               string    `json:"html" gorm:"column:html"`
	CaptureCredentials bool      `json:"capture_credentials" gorm:"column:capture_credentials"`
	CapturePasswords   bool      `json:"capture_passwords" gorm:"column:capture_passwords"`
	RedirectURL        string    `json:"redirect_url" gorm:"column:redirect_url"`
	ModifiedDate       time.Time `json:"modified_date"`
	// MFA Configuration
	EnableMFA       bool   `json:"enable_mfa" gorm:"column:enable_mfa;default:false"`
	MFASMSProfileId int64  `json:"mfa_sms_profile_id" gorm:"column:mfa_sms_profile_id;default:0"`
	MFAFrom         string `json:"mfa_from" gorm:"column:mfa_from"`
	MFAMessage      string `json:"mfa_message" gorm:"column:mfa_message"`
	MFACodeLength   int    `json:"mfa_code_length" gorm:"column:mfa_code_length;default:6"`
	MFACodeType     string `json:"mfa_code_type" gorm:"column:mfa_code_type;default:'numeric'"`
	MFAInjectPage   bool   `json:"mfa_inject_page" gorm:"column:mfa_inject_page;default:true"`
	MFAPageHTML     string `json:"mfa_page_html" gorm:"column:mfa_page_html;type:text"`
}

// ErrPageNameNotSpecified is thrown if the name of the landing page is blank.
var ErrPageNameNotSpecified = errors.New("Page Name not specified")

// ErrPageNameInUse is returned when another page of the team has the name.
var ErrPageNameInUse = errors.New("Page name already in use")

// ErrRedirectUrlNotSpecified is thrown if the name of the landing page is blank.
// var ErrRedirectUrlNotSpecified = errors.New("Redirect URL not specified")

// parseHTML parses the page HTML on save to handle the
// capturing (or lack thereof!) of credentials and passwords
func (p *Page) parseHTML() error {
	d, err := goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	if err != nil {
		return err
	}
	forms := d.Find("form")
	forms.Each(func(i int, f *goquery.Selection) {
		// We always want the submitted events to be
		// sent to our server
		f.SetAttr("action", "")
		if p.CaptureCredentials {
			// If we don't want to capture passwords,
			// find all the password fields and remove the "name" attribute.
			if !p.CapturePasswords {
				inputs := f.Find("input")
				inputs.Each(func(j int, input *goquery.Selection) {
					if t, _ := input.Attr("type"); strings.EqualFold(t, "password") {
						input.RemoveAttr("name")
					}
				})
			} else {
				// If the user chooses to re-enable the capture passwords setting,
				// we need to re-add the name attribute
				inputs := f.Find("input")
				inputs.Each(func(j int, input *goquery.Selection) {
					if t, _ := input.Attr("type"); strings.EqualFold(t, "password") {
						input.SetAttr("name", "password")
					}
				})
			}
		} else {
			// Otherwise, remove the name from all
			// inputs.
			inputFields := f.Find("input")
			inputFields.Each(func(j int, input *goquery.Selection) {
				input.RemoveAttr("name")
			})
		}
	})
	p.HTML, err = d.Html()
	return err
}

// ErrMFAMessageNoCode is returned when an MFA message lacks the code placeholder.
var ErrMFAMessageNoCode = errors.New("The SMS message must contain {{.Code}}")

// ErrMFAMessageTooLong is returned when an MFA message exceeds one SMS.
var ErrMFAMessageTooLong = errors.New("The SMS message must fit in 160 characters")

// PhoneInputName returns the name of the page's phone field (an input, select
// or textarea named "phone" in any case), or "" when the page has none.
func (p *Page) PhoneInputName() string {
	d, err := goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	if err != nil {
		return ""
	}
	name := ""
	d.Find("input, select, textarea").EachWithBreak(func(_ int, f *goquery.Selection) bool {
		if n, ok := f.Attr("name"); ok && strings.EqualFold(n, "phone") {
			name = n
			return false
		}
		return true
	})
	return name
}

func (p *Page) validateMFAMessage() error {
	if !p.EnableMFA || p.MFAMessage == "" {
		return nil
	}
	if !strings.Contains(p.MFAMessage, "{{.Code}}") {
		return ErrMFAMessageNoCode
	}
	if utf8.RuneCountInString(p.MFAMessage) > 160 {
		return ErrMFAMessageTooLong
	}
	return nil
}

// Validate ensures that a page contains the appropriate details
func (p *Page) Validate() error {
	if p.Name == "" {
		return ErrPageNameNotSpecified
	}
	if err := p.validateMFAMessage(); err != nil {
		return err
	}
	// if p.RedirectURL == "" {
	// 	return ErrRedirectUrlNotSpecified
	// }
	// If the user specifies to capture passwords,
	// we automatically capture credentials
	if p.CapturePasswords && !p.CaptureCredentials {
		p.CaptureCredentials = true
	}
	if err := ValidateTemplate(p.HTML); err != nil {
		return err
	}
	if err := ValidateTemplate(p.RedirectURL); err != nil {
		return err
	}
	return p.parseHTML()
}

// GetPages returns the pages of the scope's team.
func GetPages(s Scope) ([]Page, error) {
	ps := []Page{}
	err := db.Where("team_id=?", s.TeamId).Find(&ps).Error
	if err != nil {
		log.Error(err)
		return ps, err
	}
	return ps, err
}

// GetPage returns the page with the given id in the scope's team.
func GetPage(id int64, s Scope) (Page, error) {
	p := Page{}
	err := db.Where("team_id=? and id=?", s.TeamId, id).Find(&p).Error
	if err != nil {
		log.Error(err)
	}
	return p, err
}

// GetPageByName returns the page with the given name in the scope's team.
func GetPageByName(n string, s Scope) (Page, error) {
	p := Page{}
	err := db.Where("team_id=? and name=?", s.TeamId, n).Find(&p).Error
	if err != nil {
		log.Error(err)
	}
	return p, err
}

// PostPage creates a new page in the database.
func PostPage(p *Page) error {
	p.Id = 0
	err := p.Validate()
	if err != nil {
		log.Error(err)
		return err
	}
	if err = checkNameFree("pages", p.Name, Scope{TeamId: p.TeamId}, 0, ErrPageNameInUse); err != nil {
		return err
	}
	// Insert into the DB
	err = db.Save(p).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// PutPage edits an existing Page of p.TeamId. The creator is kept.
// Per the PUT Method RFC, it presumes all data for a page is provided.
func PutPage(p *Page) error {
	err := p.Validate()
	if err != nil {
		return err
	}
	if p.UserId, err = teamRowCreator("pages", p.Id, p.TeamId); err != nil {
		return err
	}
	if err = checkNameFree("pages", p.Name, Scope{TeamId: p.TeamId}, p.Id, ErrPageNameInUse); err != nil {
		return err
	}
	err = db.Where("id=? and team_id=?", p.Id, p.TeamId).Save(p).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// DeletePage deletes an existing page in the database.
func DeletePage(id int64, s Scope) error {
	err := db.Where("team_id=?", s.TeamId).Delete(Page{Id: id}).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// DeletePages deletes multiple pages in the database.
// It verifies that each page belongs to the scope's team before deletion.
func DeletePages(ids []int64, s Scope) error {
	// Start a transaction
	tx := db.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	for _, id := range ids {
		p := Page{}
		err := tx.Where("team_id=? and id=?", s.TeamId, id).First(&p).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		// Delete the page
		err = tx.Where("team_id=?", s.TeamId).Delete(Page{Id: id}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}
	}

	return tx.Commit().Error
}
