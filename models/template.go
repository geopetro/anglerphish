package models

import (
	"errors"
	"fmt"
	"net/mail"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
)

// Template models hold the attributes for an email template to be sent to targets
type Template struct {
	Id                int64        `json:"id" gorm:"column:id; primary_key:yes"`
	UserId            int64        `json:"created_by" gorm:"column:user_id"`
	TeamId            int64        `json:"-" gorm:"column:team_id"`
	Name              string       `json:"name"`
	EnvelopeSender    string       `json:"envelope_sender"`
	Subject           string       `json:"subject"`
	Text              string       `json:"text"`
	HTML              string       `json:"html" gorm:"column:html"`
	EmbedRemoteImages bool         `json:"embed_remote_images" gorm:"column:embed_remote_images"`
	TrackAttachments  bool         `json:"track_attachments" gorm:"column:track_attachments"`
	ModifiedDate      time.Time    `json:"modified_date"`
	Attachments       []Attachment `json:"attachments"`
}

// ErrTemplateNameNotSpecified is thrown when a template name is not specified
var ErrTemplateNameNotSpecified = errors.New("Template name not specified")

// ErrTemplateNameInUse is returned when another template of the team has the name.
var ErrTemplateNameInUse = errors.New("Template name already in use")

// ErrTemplateMissingParameter is thrown when a needed parameter is not provided
var ErrTemplateMissingParameter = errors.New("Need to specify at least plaintext or HTML content")

// Validate checks the given template to make sure values are appropriate and complete
func (t *Template) Validate() error {
	switch {
	case t.Name == "":
		return ErrTemplateNameNotSpecified
	case t.Text == "" && t.HTML == "":
		return ErrTemplateMissingParameter
	case t.EnvelopeSender != "":
		_, err := mail.ParseAddress(t.EnvelopeSender)
		if err != nil {
			return err
		}
	}
	if err := ValidateTemplate(t.HTML); err != nil {
		return err
	}
	if err := ValidateTemplate(t.Text); err != nil {
		return err
	}
	for _, a := range t.Attachments {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("attachment %q: %w", a.Name, err)
		}
	}

	return nil
}

// GetTemplates returns the templates of the scope's team.
func GetTemplates(s Scope) ([]Template, error) {
	ts := []Template{}
	err := db.Where("team_id=?", s.TeamId).Find(&ts).Error
	if err != nil {
		log.Error(err)
		return ts, err
	}
	for i := range ts {
		// Get Attachments
		err = db.Where("template_id=?", ts[i].Id).Find(&ts[i].Attachments).Error
		if err == nil && len(ts[i].Attachments) == 0 {
			ts[i].Attachments = make([]Attachment, 0)
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			log.Error(err)
			return ts, err
		}
	}
	return ts, err
}

// GetTemplate returns the template with the given id in the scope's team.
func GetTemplate(id int64, s Scope) (Template, error) {
	t := Template{}
	err := db.Where("team_id=? and id=?", s.TeamId, id).Find(&t).Error
	if err != nil {
		log.Error(err)
		return t, err
	}

	// Get Attachments
	err = db.Where("template_id=?", t.Id).Find(&t.Attachments).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		log.Error(err)
		return t, err
	}
	if err == nil && len(t.Attachments) == 0 {
		t.Attachments = make([]Attachment, 0)
	}
	return t, err
}

// GetTemplateByName returns the template with the given name in the scope's team.
func GetTemplateByName(n string, s Scope) (Template, error) {
	t := Template{}
	err := db.Where("team_id=? and name=?", s.TeamId, n).Find(&t).Error
	if err != nil {
		log.Error(err)
		return t, err
	}

	// Get Attachments
	err = db.Where("template_id=?", t.Id).Find(&t.Attachments).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		log.Error(err)
		return t, err
	}
	if err == nil && len(t.Attachments) == 0 {
		t.Attachments = make([]Attachment, 0)
	}
	return t, err
}

// PostTemplate creates a new template in the database.
func PostTemplate(t *Template) error {
	// A create never reuses a sent id, which may belong to another team.
	t.Id = 0
	for i := range t.Attachments {
		t.Attachments[i].Id = 0
	}
	// Insert into the DB
	if err := t.Validate(); err != nil {
		return err
	}
	if err := checkNameFree("templates", t.Name, Scope{TeamId: t.TeamId}, 0, ErrTemplateNameInUse); err != nil {
		return err
	}
	err := db.Save(t).Error
	if err != nil {
		log.Error(err)
		return err
	}

	// Save every attachment
	for i := range t.Attachments {
		t.Attachments[i].TemplateId = t.Id
		err := db.Save(&t.Attachments[i]).Error
		if err != nil {
			log.Error(err)
			return err
		}
	}
	return nil
}

// PutTemplate edits an existing template of t.TeamId. The creator is kept.
// Per the PUT Method RFC, it presumes all data for a template is provided.
func PutTemplate(t *Template) error {
	for i := range t.Attachments {
		t.Attachments[i].Id = 0
	}
	if err := t.Validate(); err != nil {
		return err
	}
	existing := Template{}
	if err := db.Where("team_id=? and id=?", t.TeamId, t.Id).First(&existing).Error; err != nil {
		return err
	}
	t.UserId = existing.UserId
	if err := checkNameFree("templates", t.Name, Scope{TeamId: t.TeamId}, t.Id, ErrTemplateNameInUse); err != nil {
		return err
	}
	// Delete all attachments, and replace with new ones
	err := db.Where("template_id=?", t.Id).Delete(&Attachment{}).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		log.Error(err)
		return err
	}
	if err == gorm.ErrRecordNotFound {
		err = nil
	}
	for i := range t.Attachments {
		t.Attachments[i].TemplateId = t.Id
		err := db.Save(&t.Attachments[i]).Error
		if err != nil {
			log.Error(err)
			return err
		}
	}

	// Save final template
	err = db.Where("id=? and team_id=?", t.Id, t.TeamId).Save(t).Error
	if err != nil {
		log.Error(err)
		return err
	}
	return nil
}

// DeleteTemplate deletes an existing template of the scope's team.
func DeleteTemplate(id int64, s Scope) error {
	t := Template{}
	if err := db.Where("team_id=? and id=?", s.TeamId, id).First(&t).Error; err != nil {
		return err
	}
	// Delete attachments
	err := db.Where("template_id=?", id).Delete(&Attachment{}).Error
	if err != nil {
		log.Error(err)
		return err
	}

	// Finally, delete the template itself
	err = db.Where("team_id=?", s.TeamId).Delete(Template{Id: id}).Error
	if err != nil {
		log.Error(err)
		return err
	}
	return nil
}

// DeleteTemplates deletes multiple templates in the database.
// It verifies that each template belongs to the scope's team before deletion.
func DeleteTemplates(ids []int64, s Scope) error {
	// Start a transaction
	tx := db.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	for _, id := range ids {
		t := Template{}
		err := tx.Where("team_id=? and id=?", s.TeamId, id).First(&t).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		// Delete attachments
		err = tx.Where("template_id=?", id).Delete(&Attachment{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		// Delete the template
		err = tx.Where("team_id=?", s.TeamId).Delete(Template{Id: id}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}
	}

	return tx.Commit().Error
}
