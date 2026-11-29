package models

import (
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
)

// DraftCampaign is a struct representing a draft campaign
type DraftCampaign struct {
	Id                 int64       `json:"id"`
	UserId             int64       `json:"-"`
	TeamId             int64       `json:"-" gorm:"column:team_id"`
	Name               string      `json:"name" sql:"not null"`
	CreatedDate        time.Time   `json:"created_date"`
	ModifiedDate       time.Time   `json:"modified_date"`
	LaunchDate         time.Time   `json:"launch_date"`
	SendByDate         *time.Time  `json:"send_by_date"`
	DraftCampaignSetId int64       `json:"-"`
	TemplateId         int64       `json:"template_id"`
	Template           Template    `json:"template" gorm:"-"`
	SMSTemplateId      int64       `json:"sms_template_id"`
	SMSTemplate        SMSTemplate `json:"sms_template" gorm:"-"`
	PageId             int64       `json:"page_id"`
	Page               Page        `json:"page" gorm:"-"`
	SMTPId             int64       `json:"smtp_id"`
	SMTP               SMTP        `json:"smtp" gorm:"-"`
	SMSId              int64       `json:"sms_id"`
	SMS                SMS         `json:"sms,omitempty" gorm:"-"`
	URL                string      `json:"url"`
	URLParam           string      `json:"urlparam" sql:"column:urlparam"`
	QRSize             string      `json:"qrsize" sql:"column:qrsize"`
	HTTPAuth           bool        `json:"basicauth" sql:"column:basicauth"`
	RandomizeSendOrder bool        `json:"randomize_send_order" sql:"column:randomize_send_order"`
	Type               string      `json:"type" sql:"not null"`
	Groups             []Group     `json:"groups,omitempty"`
}

// Validate performs validation on a draft campaign
func (dc *DraftCampaign) Validate() error {
	// For drafts, we're more lenient - just require a name
	if dc.Name == "" {
		return ErrCampaignNameNotSpecified
	}

	// Set default type if not specified
	if dc.Type == "" {
		dc.Type = "email"
	}

	return nil
}

// getDetails retrieves the related entities for a draft campaign
func (dc *DraftCampaign) getDetails() error {
	sc := Scope{TeamId: dc.TeamId, UserId: dc.UserId}
	// Get the template
	if dc.Type == "email" && dc.TemplateId != 0 {
		t, err := GetTemplate(dc.TemplateId, sc)
		if err != nil {
			log.Error(err)
			return err
		}
		dc.Template = t
	}

	// Get the SMS template
	if dc.Type == "sms" && dc.SMSTemplateId != 0 {
		st, err := GetSMSTemplate(dc.SMSTemplateId, sc)
		if err != nil {
			log.Error(err)
			return err
		}
		dc.SMSTemplate = st
	}

	// Get the page
	if dc.PageId != 0 {
		p, err := GetPage(dc.PageId, sc)
		if err != nil {
			log.Error(err)
			return err
		}
		dc.Page = p
	}

	// Get the sending profile
	if dc.Type == "email" && dc.SMTPId != 0 {
		s, err := GetSMTP(dc.SMTPId, sc)
		if err != nil {
			log.Error(err)
			return err
		}
		dc.SMTP = s
	}

	// Get the SMS sending profile
	if dc.Type == "sms" && dc.SMSId != 0 {
		s, err := GetSMS(dc.SMSId, sc)
		if err != nil {
			log.Error(err)
			return err
		}
		dc.SMS = s
	}

	// Get the groups
	gs, err := GetGroupsByDraftCampaignId(dc.Id)
	if err != nil {
		log.Error(err)
		return err
	}
	dc.Groups = gs

	return nil
}

// getSummary loads only id+name for each related entity without fetching full
// objects or group targets. Used when displaying draft campaigns in the edit UI.
func (dc *DraftCampaign) getSummary() error {
	if dc.Type == "email" && dc.TemplateId != 0 {
		db.Select("id, name").Where("id = ? AND team_id = ?", dc.TemplateId, dc.TeamId).First(&dc.Template)
	}
	if dc.Type == "sms" && dc.SMSTemplateId != 0 {
		db.Select("id, name").Where("id = ? AND team_id = ?", dc.SMSTemplateId, dc.TeamId).First(&dc.SMSTemplate)
	}
	if dc.PageId != 0 {
		db.Select("id, name").Where("id = ? AND team_id = ?", dc.PageId, dc.TeamId).First(&dc.Page)
	}
	if dc.Type == "email" && dc.SMTPId != 0 {
		db.Select("id, name").Where("id = ? AND team_id = ?", dc.SMTPId, dc.TeamId).First(&dc.SMTP)
	}
	if dc.Type == "sms" && dc.SMSId != 0 {
		db.Select("id, name").Where("id = ? AND team_id = ?", dc.SMSId, dc.TeamId).First(&dc.SMS)
	}
	gs, err := GetGroupsByDraftCampaignId(dc.Id)
	if err != nil {
		return err
	}
	dc.Groups = gs
	return nil
}

// insertDraftCampaignGroups links a draft campaign to the team's groups,
// picked by id or by a name only one of them has.
func insertDraftCampaignGroups(tx *gorm.DB, draftID int64, groups []Group, s Scope) error {
	for _, g := range groups {
		gid, err := resolveRefID(tx, "groups", g.Id, g.Name, s, ErrGroupNotFound)
		if err != nil {
			return err
		}
		var n int
		if err := tx.Table("groups").Where("id = ? AND team_id = ?", gid, s.TeamId).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrGroupNotFound
		}
		if err := tx.Exec("INSERT INTO draft_campaign_groups (draft_campaign_id, group_id) VALUES (?, ?)", draftID, gid).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetGroupsByDraftCampaignId returns the groups associated with the draft campaign
func GetGroupsByDraftCampaignId(id int64) ([]Group, error) {
	gs := []Group{}
	err := db.Table("groups").
		Select("groups.id, groups.name, groups.modified_date, groups.user_id").
		Joins("left join draft_campaign_groups dcg ON groups.id = dcg.group_id").
		Where("dcg.draft_campaign_id=?", id).
		Scan(&gs).Error
	if err != nil {
		log.Error(err)
		return gs, err
	}

	return gs, nil
}
