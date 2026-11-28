package models

import (
	"encoding/json"
	"strings"

	"github.com/gophish/gophish/crypto"
	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) postTestIMAP(c *check.C, password string) IMAP {
	im := IMAP{Name: "imap", Host: "imap.example.com", Port: 993, Username: "reporter", Password: password, TLS: true}
	c.Assert(PostIMAP(&im, 1), check.IsNil)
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
	c.Assert(UpdateIMAP(&update, 1), check.IsNil)
	got, err := GetIMAPById(im.Id, 1)
	c.Assert(err, check.IsNil)
	c.Assert(got.Password, check.Equals, "stored-imap")
}

func (s *ModelsSuite) TestUpdateIMAPEncryptsPassword(c *check.C) {
	defer crypto.Unload()
	c.Assert(crypto.LoadKey(s.newTestKey(c), crypto.SourceSession), check.IsNil)
	im := s.postTestIMAP(c, "first-imap")
	update := im
	update.Password = "second-imap"
	c.Assert(UpdateIMAP(&update, 1), check.IsNil)
	c.Assert(crypto.IsEncrypted(rawIMAPPassword(c, im.Id)), check.Equals, true)
	got, err := GetIMAPById(im.Id, 1)
	c.Assert(err, check.IsNil)
	c.Assert(got.Password, check.Equals, "second-imap")
}

func (s *ModelsSuite) TestIMAPFillStoredPassword(c *check.C) {
	im := s.postTestIMAP(c, "stored-imap")
	form := IMAP{Id: im.Id, Host: im.Host, Port: im.Port, Username: im.Username}
	c.Assert(form.FillStoredPassword(1), check.IsNil)
	c.Assert(form.Password, check.Equals, "stored-imap")

	other := IMAP{Id: im.Id, Host: im.Host, Port: im.Port, Username: im.Username}
	c.Assert(other.FillStoredPassword(2), check.IsNil)
	c.Assert(other.Password, check.Equals, "")
}
