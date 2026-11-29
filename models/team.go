package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jinzhu/gorm"
)

// Scope identifies the team and user a request acts on behalf of.
type Scope struct{ TeamId, UserId int64 }

const (
	TeamRoleOperator = "operator"
	TeamRoleBuilder  = "builder"
	// TeamRoleAdmin is derived from the system role and never stored.
	TeamRoleAdmin = "admin"
)

// Team is a shared workspace that owns campaigns and their resources.
type Team struct {
	Id            int64     `json:"id"`
	Name          string    `json:"name"`
	IsDefault     bool      `json:"is_default"`
	CreatedDate   time.Time `json:"created_date"`
	ModifiedDate  time.Time `json:"modified_date"`
	MemberCount   int       `json:"member_count" gorm:"-"`
	CampaignCount int       `json:"campaign_count" gorm:"-"`
}

// TeamMember links a user to a team with a role.
type TeamMember struct {
	TeamId   int64  `json:"team_id" gorm:"primary_key"`
	UserId   int64  `json:"user_id" gorm:"primary_key"`
	Role     string `json:"role"`
	Username string `json:"username" gorm:"-"`
	TeamName string `json:"team_name" gorm:"-"`
	IsAdmin  bool   `json:"is_admin" gorm:"-"`
}

var (
	ErrTeamNotFound                = errors.New("Team not found")
	ErrTeamNameNotSpecified        = errors.New("Team name not specified")
	ErrTeamNameTaken               = errors.New("A team with this name already exists")
	ErrTeamNotEmpty                = errors.New("This team still has items in it. Delete or move them first.")
	ErrDefaultTeamDelete           = errors.New("The default team can be renamed but not deleted.")
	ErrInvalidTeamRole             = errors.New("Role must be operator or builder")
	ErrBuilderCannotSend           = errors.New("Builders can prepare drafts but cannot send or launch.")
	ErrBuilderCannotManageProfiles = errors.New("Only operators can manage sending profiles.")
	ErrNoTeam                      = errors.New("You are not a member of any team.")
)

// teamTables lists every table that carries a team_id column.
var teamTables = []string{
	"campaigns", "campaign_sets", "draft_campaigns", "draft_campaign_sets",
	"results", "mail_logs", "sms_logs", "email_requests", "sms_requests",
	"groups", "templates", "sms_templates", "pages", "smtp", "sms_profiles",
	"url_templates", "qr_codes", "imap", "non_campaign_reports", "reports",
}

// teamUserTables lists the tables whose user_id feeds TeamUserNames.
var teamUserTables = []string{
	"templates", "sms_templates", "pages", "smtp", "sms_profiles", "groups", "url_templates",
}

// CanSend reports whether the role may send or launch.
func CanSend(role string) bool {
	return role == TeamRoleAdmin || role == TeamRoleOperator
}

func validTeamRole(r string) bool {
	return r == TeamRoleOperator || r == TeamRoleBuilder
}

func teamNotFound(err error) error {
	if err == gorm.ErrRecordNotFound {
		return ErrTeamNotFound
	}
	return err
}

// GetDefaultTeam returns the default team.
func GetDefaultTeam() (Team, error) {
	t := Team{}
	err := db.Where("is_default = ?", true).First(&t).Error
	return t, teamNotFound(err)
}

// GetTeams returns all teams, default first, with member and campaign counts.
func GetTeams() ([]Team, error) {
	ts := []Team{}
	err := db.Order("is_default desc, name asc").Find(&ts).Error
	if err != nil {
		return ts, err
	}
	for i := range ts {
		if err = db.Table("team_members").Where("team_id = ?", ts[i].Id).Count(&ts[i].MemberCount).Error; err != nil {
			return ts, err
		}
		if err = db.Table("campaigns").Where("team_id = ?", ts[i].Id).Count(&ts[i].CampaignCount).Error; err != nil {
			return ts, err
		}
	}
	return ts, nil
}

// GetTeam returns a team by id.
func GetTeam(id int64) (Team, error) {
	t := Team{}
	err := db.Where("id = ?", id).First(&t).Error
	return t, teamNotFound(err)
}

func teamNameTaken(name string, exceptId int64) (bool, error) {
	n := 0
	err := db.Table("teams").Where("name = ? AND id <> ?", name, exceptId).Count(&n).Error
	return n > 0, err
}

// PostTeam creates a team.
func PostTeam(t *Team) error {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return ErrTeamNameNotSpecified
	}
	taken, err := teamNameTaken(t.Name, 0)
	if err != nil {
		return err
	}
	if taken {
		return ErrTeamNameTaken
	}
	t.Id = 0
	t.IsDefault = false
	t.CreatedDate = time.Now().UTC()
	t.ModifiedDate = t.CreatedDate
	return db.Save(t).Error
}

// PutTeam renames a team. The default flag is never changed.
func PutTeam(t *Team) error {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return ErrTeamNameNotSpecified
	}
	existing, err := GetTeam(t.Id)
	if err != nil {
		return err
	}
	taken, err := teamNameTaken(t.Name, t.Id)
	if err != nil {
		return err
	}
	if taken {
		return ErrTeamNameTaken
	}
	existing.Name = t.Name
	existing.ModifiedDate = time.Now().UTC()
	if err = db.Save(&existing).Error; err != nil {
		return err
	}
	*t = existing
	return nil
}

// DeleteTeam removes an empty non-default team and its memberships.
func DeleteTeam(id int64) error {
	t, err := GetTeam(id)
	if err != nil {
		return err
	}
	if t.IsDefault {
		return ErrDefaultTeamDelete
	}
	has, err := TeamHasObjects(id)
	if err != nil {
		return err
	}
	if has {
		return ErrTeamNotEmpty
	}
	tx := db.Begin()
	for _, row := range []interface{}{TeamMember{}, GlobalVariables{}, NonCampaignStats{}} {
		if err = tx.Where("team_id = ?", id).Delete(row).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	if err = tx.Where("id = ?", id).Delete(Team{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

// TeamHasObjects reports whether any team-scoped row belongs to the team.
func TeamHasObjects(id int64) (bool, error) {
	for _, name := range teamTables {
		n := 0
		if err := db.Table(name).Where("team_id = ?", id).Count(&n).Error; err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// GetTeamMembers returns the members of a team with usernames filled.
func GetTeamMembers(tid int64) ([]TeamMember, error) {
	ms := []TeamMember{}
	err := db.Table("team_members").
		Select("team_members.team_id, team_members.user_id, team_members.role, users.username, COALESCE(roles.slug = ?, 0) AS is_admin", RoleAdmin).
		Joins("LEFT JOIN users ON users.id = team_members.user_id").
		Joins("LEFT JOIN roles ON roles.id = users.role_id").
		Where("team_members.team_id = ?", tid).
		Order("users.username asc").Scan(&ms).Error
	return ms, err
}

// GetUserMemberships returns a user's memberships with team names filled.
func GetUserMemberships(uid int64) ([]TeamMember, error) {
	ms := []TeamMember{}
	err := db.Table("team_members").
		Select("team_members.team_id, team_members.user_id, team_members.role, teams.name AS team_name, COALESCE(roles.slug = ?, 0) AS is_admin", RoleAdmin).
		Joins("JOIN teams ON teams.id = team_members.team_id").
		Joins("LEFT JOIN users ON users.id = team_members.user_id").
		Joins("LEFT JOIN roles ON roles.id = users.role_id").
		Where("team_members.user_id = ?", uid).
		Order("teams.is_default desc, teams.name asc").Scan(&ms).Error
	return ms, err
}

// PutTeamMember inserts or updates a membership.
func PutTeamMember(m *TeamMember) error {
	if !validTeamRole(m.Role) {
		return ErrInvalidTeamRole
	}
	if _, err := GetTeam(m.TeamId); err != nil {
		return err
	}
	res := db.Exec("UPDATE team_members SET role = ? WHERE team_id = ? AND user_id = ?", m.Role, m.TeamId, m.UserId)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	return db.Exec("INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)", m.TeamId, m.UserId, m.Role).Error
}

// DeleteTeamMember removes a membership. Content the user created stays.
func DeleteTeamMember(tid, uid int64) error {
	return db.Where("team_id = ? AND user_id = ?", tid, uid).Delete(TeamMember{}).Error
}

// ValidateMemberships checks that every team exists and every role is valid.
func ValidateMemberships(ms []TeamMember) error {
	for _, m := range ms {
		if _, err := GetTeam(m.TeamId); err != nil {
			return err
		}
		if !validTeamRole(m.Role) {
			return ErrInvalidTeamRole
		}
	}
	return nil
}

// SetUserTeams replaces all of a user's memberships atomically.
func SetUserTeams(uid int64, ms []TeamMember) error {
	if err := ValidateMemberships(ms); err != nil {
		return err
	}
	tx := db.Begin()
	if err := tx.Where("user_id = ?", uid).Delete(TeamMember{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	seen := map[int64]bool{}
	for _, m := range ms {
		if seen[m.TeamId] {
			continue
		}
		seen[m.TeamId] = true
		if err := tx.Exec("INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)", m.TeamId, uid, m.Role).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}

func isTeamAdmin(u User) (bool, error) {
	return u.HasPermission(PermissionModifySystem)
}

// AccessibleTeams returns every team for admins, else the user's teams.
func AccessibleTeams(u User) ([]Team, error) {
	admin, err := isTeamAdmin(u)
	if err != nil {
		return nil, err
	}
	if admin {
		return GetTeams()
	}
	ts := []Team{}
	err = db.Joins("JOIN team_members ON team_members.team_id = teams.id").
		Where("team_members.user_id = ?", u.Id).
		Order("teams.is_default desc, teams.name asc").Find(&ts).Error
	return ts, err
}

// CanAccessTeam reports whether the user may act within the team.
func CanAccessTeam(u User, tid int64) (bool, error) {
	admin, err := isTeamAdmin(u)
	if err != nil {
		return false, err
	}
	if admin {
		_, err = GetTeam(tid)
		if err == ErrTeamNotFound {
			return false, nil
		}
		return err == nil, err
	}
	n := 0
	err = db.Table("team_members").Where("team_id = ? AND user_id = ?", tid, u.Id).Count(&n).Error
	return n > 0, err
}

// FirstTeam returns the first accessible team, or ErrNoTeam.
func FirstTeam(u User) (Team, error) {
	ts, err := AccessibleTeams(u)
	if err != nil {
		return Team{}, err
	}
	if len(ts) == 0 {
		return Team{}, ErrNoTeam
	}
	return ts[0], nil
}

// TeamRole returns the user's role in the team.
func TeamRole(u User, tid int64) (string, error) {
	admin, err := isTeamAdmin(u)
	if err != nil {
		return "", err
	}
	if admin {
		return TeamRoleAdmin, nil
	}
	m := TeamMember{}
	err = db.Where("team_id = ? AND user_id = ?", tid, u.Id).First(&m).Error
	if err == gorm.ErrRecordNotFound {
		return "", ErrTeamNotFound
	}
	return m.Role, err
}

// TeamUserNames maps user ids seen in a team to usernames. Ids with no user row are omitted.
func TeamUserNames(tid int64) (map[int64]string, error) {
	q := db.Dialect().Quote
	sub := "SELECT user_id AS uid FROM team_members WHERE team_id = ?"
	args := []interface{}{tid}
	for _, t := range teamUserTables {
		sub += " UNION SELECT user_id FROM " + q(t) + " WHERE team_id = ?"
		args = append(args, tid)
	}
	sub += " UNION SELECT user_id FROM campaigns WHERE team_id = ? UNION SELECT launched_by FROM campaigns WHERE team_id = ?"
	args = append(args, tid, tid)
	rows, err := db.Raw("SELECT id, username FROM users WHERE id IN ("+sub+")", args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}

// teamRowCreator returns the creator of a row in the team, or gorm.ErrRecordNotFound.
func teamRowCreator(table string, id, tid int64) (int64, error) {
	var uid int64
	err := db.Table(table).Select("user_id").Where("id = ? AND team_id = ?", id, tid).Row().Scan(&uid)
	if err == sql.ErrNoRows {
		return 0, gorm.ErrRecordNotFound
	}
	return uid, err
}

// nameTaken reports whether another row of table in the scope's team already uses name.
func nameTaken(table string, name string, s Scope, exceptID int64) (bool, error) {
	n := 0
	err := db.Table(table).Where("team_id = ? AND name = ? AND id <> ?", s.TeamId, name, exceptID).Count(&n).Error
	return n > 0, err
}

// checkNameFree returns taken when name is used in the team. On update, an unchanged stored name is never rejected.
func checkNameFree(table, name string, s Scope, id int64, taken error) error {
	if id != 0 {
		var stored string
		err := db.Table(table).Select("name").Where("id = ? AND team_id = ?", id, s.TeamId).Row().Scan(&stored)
		if err == nil && stored == name {
			return nil
		}
		if err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	used, err := nameTaken(table, name, s, id)
	if err != nil {
		return err
	}
	if used {
		return taken
	}
	return nil
}

// SetNameUnchecked renames a row without the team uniqueness rule. For tests seeding migration-style duplicates.
func SetNameUnchecked(table string, id int64, name string) error {
	switch table {
	case "templates", "sms_templates", "pages", "smtp", "sms_profiles", "groups", "url_templates":
		return db.Table(table).Where("id = ?", id).UpdateColumn("name", name).Error
	}
	return errors.New("table has no unique name rule")
}
