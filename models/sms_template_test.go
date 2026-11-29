package models

import (
	"time"

	"github.com/jinzhu/gorm"

	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestPostSMSTemplate(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "This is a test SMS template with {{.FirstName}} and {{.URL}} sent to {{.Phone}}",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)
	c.Assert(template.CharCount, check.Equals, len(template.Text))
	c.Assert(template.ModifiedDate, check.Not(check.Equals), time.Time{})

	ts, err := GetSMSTemplates(s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ts), check.Equals, 1)
	c.Assert(ts[0].Name, check.Equals, template.Name)
	c.Assert(ts[0].Text, check.Equals, template.Text)
	c.Assert(ts[0].CharCount, check.Equals, template.CharCount)
}

func (s *ModelsSuite) TestPostSMSTemplateNoName(c *check.C) {
	template := SMSTemplate{
		Text:   "This is a test SMS template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := template.Validate()
	c.Assert(err, check.Equals, ErrSMSTemplateNameNotSpecified)
}

func (s *ModelsSuite) TestPostSMSTemplateNoText(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := template.Validate()
	c.Assert(err, check.Equals, ErrSMSTemplateTextNotSpecified)
}

func (s *ModelsSuite) TestGetSMSTemplate(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "This is a test SMS template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)

	t, err := GetSMSTemplate(template.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(t.Name, check.Equals, template.Name)
	c.Assert(t.Text, check.Equals, template.Text)
	c.Assert(t.CharCount, check.Equals, template.CharCount)
}

func (s *ModelsSuite) TestGetSMSTemplateByName(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "This is a test SMS template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)

	t, err := GetSMSTemplateByName(template.Name, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(t.Name, check.Equals, template.Name)
	c.Assert(t.Text, check.Equals, template.Text)
	c.Assert(t.CharCount, check.Equals, template.CharCount)
}

func (s *ModelsSuite) TestGetInvalidSMSTemplate(c *check.C) {
	_, err := GetSMSTemplate(-1, s.scope())
	c.Assert(err, check.Not(check.Equals), nil)
}

func (s *ModelsSuite) TestPutSMSTemplate(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "This is a test SMS template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)

	template.Name = "Updated SMS Template"
	template.Text = "This is an updated SMS template"
	err = PutSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)
	c.Assert(template.CharCount, check.Equals, len(template.Text))

	t, err := GetSMSTemplate(template.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(t.Name, check.Equals, "Updated SMS Template")
	c.Assert(t.Text, check.Equals, "This is an updated SMS template")
	c.Assert(t.CharCount, check.Equals, len(t.Text))
}

func (s *ModelsSuite) TestDeleteSMSTemplate(c *check.C) {
	template := SMSTemplate{
		Name:   "Test SMS Template",
		Text:   "This is a test SMS template",
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMSTemplate(&template)
	c.Assert(err, check.Equals, nil)

	err = DeleteSMSTemplate(template.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	_, err = GetSMSTemplate(template.Id, s.scope())
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
}

func postScopedSMSTemplate(c *check.C, sc Scope, name, text string) SMSTemplate {
	t := SMSTemplate{Name: name, Text: text, UserId: sc.UserId, TeamId: sc.TeamId}
	c.Assert(PostSMSTemplate(&t), check.IsNil)
	return t
}

func (s *ModelsSuite) TestSMSTemplateTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	t := postScopedSMSTemplate(c, a, "Parcel", "a")

	ts, err := GetSMSTemplates(b)
	c.Assert(err, check.IsNil)
	c.Assert(ts, check.HasLen, 0)
	_, err = GetSMSTemplate(t.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetSMSTemplateByName("Parcel", b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := SMSTemplate{Id: t.Id, Name: "Taken", Text: "b", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PutSMSTemplate(&put), check.IsNil)
	c.Assert(DeleteSMSTemplate(t.Id, b), check.IsNil)
	c.Assert(DeleteSMSTemplates([]int64{t.Id}, b), check.IsNil)

	got, err := GetSMSTemplate(t.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Parcel")
	c.Assert(got.Text, check.Equals, "a")
}

func (s *ModelsSuite) TestSMSTemplateSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	t := postScopedSMSTemplate(c, x, "Parcel", "x")

	ts, err := GetSMSTemplates(y)
	c.Assert(err, check.IsNil)
	c.Assert(ts, check.HasLen, 1)
	got, err := GetSMSTemplate(t.Id, y)
	c.Assert(err, check.IsNil)
	got.Text = "y"
	got.TeamId, got.UserId = y.TeamId, y.UserId
	c.Assert(PutSMSTemplate(&got), check.IsNil)

	again, err := GetSMSTemplate(t.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.Text, check.Equals, "y")
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestSMSTemplatePostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedSMSTemplate(c, a, "Parcel", "a")

	t := SMSTemplate{Id: orig.Id, Name: "Taken", Text: "b", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PostSMSTemplate(&t), check.IsNil)
	c.Assert(t.Id, check.Not(check.Equals), orig.Id)

	got, err := GetSMSTemplate(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Parcel")
	_, err = GetSMSTemplate(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ts, err := GetSMSTemplates(b)
	c.Assert(err, check.IsNil)
	c.Assert(ts, check.HasLen, 1)
}

func (s *ModelsSuite) TestSMSTemplateNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedSMSTemplate(c, a, "Parcel", "a")
	dup := SMSTemplate{Name: "Parcel", Text: "x", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostSMSTemplate(&dup), check.Equals, ErrSMSTemplateNameInUse)
	postScopedSMSTemplate(c, b, "Parcel", "b")

	other := postScopedSMSTemplate(c, a, "Other", "o")
	other.Name = "Parcel"
	c.Assert(PutSMSTemplate(&other), check.Equals, ErrSMSTemplateNameInUse)

	legacy := SMSTemplate{Name: "Parcel", Text: "l", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.Text = "changed"
	c.Assert(PutSMSTemplate(&legacy), check.IsNil)
}
