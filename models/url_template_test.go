package models

import (
	"github.com/jinzhu/gorm"
	check "gopkg.in/check.v1"
)

func postScopedURLTemplate(c *check.C, sc Scope, name, url string) URLTemplate {
	t := URLTemplate{Name: name, URL: url, Category: "Custom", UserId: sc.UserId, TeamId: sc.TeamId}
	c.Assert(PostURLTemplate(&t), check.IsNil)
	return t
}

func urlTemplateIds(ts []URLTemplate) map[int64]bool {
	ids := map[int64]bool{}
	for _, t := range ts {
		ids[t.Id] = true
	}
	return ids
}

func (s *ModelsSuite) TestURLTemplateTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	t := postScopedURLTemplate(c, a, "Portal", "https://[DOMAIN]/a")

	ts, err := GetURLTemplates(b)
	c.Assert(err, check.IsNil)
	c.Assert(urlTemplateIds(ts)[t.Id], check.Equals, false)
	c.Assert(len(ts), check.Equals, len(presetURLTemplates))
	for _, p := range ts {
		c.Assert(p.IsPreset, check.Equals, true)
	}
	_, err = GetURLTemplate(t.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := URLTemplate{Id: t.Id, Name: "Taken", URL: "https://[DOMAIN]/b", Category: "Custom"}
	c.Assert(PutURLTemplate(&put, b), check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeleteURLTemplate(t.Id, b), check.IsNil)

	got, err := GetURLTemplate(t.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Portal")
	c.Assert(got.URL, check.Equals, "https://[DOMAIN]/a")
}

func (s *ModelsSuite) TestURLTemplatePresetsSharedByTeams(c *check.C) {
	var preset URLTemplate
	c.Assert(db.Where("is_preset = ?", true).First(&preset).Error, check.IsNil)
	for _, sc := range []Scope{s.scope(), s.newTeamScope(c, "B")} {
		got, err := GetURLTemplate(preset.Id, sc)
		c.Assert(err, check.IsNil)
		c.Assert(got.Name, check.Equals, preset.Name)
		c.Assert(PutURLTemplate(&URLTemplate{Id: preset.Id, Name: "x", URL: "y"}, sc), check.Equals, gorm.ErrRecordNotFound)
	}
}

func (s *ModelsSuite) TestURLTemplateSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	t := postScopedURLTemplate(c, x, "Portal", "https://[DOMAIN]/x")

	ts, err := GetURLTemplates(y)
	c.Assert(err, check.IsNil)
	c.Assert(urlTemplateIds(ts)[t.Id], check.Equals, true)
	got, err := GetURLTemplate(t.Id, y)
	c.Assert(err, check.IsNil)
	got.URL = "https://[DOMAIN]/y"
	got.UserId = y.UserId
	c.Assert(PutURLTemplate(&got, y), check.IsNil)

	again, err := GetURLTemplate(t.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.URL, check.Equals, "https://[DOMAIN]/y")
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestURLTemplatePostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedURLTemplate(c, a, "Portal", "https://[DOMAIN]/a")

	t := URLTemplate{Id: orig.Id, Name: "Taken", URL: "https://[DOMAIN]/b", Category: "Custom", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PostURLTemplate(&t), check.IsNil)
	c.Assert(t.Id, check.Not(check.Equals), orig.Id)

	got, err := GetURLTemplate(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Portal")
	_, err = GetURLTemplate(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetURLTemplate(t.Id, b)
	c.Assert(err, check.IsNil)
}

func (s *ModelsSuite) TestURLTemplateNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedURLTemplate(c, a, "Portal", "https://[DOMAIN]/a")
	dup := URLTemplate{Name: "Portal", URL: "https://[DOMAIN]/x", Category: "Custom", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostURLTemplate(&dup), check.Equals, ErrURLTemplateNameInUse)
	postScopedURLTemplate(c, b, "Portal", "https://[DOMAIN]/b")
	postScopedURLTemplate(c, a, presetURLTemplates[0].Name, "https://[DOMAIN]/p")

	other := postScopedURLTemplate(c, a, "Other", "https://[DOMAIN]/o")
	other.Name = "Portal"
	c.Assert(PutURLTemplate(&other, a), check.Equals, ErrURLTemplateNameInUse)

	legacy := URLTemplate{Name: "Portal", URL: "https://[DOMAIN]/l", Category: "Custom", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.URL = "https://[DOMAIN]/changed"
	c.Assert(PutURLTemplate(&legacy, a), check.IsNil)
}
