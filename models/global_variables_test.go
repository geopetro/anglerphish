package models

import (
	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestGlobalVariablesPerTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	c.Assert(PutGlobalVariables(&GlobalVariables{FirstName: "Ann", Custom: "x"}, a), check.IsNil)

	got, err := GetGlobalVariables(a)
	c.Assert(err, check.IsNil)
	c.Assert(got.FirstName, check.Equals, "Ann")
	c.Assert(got.Custom, check.Equals, "x")

	other, err := GetGlobalVariables(b)
	c.Assert(err, check.IsNil)
	c.Assert(other, check.DeepEquals, GlobalVariables{TeamId: b.TeamId})
}

func (s *ModelsSuite) TestMergeLegacyGlobalVariables(c *check.C) {
	role, err := GetRoleBySlug(RoleUser)
	c.Assert(err, check.IsNil)
	admin, err := GetRoleBySlug(RoleAdmin)
	c.Assert(err, check.IsNil)
	for _, id := range []int64{2, 3, 4} {
		r := role
		if id == 4 {
			r = admin
		}
		u := User{Id: id, Username: "legacy-user", Hash: "x", Role: r, RoleID: r.ID}
		u.Username += string(rune('0' + id))
		u.ApiKey = u.Username
		c.Assert(db.Save(&u).Error, check.IsNil)
	}
	legacy := "INSERT INTO global_variables_legacy (user_id, first_name, last_name, email, phone, position, custom) VALUES (?, ?, ?, '', '', '', ?)"
	c.Assert(db.Exec(legacy, 1, "Ann", "", "").Error, check.IsNil)
	c.Assert(db.Exec(legacy, 2, "Bob", "Lower", "x").Error, check.IsNil)
	c.Assert(db.Exec(legacy, 3, "", "", "y").Error, check.IsNil)
	// Admin 4 beats the lower-id non-admin user 2.
	c.Assert(db.Exec(legacy, 4, "", "Admin", "").Error, check.IsNil)

	c.Assert(MergeLegacyGlobalVariables(), check.IsNil)
	got, err := GetGlobalVariables(s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(got.FirstName, check.Equals, "Ann")
	c.Assert(got.Custom, check.Equals, "x")
	c.Assert(got.LastName, check.Equals, "Admin")
	var n int
	c.Assert(db.Table("global_variables_legacy").Count(&n).Error, check.IsNil)
	c.Assert(n, check.Equals, 0)

	c.Assert(MergeLegacyGlobalVariables(), check.IsNil)
	again, err := GetGlobalVariables(s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(again, check.DeepEquals, got)
}
