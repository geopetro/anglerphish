package models

import (
	"errors"
	"time"
)

// ErrSMSTemplateNameNotSpecified indicates the name for the SMS template was not specified
var ErrSMSTemplateNameNotSpecified = errors.New("SMS template name not specified")

// ErrSMSTemplateNameInUse is returned when another SMS template of the team has the name.
var ErrSMSTemplateNameInUse = errors.New("SMS template name already in use")

// ErrSMSTemplateTextNotSpecified indicates the text for the SMS template was not specified
var ErrSMSTemplateTextNotSpecified = errors.New("SMS template text not specified")

// SMSTemplate contains the attributes for an SMS template
type SMSTemplate struct {
	Id           int64     `json:"id"`
	UserId       int64     `json:"created_by"`
	TeamId       int64     `json:"-" gorm:"column:team_id"`
	Name         string    `json:"name"`
	From         string    `json:"from" gorm:"column:from_sender"` // Optional sender override
	Text         string    `json:"text"`
	CharCount    int       `json:"char_count"`
	ModifiedDate time.Time `json:"modified_date"`
}

// Validate performs validation on an SMS template
func (s *SMSTemplate) Validate() error {
	if s.Name == "" {
		return ErrSMSTemplateNameNotSpecified
	}
	if s.Text == "" {
		return ErrSMSTemplateTextNotSpecified
	}
	return nil
}

// GetSMSTemplates returns the SMS templates of the scope's team.
func GetSMSTemplates(s Scope) ([]SMSTemplate, error) {
	ts := []SMSTemplate{}
	err := db.Where("team_id=?", s.TeamId).Find(&ts).Error
	return ts, err
}

// GetSMSTemplate returns the SMS template with the given id in the scope's team.
func GetSMSTemplate(id int64, s Scope) (SMSTemplate, error) {
	t := SMSTemplate{}
	err := db.Where("team_id=? and id=?", s.TeamId, id).Find(&t).Error
	return t, err
}

// GetSMSTemplateByName returns the SMS template with the given name in the scope's team.
func GetSMSTemplateByName(n string, s Scope) (SMSTemplate, error) {
	t := SMSTemplate{}
	err := db.Where("team_id=? and name=?", s.TeamId, n).Find(&t).Error
	return t, err
}

// PostSMSTemplate creates a new SMS template in the database.
func PostSMSTemplate(t *SMSTemplate) error {
	t.Id = 0
	if err := checkNameFree("sms_templates", t.Name, Scope{TeamId: t.TeamId}, 0, ErrSMSTemplateNameInUse); err != nil {
		return err
	}
	// Calculate the character count
	t.CharCount = len(t.Text)
	t.ModifiedDate = time.Now().UTC()
	return db.Save(t).Error
}

// PutSMSTemplate edits an existing SMS template in the database.
// Uses Updates() with a map to allow setting empty string values for the From field.
func PutSMSTemplate(t *SMSTemplate) error {
	if err := checkNameFree("sms_templates", t.Name, Scope{TeamId: t.TeamId}, t.Id, ErrSMSTemplateNameInUse); err != nil {
		return err
	}
	// Calculate the character count
	t.CharCount = len(t.Text)
	t.ModifiedDate = time.Now().UTC()
	// Use a map to explicitly set all fields including empty strings
	// GORM's Update(struct) omits zero values, but Updates(map) includes them
	return db.Model(&SMSTemplate{}).Where("id=? and team_id=?", t.Id, t.TeamId).Updates(map[string]interface{}{
		"name":          t.Name,
		"from_sender":   t.From,
		"text":          t.Text,
		"char_count":    t.CharCount,
		"modified_date": t.ModifiedDate,
	}).Error
}

// DeleteSMSTemplate deletes an existing SMS template in the database.
func DeleteSMSTemplate(id int64, s Scope) error {
	return db.Where("id = ? AND team_id = ?", id, s.TeamId).Delete(&SMSTemplate{}).Error
}

// DeleteSMSTemplates deletes multiple SMS templates of the scope's team.
func DeleteSMSTemplates(ids []int64, s Scope) error {
	return db.Where("id IN (?) AND team_id = ?", ids, s.TeamId).Delete(&SMSTemplate{}).Error
}

// TableName specifies the database tablename for Gorm to use
func (t SMSTemplate) TableName() string {
	return "sms_templates"
}
