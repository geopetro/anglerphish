package models

import (
	"github.com/jinzhu/gorm"
	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestQRCodeTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	qr := QRCode{URL: "https://example.com/a", Size: "256"}
	c.Assert(qr.Save(a), check.IsNil)

	qrs, err := GetQRCodes(b)
	c.Assert(err, check.IsNil)
	c.Assert(qrs, check.HasLen, 0)
	_, err = GetQRCode(qr.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	got, err := GetQRCode(qr.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.URL, check.Equals, "https://example.com/a")
	c.Assert(got.UserId, check.Equals, a.UserId)
}

func (s *ModelsSuite) TestQRCodeSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	qr := QRCode{URL: "https://example.com/x", Size: "256"}
	c.Assert(qr.Save(x), check.IsNil)

	qrs, err := GetQRCodes(y)
	c.Assert(err, check.IsNil)
	c.Assert(qrs, check.HasLen, 1)
	got, err := GetQRCode(qr.Id, y)
	c.Assert(err, check.IsNil)
	c.Assert(got.Delete(), check.IsNil)
	_, err = GetQRCode(qr.Id, x)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
}

func (s *ModelsSuite) TestQRCodeSaveIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := QRCode{URL: "https://example.com/a", Size: "256"}
	c.Assert(orig.Save(a), check.IsNil)

	qr := QRCode{Id: orig.Id, URL: "https://example.com/b", Size: "256"}
	c.Assert(qr.Save(b), check.IsNil)
	c.Assert(qr.Id, check.Not(check.Equals), orig.Id)

	got, err := GetQRCode(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.URL, check.Equals, "https://example.com/a")
	_, err = GetQRCode(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	qrs, err := GetQRCodes(b)
	c.Assert(err, check.IsNil)
	c.Assert(qrs, check.HasLen, 1)
}
