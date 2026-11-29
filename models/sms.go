package models

import (
	"encoding/json"
	"errors"
	"time"

	log "github.com/gophish/gophish/logger"
)

// SMS contains the attributes needed to handle the sending of campaign SMS messages
type SMS struct {
	Id             int64     `json:"id" gorm:"column:id; primary_key:yes"`
	UserId         int64     `json:"created_by" gorm:"column:user_id"`
	TeamId         int64     `json:"-" gorm:"column:team_id"`
	Name           string    `json:"name"`
	Provider       string    `json:"provider"` // "twilio", "nexmo", etc.
	From           string    `json:"from"`     // Sender phone number/ID
	ProviderConfig string    `json:"provider_config"`
	ModifiedDate   time.Time `json:"modified_date"`
}

// Provider-specific configuration structs
type TwilioConfig struct {
	AccountSid string `json:"account_sid"`
	AuthToken  string `json:"auth_token"`
}

type NexmoConfig struct {
	ApiKey    string `json:"api_key"`
	ApiSecret string `json:"api_secret"`
}

// ErrFromNotSpecified is thrown when there is no "From" number
// specified in the SMS configuration
var ErrFromNotSpecified = errors.New("No From number specified")

// ErrSMSNameInUse is returned when another SMS profile of the team has the name.
var ErrSMSNameInUse = errors.New("SMS profile name already in use")

// ErrProviderNotSpecified is thrown when there is no Provider specified
// in the SMS configuration
var ErrProviderNotSpecified = errors.New("No SMS Provider specified")

// ErrProviderConfigNotSpecified is thrown when there is no Provider Config specified
// in the SMS configuration
var ErrProviderConfigNotSpecified = errors.New("No Provider Configuration specified")

// TableName specifies the database tablename for Gorm to use
func (s SMS) TableName() string {
	return "sms_profiles"
}

// Validate ensures that SMS configs/connections are valid
func (s *SMS) Validate() error {
	switch {
	case s.From == "":
		return ErrFromNotSpecified
	case s.Provider == "":
		return ErrProviderNotSpecified
	case s.ProviderConfig == "":
		return ErrProviderConfigNotSpecified
	}

	// Validate provider-specific configuration
	switch s.Provider {
	case "twilio":
		var config TwilioConfig
		err := json.Unmarshal([]byte(s.ProviderConfig), &config)
		if err != nil {
			return err
		}
		if config.AccountSid == "" || config.AuthToken == "" {
			return errors.New("Twilio Account SID and Auth Token are required")
		}
	case "nexmo":
		var config NexmoConfig
		err := json.Unmarshal([]byte(s.ProviderConfig), &config)
		if err != nil {
			return err
		}
		if config.ApiKey == "" || config.ApiSecret == "" {
			return errors.New("Nexmo API Key and API Secret are required")
		}
	default:
		return errors.New("Unsupported SMS provider")
	}

	return nil
}

// GetSMSs returns the SMS profiles of the scope's team.
func GetSMSs(sc Scope) ([]SMS, error) {
	ss := []SMS{}
	err := db.Where("team_id=?", sc.TeamId).Find(&ss).Error
	if err != nil {
		log.Error(err)
		return ss, err
	}
	return ss, nil
}

// GetSMS returns the SMS profile with the given id in the scope's team.
func GetSMS(id int64, sc Scope) (SMS, error) {
	s := SMS{}
	err := db.Where("team_id=? and id=?", sc.TeamId, id).Find(&s).Error
	if err != nil {
		log.Error(err)
		return s, err
	}
	return s, err
}

// GetSMSByName returns the SMS profile with the given name in the scope's team.
func GetSMSByName(n string, sc Scope) (SMS, error) {
	s := SMS{}
	err := db.Where("team_id=? and name=?", sc.TeamId, n).Find(&s).Error
	if err != nil {
		log.Error(err)
		return s, err
	}
	return s, err
}

// PostSMS creates a new SMS profile in the database.
func PostSMS(s *SMS) error {
	s.Id = 0
	err := s.Validate()
	if err != nil {
		log.Error(err)
		return err
	}
	if err = checkNameFree("sms_profiles", s.Name, Scope{TeamId: s.TeamId}, 0, ErrSMSNameInUse); err != nil {
		return err
	}
	// Insert into the DB
	err = db.Save(s).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// PutSMS edits an existing SMS profile of s.TeamId. The creator is kept.
func PutSMS(s *SMS) error {
	err := s.Validate()
	if err != nil {
		log.Error(err)
		return err
	}
	if s.UserId, err = teamRowCreator("sms_profiles", s.Id, s.TeamId); err != nil {
		return err
	}
	if err = checkNameFree("sms_profiles", s.Name, Scope{TeamId: s.TeamId}, s.Id, ErrSMSNameInUse); err != nil {
		return err
	}
	err = db.Where("id=? AND team_id=?", s.Id, s.TeamId).Save(s).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// DeleteSMS deletes an existing SMS profile in the database.
func DeleteSMS(id int64, sc Scope) error {
	err := db.Where("team_id=?", sc.TeamId).Delete(SMS{Id: id}).Error
	if err != nil {
		log.Error(err)
	}
	return err
}

// smsSecretKeys are the provider config fields never returned by the API.
var smsSecretKeys = []string{"auth_token", "api_secret"}

// MarshalJSON leaves the provider secrets out of provider_config. They are accepted on input but never returned.
func (s SMS) MarshalJSON() ([]byte, error) {
	type plain SMS
	p := plain(s)
	cfg := map[string]interface{}{}
	if err := json.Unmarshal([]byte(p.ProviderConfig), &cfg); err == nil {
		for _, k := range smsSecretKeys {
			delete(cfg, k)
		}
		b, _ := json.Marshal(cfg)
		p.ProviderConfig = string(b)
	} else {
		p.ProviderConfig = ""
	}
	return json.Marshal(p)
}

// FillStoredSecrets sets empty provider secrets from the team's saved
// profile, matched by id and provider, since the form never receives them.
func (s *SMS) FillStoredSecrets(sc Scope) error {
	if s.Id == 0 {
		return nil
	}
	var rows []SMS
	if err := db.Where("id=? AND team_id=?", s.Id, sc.TeamId).Limit(1).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].Provider != s.Provider {
		return nil
	}
	cfg := map[string]interface{}{}
	stored := map[string]interface{}{}
	if json.Unmarshal([]byte(s.ProviderConfig), &cfg) != nil || json.Unmarshal([]byte(rows[0].ProviderConfig), &stored) != nil {
		return nil
	}
	for _, k := range smsSecretKeys {
		if v, _ := cfg[k].(string); v == "" && stored[k] != nil {
			cfg[k] = stored[k]
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	s.ProviderConfig = string(b)
	return nil
}

// BeforeSave is a GORM hook that encrypts the provider config before saving to the database
func (s *SMS) BeforeSave() error {
	if s.ProviderConfig != "" {
		encrypted, err := encryptField(s.ProviderConfig)
		if err != nil {
			log.Warnf("Failed to encrypt SMS provider config: %v", err)
			// Continue without encryption rather than failing
			return nil
		}
		s.ProviderConfig = encrypted
	}
	return nil
}

// AfterFind is a GORM hook that decrypts the provider config after reading from the database
func (s *SMS) AfterFind() error {
	if s.ProviderConfig != "" {
		decrypted, err := decryptField(s.ProviderConfig)
		if err != nil {
			log.Warnf("Failed to decrypt SMS provider config: %v", err)
			// Return original value if decryption fails
			return nil
		}
		s.ProviderConfig = decrypted
	}
	return nil
}
