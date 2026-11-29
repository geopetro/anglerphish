package models

import (
	"encoding/json"
	"strings"

	"github.com/gophish/gophish/crypto"
	"github.com/jinzhu/gorm"
	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) postTestIMAP(c *check.C, password string) IMAP {
	im := IMAP{Name: "imap", Host: "imap.example.com", Port: 993, Username: "reporter", Password: password, TLS: true}
	c.Assert(PostIMAP(&im, s.scope()), check.IsNil)
	return im
}

func rawIMAPPassword(c *check.C, id int64) string {
	var values []string
	c.Assert(db.Table("imap").Where("id = ?", id).Pluck("password", &values).Error, check.IsNil)
	c.Assert(values, check.HasLen, 1)
	return values[0]
}

func (s *ModelsSuite) TestIMAPJSONOmitsPassword(c *check.C) {
	im := IMAP{Host: "imap.example.com", Username: "reporter", Password: "imap-pw-123"}
	for _, v := range []interface{}{im, &im, []IMAP{im}} {
		b, err := json.Marshal(v)
		c.Assert(err, check.IsNil)
		c.Assert(strings.Contains(string(b), "imap-pw-123"), check.Equals, false)
	}
}

func (s *ModelsSuite) TestIMAPJSONAcceptsPassword(c *check.C) {
	im := IMAP{}
	c.Assert(json.Unmarshal([]byte(`{"password":"typed"}`), &im), check.IsNil)
	c.Assert(im.Password, check.Equals, "typed")
}

func (s *ModelsSuite) TestUpdateIMAPKeepsPasswordWhenEmpty(c *check.C) {
	im := s.postTestIMAP(c, "stored-imap")
	update := im
	update.Password = ""
	c.Assert(UpdateIMAP(&update, s.scope()), check.IsNil)
	got, err := GetIMAPById(im.Id, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(got.Password, check.Equals, "stored-imap")
}

func (s *ModelsSuite) TestUpdateIMAPEncryptsPassword(c *check.C) {
	defer crypto.Unload()
	c.Assert(crypto.LoadKey(s.newTestKey(c), crypto.SourceSession), check.IsNil)
	im := s.postTestIMAP(c, "first-imap")
	update := im
	update.Password = "second-imap"
	c.Assert(UpdateIMAP(&update, s.scope()), check.IsNil)
	c.Assert(crypto.IsEncrypted(rawIMAPPassword(c, im.Id)), check.Equals, true)
	got, err := GetIMAPById(im.Id, s.scope())
	c.Assert(err, check.IsNil)
	c.Assert(got.Password, check.Equals, "second-imap")
}

func (s *ModelsSuite) TestIMAPFillStoredPassword(c *check.C) {
	im := s.postTestIMAP(c, "stored-imap")
	form := IMAP{Id: im.Id, Host: im.Host, Port: im.Port, Username: im.Username}
	c.Assert(form.FillStoredPassword(s.scope()), check.IsNil)
	c.Assert(form.Password, check.Equals, "stored-imap")

	other := IMAP{Id: im.Id, Host: im.Host, Port: im.Port, Username: im.Username}
	c.Assert(other.FillStoredPassword(s.newTeamScope(c, "B")), check.IsNil)
	c.Assert(other.Password, check.Equals, "")
}

func postScopedIMAP(c *check.C, sc Scope, name string) IMAP {
	im := IMAP{Name: name, Host: "127.0.0.1", Port: 993, Username: "reporter", Password: "pw", TLS: true}
	c.Assert(PostIMAP(&im, sc), check.IsNil)
	return im
}

func (s *ModelsSuite) TestIMAPTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	im := postScopedIMAP(c, a, "Inbox A")

	ims, err := GetIMAP(b)
	c.Assert(err, check.IsNil)
	c.Assert(ims, check.HasLen, 0)
	_, err = GetIMAPById(im.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := im
	put.Name = "Taken"
	c.Assert(UpdateIMAP(&put, b), check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeleteIMAPById(im.Id, b), check.IsNil)
	c.Assert(DeleteIMAP(b), check.IsNil)

	got, err := GetIMAPById(im.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Inbox A")
	c.Assert(got.UserId, check.Equals, a.UserId)
}

func (s *ModelsSuite) TestGetAllIMAPIds(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	ia := postScopedIMAP(c, a, "Inbox A")
	ib := postScopedIMAP(c, b, "Inbox B")
	orphan := postScopedIMAP(c, b, "Orphan")
	c.Assert(db.Exec("UPDATE imap SET team_id = 99999 WHERE id = ?", orphan.Id).Error, check.IsNil)
	c.Assert(db.Exec("UPDATE imap SET enabled = ? WHERE id = ?", true, ia.Id).Error, check.IsNil)

	ims, err := GetAllIMAPIds()
	c.Assert(err, check.IsNil)
	c.Assert(ims, check.HasLen, 2)
	got := map[int64]IMAP{}
	for _, im := range ims {
		got[im.Id] = im
	}
	c.Assert(got[ia.Id].TeamId, check.Equals, a.TeamId)
	c.Assert(got[ib.Id].TeamId, check.Equals, b.TeamId)
	c.Assert(got[ia.Id].Enabled, check.Equals, true)
	c.Assert(got[ib.Id].Enabled, check.Equals, false)
	c.Assert(got[ia.Id].Password, check.Equals, "")
	c.Assert(got[ia.Id].Host, check.Equals, "")
}

func (s *ModelsSuite) TestIMAPSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	im := postScopedIMAP(c, x, "Inbox")

	ims, err := GetIMAP(y)
	c.Assert(err, check.IsNil)
	c.Assert(ims, check.HasLen, 1)
	got, err := GetIMAPById(im.Id, y)
	c.Assert(err, check.IsNil)
	got.Name = "Inbox Y"
	c.Assert(UpdateIMAP(&got, y), check.IsNil)

	again, err := GetIMAPById(im.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.Name, check.Equals, "Inbox Y")
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestIMAPPostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedIMAP(c, a, "Inbox A")

	im := IMAP{Id: orig.Id, Name: "Taken", Host: "127.0.0.1", Port: 993, Username: "b", Password: "pw", TLS: true}
	c.Assert(PostIMAP(&im, b), check.IsNil)
	c.Assert(im.Id, check.Not(check.Equals), orig.Id)

	got, err := GetIMAPById(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Inbox A")
	_, err = GetIMAPById(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ims, err := GetIMAP(b)
	c.Assert(err, check.IsNil)
	c.Assert(ims, check.HasLen, 1)
}
