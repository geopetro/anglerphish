package models

import (
	"encoding/base64"
	"strings"

	"github.com/jinzhu/gorm"

	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestTemplateTrackAttachmentsPersists(ch *check.C) {
	t := Template{Name: "Track Attachments Template", UserId: 1, TeamId: s.scope().TeamId}
	t.Subject = "s"
	t.Text = "t"
	t.TrackAttachments = true
	ch.Assert(PostTemplate(&t), check.Equals, nil)

	got, err := GetTemplate(t.Id, s.scope())
	ch.Assert(err, check.Equals, nil)
	ch.Assert(got.TrackAttachments, check.Equals, true)
}

func (s *ModelsSuite) TestTemplateValidateNamesBadAttachment(ch *check.C) {
	t := Template{Name: "Bad Attachment Template", UserId: 1, TeamId: s.scope().TeamId}
	t.Subject = "s"
	t.Text = "t"
	t.Attachments = []Attachment{{
		Name:    "broken.docx",
		Content: base64.StdEncoding.EncodeToString([]byte("this is not a zip")),
	}}
	err := t.Validate()
	ch.Assert(err, check.NotNil)
	ch.Assert(strings.Contains(err.Error(), "broken.docx"), check.Equals, true)
}

func postScopedTemplate(ch *check.C, sc Scope, name, text string) Template {
	t := Template{Name: name, Subject: "s", Text: text, UserId: sc.UserId, TeamId: sc.TeamId}
	ch.Assert(PostTemplate(&t), check.IsNil)
	return t
}

func (s *ModelsSuite) TestTemplateTeamIsolation(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	t := postScopedTemplate(ch, a, "Invoice", "a")

	ts, err := GetTemplates(b)
	ch.Assert(err, check.IsNil)
	ch.Assert(ts, check.HasLen, 0)
	_, err = GetTemplate(t.Id, b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetTemplateByName("Invoice", b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := Template{Id: t.Id, Name: "Taken", Subject: "s", Text: "b", UserId: b.UserId, TeamId: b.TeamId}
	ch.Assert(PutTemplate(&put), check.Equals, gorm.ErrRecordNotFound)
	ch.Assert(DeleteTemplate(t.Id, b), check.Equals, gorm.ErrRecordNotFound)
	ch.Assert(DeleteTemplates([]int64{t.Id}, b), check.Equals, gorm.ErrRecordNotFound)

	got, err := GetTemplate(t.Id, a)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.Name, check.Equals, "Invoice")
	ch.Assert(got.Text, check.Equals, "a")
}

func (s *ModelsSuite) TestTemplateSharedInTeam(ch *check.C) {
	x := s.newTeamScope(ch, "A")
	y := s.newMemberScope(ch, x.TeamId, "Y")
	t := postScopedTemplate(ch, x, "Invoice", "x")

	ts, err := GetTemplates(y)
	ch.Assert(err, check.IsNil)
	ch.Assert(ts, check.HasLen, 1)
	got, err := GetTemplate(t.Id, y)
	ch.Assert(err, check.IsNil)
	got.Text = "y"
	got.TeamId, got.UserId = y.TeamId, y.UserId
	ch.Assert(PutTemplate(&got), check.IsNil)

	again, err := GetTemplate(t.Id, x)
	ch.Assert(err, check.IsNil)
	ch.Assert(again.Text, check.Equals, "y")
	ch.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestTemplatePostIgnoresForeignId(ch *check.C) {
	a := s.newTeamScope(ch, "A")
	b := s.newTeamScope(ch, "B")
	orig := postScopedTemplate(ch, a, "Invoice", "a")

	t := Template{Id: orig.Id, Name: "Taken", Subject: "s", Text: "b", UserId: b.UserId, TeamId: b.TeamId}
	ch.Assert(PostTemplate(&t), check.IsNil)
	ch.Assert(t.Id, check.Not(check.Equals), orig.Id)

	got, err := GetTemplate(orig.Id, a)
	ch.Assert(err, check.IsNil)
	ch.Assert(got.Name, check.Equals, "Invoice")
	_, err = GetTemplate(orig.Id, b)
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ts, err := GetTemplates(b)
	ch.Assert(err, check.IsNil)
	ch.Assert(ts, check.HasLen, 1)
	ch.Assert(ts[0].Name, check.Equals, "Taken")
}

func (s *ModelsSuite) TestTemplateNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedTemplate(c, a, "Invoice", "a")
	dup := Template{Name: "Invoice", Subject: "s", Text: "x", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostTemplate(&dup), check.Equals, ErrTemplateNameInUse)
	postScopedTemplate(c, b, "Invoice", "b")

	other := postScopedTemplate(c, a, "Other", "o")
	other.Name = "Invoice"
	c.Assert(PutTemplate(&other), check.Equals, ErrTemplateNameInUse)

	legacy := Template{Name: "Invoice", Subject: "s", Text: "l", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.Text = "changed"
	c.Assert(PutTemplate(&legacy), check.IsNil)
}
