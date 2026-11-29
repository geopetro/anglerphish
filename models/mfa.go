package models

import (
	"bytes"
	"crypto/rand"
	"errors"
	"html/template"
	"math/big"
	"strings"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
)

// MFAPageContext is the context used for templating the MFA page
type MFAPageContext struct {
	RId   string
	Error string
}

// RenderMFAPage renders the MFA verification page using the provided template HTML
// If customHTML is empty, it uses the default template
func RenderMFAPage(customHTML string, rid string, errorMessage string) string {
	// If no custom HTML, use the hardcoded version for backward compatibility
	if customHTML == "" {
		return GetMFAInjectedPage(rid, errorMessage)
	}

	// Parse and execute the custom template
	ctx := MFAPageContext{
		RId:   rid,
		Error: errorMessage,
	}

	tmpl, err := template.New("mfa_page").Parse(customHTML)
	if err != nil {
		log.Errorf("Error parsing custom MFA page template: %v", err)
		// Fallback to default
		return GetMFAInjectedPage(rid, errorMessage)
	}

	var buf bytes.Buffer
	err = tmpl.Execute(&buf, ctx)
	if err != nil {
		log.Errorf("Error executing custom MFA page template: %v", err)
		// Fallback to default
		return GetMFAInjectedPage(rid, errorMessage)
	}

	return buf.String()
}

// MFACode represents a generated MFA code for a result
type MFACode struct {
	Id        int64     `json:"id" gorm:"column:id; primary_key:yes"`
	RId       string    `json:"r_id" gorm:"column:r_id;index"`
	Code      string    `json:"code" gorm:"column:code"`
	Phone     string    `json:"phone" gorm:"column:phone"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at"`
	Verified  bool      `json:"verified" gorm:"column:verified;default:false"`
	SendCount int       `json:"send_count" gorm:"column:send_count"`
}

// MaxMFASMSPerRecipient caps the MFA SMS sent for one recipient.
const MaxMFASMSPerRecipient = 3

// ErrMFAPhoneLocked is returned when a recipient asks for a code on another number.
var ErrMFAPhoneLocked = errors.New("MFA phone does not match the number already used for this recipient")

// ErrMFASendLimitReached is returned once a recipient has been sent MaxMFASMSPerRecipient codes.
var ErrMFASendLimitReached = errors.New("MFA SMS limit reached for this recipient")

// ReserveMFASend counts one MFA SMS for rid before it is sent to phone. The
// first phone used for a rid is locked in. The unique r_id index makes
// concurrent first submissions share one row.
func ReserveMFASend(rid string, phone string) (*MFACode, error) {
	m, err := GetLatestMFACode(rid)
	if gorm.IsRecordNotFoundError(err) {
		m = &MFACode{RId: rid, Phone: phone, CreatedAt: time.Now().UTC(), SendCount: 1}
		createErr := db.Create(m).Error
		if createErr == nil {
			return m, nil
		}
		m, err = GetLatestMFACode(rid)
		if gorm.IsRecordNotFoundError(err) {
			return nil, createErr
		}
	}
	if err != nil {
		return nil, err
	}
	if normalizeMFAPhone(m.Phone) != normalizeMFAPhone(phone) {
		return nil, ErrMFAPhoneLocked
	}
	res := db.Model(&MFACode{}).
		Where("r_id = ? AND phone = ? AND send_count < ?", rid, m.Phone, MaxMFASMSPerRecipient).
		UpdateColumn("send_count", gorm.Expr("send_count + 1"))
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrMFASendLimitReached
	}
	m.SendCount++
	return m, nil
}

// normalizeMFAPhone keeps only the digits. sendMFASMS adds the leading "+",
// so "+1555..." and "1555..." reach the same number.
func normalizeMFAPhone(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MFA Code Types
const (
	MFACodeTypeNumeric      = "numeric"
	MFACodeTypeAlphanumeric = "alphanumeric"
	MFACodeTypeAlpha        = "alpha"
)

// Default MFA Message
const DefaultMFAMessage = "Your verification code is: {{.Code}}"

// Character sets for code generation
const (
	numericChars      = "0123456789"
	alphaChars        = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	alphanumericChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

// GenerateMFACode generates a random MFA code based on the specified length and type
func GenerateMFACode(length int, codeType string) (string, error) {
	if length <= 0 {
		length = 6 // Default to 6 characters
	}

	var charset string
	switch strings.ToLower(codeType) {
	case MFACodeTypeAlpha:
		charset = alphaChars
	case MFACodeTypeAlphanumeric:
		charset = alphanumericChars
	case MFACodeTypeNumeric:
		fallthrough
	default:
		charset = numericChars
	}

	code := make([]byte, length)
	for i := range code {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		code[i] = charset[idx.Int64()]
	}
	return string(code), nil
}

// SaveMFACode stores the code delivered for the given result ID, replacing the
// previous code. The locked phone and the send count of an existing rid are kept.
func SaveMFACode(rid string, code string, phone string) (*MFACode, error) {
	mfaCode, err := GetLatestMFACode(rid)
	if gorm.IsRecordNotFoundError(err) {
		mfaCode = &MFACode{RId: rid, Code: code, Phone: phone, CreatedAt: time.Now().UTC()}
		if err = db.Create(mfaCode).Error; err == nil {
			return mfaCode, nil
		}
		mfaCode, err = GetLatestMFACode(rid)
	}
	if err != nil {
		log.Errorf("Error saving MFA code for rid %s: %v", rid, err)
		return nil, err
	}
	mfaCode.Code = code
	mfaCode.CreatedAt = time.Now().UTC()
	mfaCode.Verified = false
	err = db.Model(mfaCode).UpdateColumns(map[string]interface{}{
		"code":       mfaCode.Code,
		"created_at": mfaCode.CreatedAt,
		"verified":   false,
	}).Error
	if err != nil {
		log.Errorf("Error saving MFA code for rid %s: %v", rid, err)
		return nil, err
	}

	log.Infof("MFA code saved for rid %s, phone %s", rid, mfaCode.Phone)
	return mfaCode, nil
}

// GetLatestMFACode retrieves the most recent MFA code for the given result ID
func GetLatestMFACode(rid string) (*MFACode, error) {
	mfaCode := &MFACode{}
	err := db.Where("r_id = ?", rid).Order("created_at DESC").First(mfaCode).Error
	if err != nil {
		return nil, err
	}
	return mfaCode, nil
}

// VerifyMFACode checks if the submitted code matches the latest code for the RID
// Returns true if verified, false otherwise
func VerifyMFACode(rid string, submittedCode string) (bool, error) {
	mfaCode, err := GetLatestMFACode(rid)
	if err != nil {
		log.Warnf("No MFA code found for rid %s: %v", rid, err)
		return false, err
	}

	// Case-insensitive comparison for alpha/alphanumeric codes
	if strings.EqualFold(mfaCode.Code, submittedCode) {
		return true, nil
	}

	return false, nil
}

// MarkMFACodeVerified marks the MFA code as verified for the given RID
func MarkMFACodeVerified(rid string) error {
	err := db.Model(&MFACode{}).Where("r_id = ?", rid).Update("verified", true).Error
	if err != nil {
		log.Errorf("Error marking MFA code as verified for rid %s: %v", rid, err)
		return err
	}
	return nil
}

// GetMFACodeByRId retrieves any MFA code for the given result ID (for checking if MFA was initiated)
func GetMFACodeByRId(rid string) (*MFACode, error) {
	return GetLatestMFACode(rid)
}

// DeleteMFACode deletes all MFA codes for the given result ID
func DeleteMFACode(rid string) error {
	return db.Where("r_id = ?", rid).Delete(&MFACode{}).Error
}

// IsMFACodeVerified checks if an MFA code for the given RID has been verified
func IsMFACodeVerified(rid string) (bool, error) {
	mfaCode, err := GetLatestMFACode(rid)
	if err != nil {
		return false, err
	}
	return mfaCode.Verified, nil
}

// MFAMessageContext is the context used for templating the MFA message
type MFAMessageContext struct {
	Code string
}

// GenerateMFAMessage generates the MFA message by replacing {{.Code}} with the actual code
func GenerateMFAMessage(messageTemplate string, code string) string {
	if messageTemplate == "" {
		messageTemplate = DefaultMFAMessage
	}

	// Simple string replacement for the code placeholder
	result := strings.ReplaceAll(messageTemplate, "{{.Code}}", code)
	return result
}

// GetDefaultMFAPageTemplate returns the default MFA page template HTML
// This is used to populate the editor when customizing the MFA page
func GetDefaultMFAPageTemplate() string {
	return `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Verification Required</title>
    <style>
        * { box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
            background-color: #f5f5f5;
            display: flex;
            justify-content: center;
            align-items: center;
            min-height: 100vh;
            margin: 0;
            padding: 20px;
        }
        .mfa-container {
            background: white;
            padding: 40px;
            border-radius: 8px;
            box-shadow: 0 2px 10px rgba(0, 0, 0, 0.1);
            max-width: 400px;
            width: 100%;
            text-align: center;
        }
        .mfa-icon { font-size: 48px; margin-bottom: 20px; }
        h1 { color: #333; font-size: 24px; margin-bottom: 10px; }
        p { color: #666; margin-bottom: 25px; line-height: 1.5; }
        .mfa-error {
            color: #dc3545;
            margin-bottom: 15px;
            padding: 10px;
            background-color: #f8d7da;
            border: 1px solid #f5c6cb;
            border-radius: 4px;
        }
        .mfa-form { display: flex; flex-direction: column; gap: 15px; }
        .mfa-input {
            padding: 15px;
            font-size: 24px;
            text-align: center;
            letter-spacing: 8px;
            border: 2px solid #ddd;
            border-radius: 6px;
            outline: none;
            transition: border-color 0.3s;
        }
        .mfa-input:focus { border-color: #007bff; }
        .mfa-button {
            padding: 15px;
            font-size: 16px;
            font-weight: 600;
            color: white;
            background-color: #007bff;
            border: none;
            border-radius: 6px;
            cursor: pointer;
            transition: background-color 0.3s;
        }
        .mfa-button:hover { background-color: #0056b3; }
    </style>
</head>
<body>
    <div class="mfa-container">
        <div class="mfa-icon">🔐</div>
        <h1>Verification Required</h1>
        <p>A verification code has been sent to your phone. Please enter the code below to continue.</p>
        {{if .Error}}
        <div class="mfa-error">Invalid verification code. Please try again.</div>
        {{end}}
        <form class="mfa-form" method="POST" action="">
            <input type="text" name="mfa_code" class="mfa-input" placeholder="000000" maxlength="10" autocomplete="off" autofocus required>
            <button type="submit" class="mfa-button">Verify</button>
        </form>
    </div>
</body>
</html>`
}

// GetMFAInjectedPage returns HTML for an MFA verification page
// This is used when MFAInjectPage is true on the landing page
func GetMFAInjectedPage(rid string, errorMessage string) string {
	errorHTML := ""
	if errorMessage != "" {
		errorHTML = `<div style="color: #dc3545; margin-bottom: 15px; padding: 10px; background-color: #f8d7da; border: 1px solid #f5c6cb; border-radius: 4px;">` + errorMessage + `</div>`
	}

	return `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Verification Required</title>
    <style>
        * {
            box-sizing: border-box;
        }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
            background-color: #f5f5f5;
            display: flex;
            justify-content: center;
            align-items: center;
            min-height: 100vh;
            margin: 0;
            padding: 20px;
        }
        .mfa-container {
            background: white;
            padding: 40px;
            border-radius: 8px;
            box-shadow: 0 2px 10px rgba(0, 0, 0, 0.1);
            max-width: 400px;
            width: 100%;
            text-align: center;
        }
        .mfa-icon {
            font-size: 48px;
            margin-bottom: 20px;
        }
        h1 {
            color: #333;
            font-size: 24px;
            margin-bottom: 10px;
        }
        p {
            color: #666;
            margin-bottom: 25px;
            line-height: 1.5;
        }
        .mfa-form {
            display: flex;
            flex-direction: column;
            gap: 15px;
        }
        .mfa-input {
            padding: 15px;
            font-size: 24px;
            text-align: center;
            letter-spacing: 8px;
            border: 2px solid #ddd;
            border-radius: 6px;
            outline: none;
            transition: border-color 0.3s;
        }
        .mfa-input:focus {
            border-color: #007bff;
        }
        .mfa-button {
            padding: 15px;
            font-size: 16px;
            font-weight: 600;
            color: white;
            background-color: #007bff;
            border: none;
            border-radius: 6px;
            cursor: pointer;
            transition: background-color 0.3s;
        }
        .mfa-button:hover {
            background-color: #0056b3;
        }
    </style>
</head>
<body>
    <div class="mfa-container">
        <div class="mfa-icon">🔐</div>
        <h1>Verification Required</h1>
        <p>A verification code has been sent to your phone. Please enter the code below to continue.</p>
        ` + errorHTML + `
        <form class="mfa-form" method="POST" action="">
            <input type="text" name="mfa_code" class="mfa-input" placeholder="000000" maxlength="10" autocomplete="off" autofocus required>
            <button type="submit" class="mfa-button">Verify</button>
        </form>
    </div>
</body>
</html>`
}

// DefaultMFALinkBudget is the default cap on MFA SMS sent through one generic link.
const DefaultMFALinkBudget = 50

// ErrMFALinkBudgetReached is returned once a generic link has used its MFA SMS budget.
var ErrMFALinkBudgetReached = errors.New("MFA code budget reached for this link")

// MaxMFALinkBudget is the highest per-link MFA budget a generic campaign can set.
const MaxMFALinkBudget = 10000

// ErrInvalidMFALinkBudget is returned when a generic campaign sets a negative budget.
var ErrInvalidMFALinkBudget = errors.New("Max MFA codes per link cannot be negative")

// ErrMFALinkBudgetTooHigh is returned when a generic campaign sets a budget above MaxMFALinkBudget.
var ErrMFALinkBudgetTooHigh = errors.New("Max MFA codes per link must be 10000 or less")

// MFALinkCode is the MFA state of one phone number on a generic link.
type MFALinkCode struct {
	Id        int64     `json:"id" gorm:"column:id; primary_key:yes"`
	RId       string    `json:"r_id" gorm:"column:r_id"`
	Phone     string    `json:"phone" gorm:"column:phone"`
	Code      string    `json:"code" gorm:"column:code"`
	SendCount int       `json:"send_count" gorm:"column:send_count"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at"`
	Verified  bool      `json:"verified" gorm:"column:verified;default:false"`
}

func (MFALinkCode) TableName() string { return "mfa_link_codes" }

// ReserveLinkMFASend counts one MFA SMS for phone on a generic link. Each number
// is capped at MaxMFASMSPerRecipient and the link as a whole at budget.
func ReserveLinkMFASend(rid string, phone string, budget int) error {
	phone = normalizeMFAPhone(phone)
	tx := db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	row := &MFALinkCode{RId: rid, Phone: phone, CreatedAt: time.Now().UTC()}
	if err := tx.Create(row).Error; err != nil {
		existing := &MFALinkCode{}
		if tx.Where("r_id = ? AND phone = ?", rid, phone).First(existing).Error != nil {
			tx.Rollback()
			return err
		}
	}
	res := tx.Model(&MFALinkCode{}).
		Where("r_id = ? AND phone = ? AND send_count < ?", rid, phone, MaxMFASMSPerRecipient).
		UpdateColumn("send_count", gorm.Expr("send_count + 1"))
	if res.Error != nil {
		tx.Rollback()
		return res.Error
	}
	if res.RowsAffected == 0 {
		tx.Rollback()
		return ErrMFASendLimitReached
	}
	res = tx.Model(&Result{}).
		Where("r_id = ? AND mfa_link_sent < ?", rid, budget).
		UpdateColumn("mfa_link_sent", gorm.Expr("mfa_link_sent + 1"))
	if res.Error != nil {
		tx.Rollback()
		return res.Error
	}
	if res.RowsAffected == 0 {
		tx.Rollback()
		return ErrMFALinkBudgetReached
	}
	return tx.Commit().Error
}

// SaveLinkMFACode stores the code delivered to phone on a generic link.
func SaveLinkMFACode(rid string, phone string, code string) error {
	return db.Model(&MFALinkCode{}).
		Where("r_id = ? AND phone = ?", rid, normalizeMFAPhone(phone)).
		UpdateColumns(map[string]interface{}{
			"code":       code,
			"created_at": time.Now().UTC(),
			"verified":   false,
		}).Error
}

// VerifyLinkMFACode reports whether code matches the code of any number on the link.
func VerifyLinkMFACode(rid string, submittedCode string) (bool, error) {
	rows := []MFALinkCode{}
	if err := db.Where("r_id = ? AND code <> ''", rid).Find(&rows).Error; err != nil {
		return false, err
	}
	for _, r := range rows {
		if strings.EqualFold(r.Code, submittedCode) {
			return true, nil
		}
	}
	return false, nil
}

// MarkLinkMFACodeVerified marks the rows of the link whose code matches.
func MarkLinkMFACodeVerified(rid string, submittedCode string) error {
	rows := []MFALinkCode{}
	if err := db.Where("r_id = ? AND code <> ''", rid).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if !strings.EqualFold(r.Code, submittedCode) {
			continue
		}
		if err := db.Model(&MFALinkCode{}).Where("id = ?", r.Id).Update("verified", true).Error; err != nil {
			return err
		}
	}
	return nil
}
