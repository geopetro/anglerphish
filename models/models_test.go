package models

import (
	"fmt"
	"testing"

	"bitbucket.org/liamstask/goose/lib/goose"
	"github.com/gophish/gophish/auth"
	"github.com/gophish/gophish/config"
	"github.com/jinzhu/gorm"
	"gopkg.in/check.v1"
)

// Hook up gocheck into the "go test" runner.
func Test(t *testing.T) { check.TestingT(t) }

type ModelsSuite struct {
	config *config.Config
}

var _ = check.Suite(&ModelsSuite{})

func (s *ModelsSuite) SetUpSuite(c *check.C) {
	conf := &config.Config{
		DBName:         "sqlite3",
		DBPath:         ":memory:",
		MigrationsPath: "../db/db_sqlite3/migrations/",
	}
	s.config = conf
	err := Setup(conf)
	if err != nil {
		c.Fatalf("Failed creating database: %v", err)
	}
}

// defaultScope acts in the Default team as the admin user.
func defaultScope() Scope {
	t, err := GetDefaultTeam()
	if err != nil {
		panic(err)
	}
	return Scope{TeamId: t.Id, UserId: 1}
}

func (s *ModelsSuite) scope() Scope { return defaultScope() }

// newTeamScope creates a team with one operator member and acts as that member.
func (s *ModelsSuite) newTeamScope(ch *check.C, name string) Scope {
	t := Team{Name: name}
	ch.Assert(PostTeam(&t), check.IsNil)
	return s.newMemberScope(ch, t.Id, name)
}

// newMemberScope adds a new operator user to the team and acts as that user.
func (s *ModelsSuite) newMemberScope(ch *check.C, tid int64, name string) Scope {
	role, err := GetRoleBySlug(RoleUser)
	ch.Assert(err, check.IsNil)
	u := User{Username: "member-" + name, Hash: "x", ApiKey: "key-" + name, Role: role, RoleID: role.ID}
	ch.Assert(db.Save(&u).Error, check.IsNil)
	ch.Assert(PutTeamMember(&TeamMember{TeamId: tid, UserId: u.Id, Role: TeamRoleOperator}), check.IsNil)
	return Scope{TeamId: tid, UserId: u.Id}
}

func (s *ModelsSuite) TearDownTest(c *check.C) {
	// Clear database tables between each test. If new tables are
	// used in this test suite they will need to be cleaned up here.
	db.Delete(Group{})
	db.Delete(Target{})
	db.Delete(GroupTarget{})
	db.Delete(SMTP{})
	db.Delete(SMS{})
	db.Delete(SMSTemplate{})
	db.Delete(Page{})
	db.Delete(Result{})
	db.Delete(MailLog{})
	db.Delete(SMSLog{})
	db.Delete(Campaign{})
	db.Delete(CampaignSet{})
	db.Delete(Template{})
	db.Delete(Event{})
	db.Delete(Webhook{})
	db.Delete(TrackedRequest{})
	db.Delete(EncryptionMeta{})
	db.Delete(IMAP{})
	db.Delete(OIDCSettings{})
	db.Delete(ReportSettings{})
	db.Delete(DMISettings{})
	db.Delete(URLTemplate{}, "is_preset = ?", false)
	db.Delete(QRCode{})
	db.Delete(MFALinkCode{})
	db.Delete(Report{})
	db.Delete(NonCampaignReport{})
	db.Delete(EmailRequest{})
	db.Delete(SMSRequest{})
	db.Delete(Attachment{})
	db.Delete(Header{})
	db.Exec("DELETE FROM draft_campaign_groups")
	db.Delete(DraftCampaign{})
	db.Delete(DraftCampaignSet{})
	db.Exec("DELETE FROM campaign_groups")
	db.Exec("DELETE FROM global_variables")
	db.Exec("DELETE FROM global_variables_legacy")
	db.Exec("DELETE FROM non_campaign_stats")
	db.Exec("DELETE FROM teams WHERE is_default = 0")
	db.Exec("DELETE FROM team_members")
	db.Exec("UPDATE teams SET name = 'Default' WHERE is_default = 1")
	auth.SetActiveOIDCClient(nil)

	// Reset users table to default state.
	db.Not("id", 1).Delete(User{})
	db.Model(User{}).Update("username", "admin")
}

// freeName returns name, or name with a number added when the team already uses it.
func (s *ModelsSuite) freeName(table, name string, sc Scope) string {
	candidate := name
	for i := 2; ; i++ {
		if taken, _ := nameTaken(table, candidate, sc, 0); !taken {
			return candidate
		}
		candidate = fmt.Sprintf("%s %d", name, i)
	}
}

// legacyName gives a saved row a name another row of its team already uses, as migrated data can.
func (s *ModelsSuite) legacyName(ch *check.C, table string, id int64, name string) {
	ch.Assert(db.Table(table).Where("id = ?", id).UpdateColumn("name", name).Error, check.IsNil)
}

func (s *ModelsSuite) createCampaignDependencies(ch *check.C, optional ...string) Campaign {
	return s.createScopedCampaignDependencies(ch, s.scope(), optional...)
}

// createScopedCampaignDependencies creates a group, template, page and profile in the scope's team.
func (s *ModelsSuite) createScopedCampaignDependencies(ch *check.C, sc Scope, optional ...string) Campaign {
	// we use the optional parameter to pass an alternative subject
	group := Group{Name: s.freeName("groups", "Test Group", sc)}
	group.Targets = []Target{
		Target{BaseRecipient: BaseRecipient{Email: "test1@example.com", FirstName: "First", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test2@example.com", FirstName: "Second", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test3@example.com", FirstName: "Second", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test4@example.com", FirstName: "Second", LastName: "Example"}},
	}
	group.UserId = sc.UserId
	group.TeamId = sc.TeamId
	ch.Assert(PostGroup(&group), check.Equals, nil)
	s.legacyName(ch, "groups", group.Id, "Test Group")
	group.Name = "Test Group"

	// Add a template
	t := Template{Name: s.freeName("templates", "Test Template", sc)}
	if len(optional) > 0 {
		t.Subject = optional[0]
	} else {
		t.Subject = "{{.RId}} - Subject"
	}
	t.Text = "{{.RId}} - Text"
	t.HTML = "{{.RId}} - HTML"
	t.UserId = sc.UserId
	t.TeamId = sc.TeamId
	ch.Assert(PostTemplate(&t), check.Equals, nil)
	s.legacyName(ch, "templates", t.Id, "Test Template")
	t.Name = "Test Template"

	// Add a landing page
	p := Page{Name: s.freeName("pages", "Test Page", sc)}
	p.HTML = "<html>Test</html>"
	p.UserId = sc.UserId
	p.TeamId = sc.TeamId
	ch.Assert(PostPage(&p), check.Equals, nil)
	s.legacyName(ch, "pages", p.Id, "Test Page")
	p.Name = "Test Page"

	// Add a sending profile
	smtp := SMTP{Name: s.freeName("smtp", "Test Page", sc)}
	smtp.UserId = sc.UserId
	smtp.TeamId = sc.TeamId
	smtp.Host = "example.com"
	smtp.FromAddress = "test@test.com"
	ch.Assert(PostSMTP(&smtp), check.Equals, nil)
	s.legacyName(ch, "smtp", smtp.Id, "Test Page")
	smtp.Name = "Test Page"

	c := Campaign{Name: "Test campaign"}
	c.UserId = sc.UserId
	c.TeamId = sc.TeamId
	c.Template = t
	c.Page = p
	c.SMTP = smtp
	c.Groups = []Group{group}
	return c
}

func (s *ModelsSuite) createCampaign(ch *check.C) Campaign {
	c := s.createCampaignDependencies(ch)
	// Setup and "launch" our campaign
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)

	// For comparing the dates, we need to fetch the campaign again. This is
	// to solve an issue where the campaign object right now has time down to
	// the microsecond, while in MySQL it's rounded down to the second.
	c, _ = GetCampaign(c.Id, s.scope())
	return c
}

func (s *ModelsSuite) createSMSCampaignDependencies(ch *check.C) Campaign {
	// Create a group with targets that have phone numbers
	group := Group{Name: s.freeName("groups", "Test SMS Group", s.scope())}
	group.Targets = []Target{
		Target{BaseRecipient: BaseRecipient{Email: "test1@example.com", Phone: "+15551234567", FirstName: "First", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test2@example.com", Phone: "+15552345678", FirstName: "Second", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test3@example.com", Phone: "+15553456789", FirstName: "Third", LastName: "Example"}},
		Target{BaseRecipient: BaseRecipient{Email: "test4@example.com", Phone: "+15554567890", FirstName: "Fourth", LastName: "Example"}},
	}
	group.UserId = 1
	group.TeamId = s.scope().TeamId
	ch.Assert(PostGroup(&group), check.Equals, nil)
	s.legacyName(ch, "groups", group.Id, "Test SMS Group")
	group.Name = "Test SMS Group"

	// Add an SMS template
	st := SMSTemplate{Name: s.freeName("sms_templates", "Test SMS Template", s.scope())}
	st.Text = "Hello {{.FirstName}}, this is a test SMS with your phone: {{.Phone}}"
	st.UserId = 1
	st.TeamId = s.scope().TeamId
	ch.Assert(PostSMSTemplate(&st), check.Equals, nil)
	s.legacyName(ch, "sms_templates", st.Id, "Test SMS Template")
	st.Name = "Test SMS Template"

	// Add a landing page
	p := Page{Name: s.freeName("pages", "Test Page", s.scope())}
	p.HTML = "<html>Test</html>"
	p.UserId = 1
	p.TeamId = s.scope().TeamId
	ch.Assert(PostPage(&p), check.Equals, nil)
	s.legacyName(ch, "pages", p.Id, "Test Page")
	p.Name = "Test Page"

	// Add an SMS sending profile
	sms := SMS{Name: s.freeName("sms_profiles", "Test SMS Profile", s.scope())}
	sms.UserId = 1
	sms.TeamId = s.scope().TeamId
	sms.Provider = "twilio"
	sms.From = "+15555555555"
	sms.ProviderConfig = `{"account_sid": "test_sid", "auth_token": "test_token"}`
	ch.Assert(PostSMS(&sms), check.Equals, nil)
	s.legacyName(ch, "sms_profiles", sms.Id, "Test SMS Profile")
	sms.Name = "Test SMS Profile"

	c := Campaign{Name: "Test SMS campaign"}
	c.UserId = 1
	c.TeamId = s.scope().TeamId
	c.Type = "sms"
	c.SMSTemplate = st
	c.Page = p
	c.SMS = sms
	c.Groups = []Group{group}
	return c
}

func (s *ModelsSuite) createSMSCampaign(ch *check.C) Campaign {
	c := s.createSMSCampaignDependencies(ch)
	// Setup and "launch" our campaign
	ch.Assert(PostCampaign(&c, s.scope()), check.Equals, nil)

	// For comparing the dates, we need to fetch the campaign again. This is
	// to solve an issue where the campaign object right now has time down to
	// the microsecond, while in MySQL it's rounded down to the second.
	c, _ = GetCampaign(c.Id, s.scope())
	return c
}

func setupBenchmark(b *testing.B) {
	conf := &config.Config{
		DBName:         "sqlite3",
		DBPath:         ":memory:",
		MigrationsPath: "../db/db_sqlite3/migrations/",
	}
	err := Setup(conf)
	if err != nil {
		b.Fatalf("Failed creating database: %v", err)
	}
}

func tearDownBenchmark(b *testing.B) {
	err := db.Close()
	if err != nil {
		b.Fatalf("error closing database: %v", err)
	}
}

func resetBenchmark(b *testing.B) {
	db.Delete(Group{})
	db.Delete(Target{})
	db.Delete(GroupTarget{})
	db.Delete(SMTP{})
	db.Delete(SMS{})
	db.Delete(SMSTemplate{})
	db.Delete(Page{})
	db.Delete(Result{})
	db.Delete(MailLog{})
	db.Delete(SMSLog{})
	db.Delete(Campaign{})
	db.Delete(CampaignSet{})
	db.Delete(Template{})
	db.Delete(Event{})
	db.Delete(Webhook{})

	// Reset users table to default state.
	db.Not("id", 1).Delete(User{})
	db.Model(User{}).Update("username", "admin")
}

func TestTeamsMigration(t *testing.T) {
	h, err := gorm.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.DB().SetMaxOpenConns(1)
	dir := "../db/db_sqlite3/migrations/"
	conf := &goose.DBConf{MigrationsDir: dir, Env: "production", Driver: chooseDBDriver("sqlite3", ":memory:")}
	if err := goose.RunMigrationsOnDb(conf, dir, 20261128000001, h.DB()); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...interface{}) {
		t.Helper()
		if err := h.Exec(q, args...).Error; err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec("INSERT INTO users (id, username, hash, api_key, role_id) VALUES (1, 'adm', 'x', 'k1', 1), (2, 'u2', 'x', 'k2', 2), (3, 'u3', 'x', 'k3', 2)")
	exec("INSERT INTO templates (user_id, name) VALUES (2, 'Invoice'), (3, 'Invoice')")
	exec("INSERT INTO groups (user_id, name) VALUES (2, 'g')")
	exec("INSERT INTO pages (user_id, name) VALUES (2, 'p')")
	exec("INSERT INTO smtp (user_id, name) VALUES (2, 's')")
	exec("INSERT INTO url_templates (user_id, name, url, category, is_preset) VALUES (2, 'mine', 'u', 'c', 0), (0, 'preset', 'u', 'c', 1)")
	exec("INSERT INTO campaigns (id, user_id, name) VALUES (7, 2, 'c')")
	exec("INSERT INTO results (campaign_id, user_id, status) VALUES (7, 2, 's')")
	exec("INSERT INTO mail_logs (campaign_id, user_id) VALUES (7, 2)")
	// Rows no existing user owns were never visible, so they must stay out of every team.
	exec("INSERT INTO templates (user_id, name) VALUES (0, 'Plot')")
	exec("INSERT INTO pages (user_id, name) VALUES (99, 'Orphan')")
	if err := goose.RunMigrationsOnDb(conf, dir, 20261128000002, h.DB()); err != nil {
		t.Fatal(err)
	}

	var teams []struct {
		ID        int64
		Name      string
		IsDefault bool
	}
	if err := h.Table("teams").Find(&teams).Error; err != nil {
		t.Fatal(err)
	}
	if len(teams) != 1 || teams[0].Name != "Default" || !teams[0].IsDefault {
		t.Fatalf("unexpected teams: %+v", teams)
	}
	id := teams[0].ID

	var members []struct {
		TeamID int64
		UserID int64
		Role   string
	}
	h.Table("team_members").Order("user_id").Find(&members)
	if len(members) != 2 || members[0].UserID != 2 || members[1].UserID != 3 {
		t.Fatalf("unexpected members: %+v", members)
	}
	for _, m := range members {
		if m.TeamID != id || m.Role != "operator" {
			t.Fatalf("unexpected member: %+v", m)
		}
	}

	for _, tbl := range []string{"templates", "groups", "pages", "smtp", "campaigns", "results", "mail_logs"} {
		var n int
		h.Table(tbl).Where("team_id <> ? AND user_id IN (SELECT id FROM users)", id).Count(&n)
		if n != 0 {
			t.Errorf("%s has %d owned rows outside the default team", tbl, n)
		}
	}
	var ownerless int
	h.Table("templates").Where("name = 'Plot' AND team_id = 0").Count(&ownerless)
	if ownerless != 1 {
		t.Error("template with no owner was moved into a team")
	}
	var orphan int
	h.Table("pages").Where("name = 'Orphan' AND team_id = 0").Count(&orphan)
	if orphan != 1 {
		t.Error("page of a deleted user was moved into a team")
	}
	var names []string
	h.Table("templates").Where("name = 'Invoice'").Pluck("name", &names)
	if len(names) != 2 {
		t.Errorf("expected two Invoice templates, got %d", len(names))
	}
	var launched int64
	row := h.Table("campaigns").Select("launched_by").Where("id = 7").Row()
	if err := row.Scan(&launched); err != nil || launched != 2 {
		t.Errorf("launched_by = %d, err %v", launched, err)
	}
	var mine, preset int64
	h.Table("url_templates").Select("team_id").Where("name = 'mine'").Row().Scan(&mine)
	h.Table("url_templates").Select("team_id").Where("name = 'preset'").Row().Scan(&preset)
	if mine != id || preset != 0 {
		t.Errorf("url_templates team_id mine=%d preset=%d", mine, preset)
	}

	if err := goose.RunMigrationsOnDb(conf, dir, 20261128000001, h.DB()); err != nil {
		t.Fatalf("down migration failed: %v", err)
	}
	if h.HasTable("teams") {
		t.Error("teams table still present after down")
	}
}
