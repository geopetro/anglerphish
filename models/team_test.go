package models

import (
	"gopkg.in/check.v1"
)

func (s *ModelsSuite) newTeamUser(c *check.C, name, role string) User {
	r, err := GetRoleBySlug(role)
	c.Assert(err, check.Equals, nil)
	u := User{Username: name, ApiKey: name + "-key", RoleID: r.ID}
	c.Assert(db.Save(&u).Error, check.Equals, nil)
	return u
}

func (s *ModelsSuite) insertTemplateInTeam(c *check.C, tid, uid int64) {
	t := Template{Name: "T", Text: "x", UserId: uid}
	c.Assert(db.Create(&t).Error, check.Equals, nil)
	c.Assert(db.Exec("UPDATE templates SET team_id = ? WHERE id = ?", tid, t.Id).Error, check.Equals, nil)
}

func (s *ModelsSuite) TestDefaultTeamExists(c *check.C) {
	teams, err := GetTeams()
	c.Assert(err, check.Equals, nil)
	c.Assert(teams, check.HasLen, 1)
	c.Assert(teams[0].IsDefault, check.Equals, true)
	c.Assert(teams[0].Name, check.Equals, "Default")
}

func (s *ModelsSuite) TestPostTeamNameRules(c *check.C) {
	c.Assert(PostTeam(&Team{Name: "   "}), check.Equals, ErrTeamNameNotSpecified)
	t := Team{Name: "  Acme "}
	c.Assert(PostTeam(&t), check.Equals, nil)
	got, err := GetTeam(t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(got.Name, check.Equals, "Acme")
	c.Assert(PostTeam(&Team{Name: "Acme"}), check.Equals, ErrTeamNameTaken)
	_, err = GetTeam(99999)
	c.Assert(err, check.Equals, ErrTeamNotFound)
}

func (s *ModelsSuite) TestRenameDefaultTeam(c *check.C) {
	d, err := GetDefaultTeam()
	c.Assert(err, check.Equals, nil)
	d.Name = "Main"
	c.Assert(PutTeam(&d), check.Equals, nil)
	d2, err := GetDefaultTeam()
	c.Assert(err, check.Equals, nil)
	c.Assert(d2.Id, check.Equals, d.Id)
	c.Assert(d2.Name, check.Equals, "Main")
	c.Assert(d2.IsDefault, check.Equals, true)
}

func (s *ModelsSuite) TestDeleteTeamRules(c *check.C) {
	d, _ := GetDefaultTeam()
	c.Assert(DeleteTeam(d.Id), check.Equals, ErrDefaultTeamDelete)

	full := Team{Name: "Full"}
	c.Assert(PostTeam(&full), check.Equals, nil)
	s.insertTemplateInTeam(c, full.Id, 1)
	c.Assert(DeleteTeam(full.Id), check.Equals, ErrTeamNotEmpty)

	empty := Team{Name: "Empty"}
	c.Assert(PostTeam(&empty), check.Equals, nil)
	c.Assert(PutTeamMember(&TeamMember{TeamId: empty.Id, UserId: 1, Role: TeamRoleOperator}), check.Equals, nil)
	c.Assert(DeleteTeam(empty.Id), check.Equals, nil)
	_, err := GetTeam(empty.Id)
	c.Assert(err, check.Equals, ErrTeamNotFound)
	ms, err := GetTeamMembers(empty.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(ms, check.HasLen, 0)
}

func (s *ModelsSuite) TestDeleteTeamRemovesSettingsRows(c *check.C) {
	t := Team{Name: "Settings"}
	c.Assert(PostTeam(&t), check.Equals, nil)
	sc := Scope{TeamId: t.Id, UserId: 1}
	c.Assert(PutGlobalVariables(&GlobalVariables{FirstName: "Ann"}, sc), check.Equals, nil)
	c.Assert(db.Create(&NonCampaignStats{TeamId: t.Id, ReportCount: 3}).Error, check.Equals, nil)

	has, err := TeamHasObjects(t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(has, check.Equals, false)
	c.Assert(DeleteTeam(t.Id), check.Equals, nil)

	n := 0
	c.Assert(db.Table("global_variables").Where("team_id = ?", t.Id).Count(&n).Error, check.Equals, nil)
	c.Assert(n, check.Equals, 0)
	c.Assert(db.Table("non_campaign_stats").Where("team_id = ?", t.Id).Count(&n).Error, check.Equals, nil)
	c.Assert(n, check.Equals, 0)
}

func (s *ModelsSuite) TestTeamMembership(c *check.C) {
	u := s.newTeamUser(c, "member1", RoleUser)
	a := Team{Name: "A"}
	b := Team{Name: "B"}
	c.Assert(PostTeam(&a), check.Equals, nil)
	c.Assert(PostTeam(&b), check.Equals, nil)

	c.Assert(PutTeamMember(&TeamMember{TeamId: a.Id, UserId: u.Id, Role: "boss"}), check.Equals, ErrInvalidTeamRole)
	c.Assert(PutTeamMember(&TeamMember{TeamId: a.Id, UserId: u.Id, Role: TeamRoleOperator}), check.Equals, nil)
	c.Assert(PutTeamMember(&TeamMember{TeamId: a.Id, UserId: u.Id, Role: TeamRoleBuilder}), check.Equals, nil)
	ms, err := GetTeamMembers(a.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(ms, check.HasLen, 1)
	c.Assert(ms[0].Role, check.Equals, TeamRoleBuilder)
	c.Assert(ms[0].Username, check.Equals, "member1")

	c.Assert(SetUserTeams(u.Id, []TeamMember{{TeamId: b.Id, Role: TeamRoleOperator}, {TeamId: 99999, Role: TeamRoleOperator}}), check.Equals, ErrTeamNotFound)
	c.Assert(SetUserTeams(u.Id, []TeamMember{{TeamId: b.Id, Role: "x"}}), check.Equals, ErrInvalidTeamRole)
	got, _ := GetUserMemberships(u.Id)
	c.Assert(got, check.HasLen, 1)
	c.Assert(got[0].TeamId, check.Equals, a.Id)

	c.Assert(SetUserTeams(u.Id, []TeamMember{{TeamId: b.Id, Role: TeamRoleOperator}}), check.Equals, nil)
	got, _ = GetUserMemberships(u.Id)
	c.Assert(got, check.HasLen, 1)
	c.Assert(got[0].TeamId, check.Equals, b.Id)
	c.Assert(got[0].TeamName, check.Equals, "B")

	s.insertTemplateInTeam(c, b.Id, u.Id)
	c.Assert(DeleteTeamMember(b.Id, u.Id), check.Equals, nil)
	has, err := TeamHasObjects(b.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(has, check.Equals, true)
}

func (s *ModelsSuite) TestAccessibleTeams(c *check.C) {
	b := Team{Name: "B"}
	cc := Team{Name: "C"}
	other := Team{Name: "A"}
	c.Assert(PostTeam(&b), check.Equals, nil)
	c.Assert(PostTeam(&cc), check.Equals, nil)
	c.Assert(PostTeam(&other), check.Equals, nil)
	admin, _ := GetUser(1)
	all, err := AccessibleTeams(admin)
	c.Assert(err, check.Equals, nil)
	c.Assert(all, check.HasLen, 4)
	c.Assert(all[0].IsDefault, check.Equals, true)
	c.Assert(all[1].Name, check.Equals, "A")

	u := s.newTeamUser(c, "member2", RoleUser)
	_, err = FirstTeam(u)
	c.Assert(err, check.Equals, ErrNoTeam)
	c.Assert(SetUserTeams(u.Id, []TeamMember{{TeamId: cc.Id, Role: TeamRoleOperator}, {TeamId: b.Id, Role: TeamRoleBuilder}}), check.Equals, nil)
	ts, err := AccessibleTeams(u)
	c.Assert(err, check.Equals, nil)
	c.Assert(ts, check.HasLen, 2)
	c.Assert(ts[0].Name, check.Equals, "B")
	c.Assert(ts[1].Name, check.Equals, "C")
	f, err := FirstTeam(u)
	c.Assert(err, check.Equals, nil)
	c.Assert(f.Id, check.Equals, b.Id)
	ok, err := CanAccessTeam(u, other.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, false)
	ok, _ = CanAccessTeam(u, b.Id)
	c.Assert(ok, check.Equals, true)
	ok, _ = CanAccessTeam(admin, other.Id)
	c.Assert(ok, check.Equals, true)
}

func (s *ModelsSuite) TestTeamMembersMarkAdmins(c *check.C) {
	t := Team{Name: "Admins"}
	c.Assert(PostTeam(&t), check.Equals, nil)
	a := s.newTeamUser(c, "adminmember", RoleAdmin)
	o := s.newTeamUser(c, "opmember", RoleUser)
	c.Assert(PutTeamMember(&TeamMember{TeamId: t.Id, UserId: a.Id, Role: TeamRoleOperator}), check.Equals, nil)
	c.Assert(PutTeamMember(&TeamMember{TeamId: t.Id, UserId: o.Id, Role: TeamRoleOperator}), check.Equals, nil)
	ms, err := GetTeamMembers(t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(ms, check.HasLen, 2)
	for _, m := range ms {
		c.Assert(m.IsAdmin, check.Equals, m.UserId == a.Id)
	}
	mem, err := GetUserMemberships(a.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(mem, check.HasLen, 1)
	c.Assert(mem[0].IsAdmin, check.Equals, true)
}

func (s *ModelsSuite) TestTeamRole(c *check.C) {
	t := Team{Name: "R"}
	c.Assert(PostTeam(&t), check.Equals, nil)
	admin, _ := GetUser(1)
	r, err := TeamRole(admin, t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(r, check.Equals, TeamRoleAdmin)
	u := s.newTeamUser(c, "member3", RoleUser)
	c.Assert(PutTeamMember(&TeamMember{TeamId: t.Id, UserId: u.Id, Role: TeamRoleBuilder}), check.Equals, nil)
	r, err = TeamRole(u, t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(r, check.Equals, TeamRoleBuilder)
}

func (s *ModelsSuite) TestTeamUserNames(c *check.C) {
	t := Team{Name: "N"}
	c.Assert(PostTeam(&t), check.Equals, nil)
	member := s.newTeamUser(c, "nmember", RoleUser)
	creator := s.newTeamUser(c, "ncreator", RoleUser)
	launcher := s.newTeamUser(c, "nlauncher", RoleUser)
	c.Assert(PutTeamMember(&TeamMember{TeamId: t.Id, UserId: member.Id, Role: TeamRoleOperator}), check.Equals, nil)
	s.insertTemplateInTeam(c, t.Id, creator.Id)
	s.insertTemplateInTeam(c, t.Id, 424242)
	c.Assert(db.Exec("INSERT INTO campaigns (name, user_id, launched_by, team_id) VALUES ('c', ?, ?, ?)", 1, launcher.Id, t.Id).Error, check.Equals, nil)

	names, err := TeamUserNames(t.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(names[member.Id], check.Equals, "nmember")
	c.Assert(names[creator.Id], check.Equals, "ncreator")
	c.Assert(names[launcher.Id], check.Equals, "nlauncher")
	c.Assert(names[1], check.Equals, "admin")
	_, ok := names[424242]
	c.Assert(ok, check.Equals, false)
}

func (s *ModelsSuite) TestPostTeamIgnoresBodyId(c *check.C) {
	def, err := GetDefaultTeam()
	c.Assert(err, check.Equals, nil)
	t := Team{Id: def.Id, Name: "Other", IsDefault: true}
	c.Assert(PostTeam(&t), check.Equals, nil)
	c.Assert(t.Id, check.Not(check.Equals), def.Id)
	c.Assert(t.IsDefault, check.Equals, false)
	got, err := GetTeam(def.Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(got.Name, check.Equals, def.Name)
	c.Assert(got.IsDefault, check.Equals, true)
}

func (s *ModelsSuite) TestCanSend(c *check.C) {
	c.Assert(CanSend(TeamRoleAdmin), check.Equals, true)
	c.Assert(CanSend(TeamRoleOperator), check.Equals, true)
	c.Assert(CanSend(TeamRoleBuilder), check.Equals, false)
	c.Assert(CanSend(""), check.Equals, false)
	c.Assert(CanSend("boss"), check.Equals, false)
}
