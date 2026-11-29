package models

import (
	"sort"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
)

// GlobalVariables holds template variable overrides for a team.
// When a field is non-empty it replaces the per-target value from groups
// during template rendering for all campaigns of the team.
type GlobalVariables struct {
	TeamId    int64  `json:"-"    gorm:"column:team_id;primary_key"`
	FirstName string `json:"first_name" gorm:"column:first_name"`
	LastName  string `json:"last_name"  gorm:"column:last_name"`
	Email     string `json:"email"      gorm:"column:email"`
	Phone     string `json:"phone"      gorm:"column:phone"`
	Position  string `json:"position"   gorm:"column:position"`
	Custom    string `json:"custom"     gorm:"column:custom"`
}

// GetGlobalVariables returns the global variable overrides of the scope's team.
// If no row exists yet an empty (all-fields-blank) struct is returned without error.
func GetGlobalVariables(s Scope) (GlobalVariables, error) {
	gv := GlobalVariables{TeamId: s.TeamId}
	err := db.Where("team_id = ?", s.TeamId).First(&gv).Error
	if err == gorm.ErrRecordNotFound {
		return GlobalVariables{TeamId: s.TeamId}, nil
	}
	return gv, err
}

// TableName tells GORM which table to use for this model.
func (gv GlobalVariables) TableName() string {
	return "global_variables"
}

// PutGlobalVariables upserts the global variable overrides of the scope's team.
func PutGlobalVariables(gv *GlobalVariables, s Scope) error {
	return putGlobalVariables(db, gv, s.TeamId)
}

func putGlobalVariables(tx *gorm.DB, gv *GlobalVariables, tid int64) error {
	gv.TeamId = tid
	existing := &GlobalVariables{TeamId: tid}
	if err := tx.FirstOrCreate(existing, GlobalVariables{TeamId: tid}).Error; err != nil {
		return err
	}
	existing.FirstName = gv.FirstName
	existing.LastName = gv.LastName
	existing.Email = gv.Email
	existing.Phone = gv.Phone
	existing.Position = gv.Position
	existing.Custom = gv.Custom
	return tx.Save(existing).Error
}

type legacyGlobalVariables struct {
	UserId    int64
	IsAdmin   int
	FirstName string
	LastName  string
	Email     string
	Phone     string
	Position  string
	Custom    string
}

func (l *legacyGlobalVariables) fields() []*string {
	return []*string{&l.FirstName, &l.LastName, &l.Email, &l.Phone, &l.Position, &l.Custom}
}

var globalVariableFields = []string{"first_name", "last_name", "email", "phone", "position", "custom"}

// MergeLegacyGlobalVariables folds the old per-user global variables into the
// Default team. Per field, the lowest-id admin who set it wins, else the lowest-id user.
func MergeLegacyGlobalVariables() error {
	rows := []legacyGlobalVariables{}
	err := db.Raw(`SELECT g.user_id, CASE WHEN r.slug = ? THEN 1 ELSE 0 END AS is_admin,
		g.first_name, g.last_name, g.email, g.phone, g.position, g.custom
		FROM global_variables_legacy g
		LEFT JOIN users u ON u.id = g.user_id
		LEFT JOIN roles r ON r.id = u.role_id`, RoleAdmin).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return err
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].IsAdmin != rows[j].IsAdmin {
			return rows[i].IsAdmin > rows[j].IsAdmin
		}
		return rows[i].UserId < rows[j].UserId
	})
	merged := legacyGlobalVariables{}
	out := merged.fields()
	for _, r := range rows {
		for i, v := range r.fields() {
			switch {
			case *v == "" || *v == *out[i]:
			case *out[i] == "":
				*out[i] = *v
			default:
				log.Warnf("Global variables merge: dropped %s=%q from user %d", globalVariableFields[i], *v, r.UserId)
			}
		}
	}
	t, err := GetDefaultTeam()
	if err != nil {
		return err
	}
	gv := GlobalVariables{
		FirstName: merged.FirstName, LastName: merged.LastName, Email: merged.Email,
		Phone: merged.Phone, Position: merged.Position, Custom: merged.Custom,
	}
	tx := db.Begin()
	if err = putGlobalVariables(tx, &gv, t.Id); err != nil {
		tx.Rollback()
		return err
	}
	if err = tx.Exec("DELETE FROM global_variables_legacy").Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

// ApplyTo overrides non-empty fields in r with the global variable values.
func (gv GlobalVariables) ApplyTo(r *BaseRecipient) {
	if gv.FirstName != "" {
		r.FirstName = gv.FirstName
	}
	if gv.LastName != "" {
		r.LastName = gv.LastName
	}
	if gv.Email != "" {
		r.Email = gv.Email
	}
	if gv.Phone != "" {
		r.Phone = gv.Phone
	}
	if gv.Position != "" {
		r.Position = gv.Position
	}
	if gv.Custom != "" {
		r.Custom = gv.Custom
	}
}
