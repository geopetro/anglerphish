package models

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jinzhu/gorm"

	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestPostSMTP(c *check.C) {
	smtp := SMTP{
		Name:        "Test SMTP",
		Host:        "1.1.1.1:25",
		FromAddress: "foo@example.com",
		UserId:      1,
		TeamId:      s.scope().TeamId,
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, nil)
	ss, err := GetSMTPs(s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ss), check.Equals, 1)
}

func (s *ModelsSuite) TestPostSMTPNoHost(c *check.C) {
	smtp := SMTP{
		Name:        "Test SMTP",
		FromAddress: "foo@example.com",
		UserId:      1,
		TeamId:      s.scope().TeamId,
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, ErrHostNotSpecified)
}

func (s *ModelsSuite) TestPostSMTPNoFrom(c *check.C) {
	smtp := SMTP{
		Name:   "Test SMTP",
		UserId: 1,
		TeamId: s.scope().TeamId,
		Host:   "1.1.1.1:25",
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, ErrFromAddressNotSpecified)
}

func (s *ModelsSuite) TestPostInvalidFrom(c *check.C) {
	smtp := SMTP{
		Name:        "Test SMTP",
		Host:        "1.1.1.1:25",
		FromAddress: "Foo Bar <foo@example.com>",
		UserId:      1,
		TeamId:      s.scope().TeamId,
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, ErrInvalidFromAddress)
}

func (s *ModelsSuite) TestPostInvalidFromEmail(c *check.C) {
	smtp := SMTP{
		Name:        "Test SMTP",
		Host:        "1.1.1.1:25",
		FromAddress: "example.com",
		UserId:      1,
		TeamId:      s.scope().TeamId,
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, ErrInvalidFromAddress)
}

func (s *ModelsSuite) TestPostSMTPValidHeader(c *check.C) {
	smtp := SMTP{
		Name:        "Test SMTP",
		Host:        "1.1.1.1:25",
		FromAddress: "foo@example.com",
		UserId:      1,
		TeamId:      s.scope().TeamId,
		Headers: []Header{
			Header{Key: "Reply-To", Value: "test@example.com"},
			Header{Key: "X-Mailer", Value: "gophish"},
		},
	}
	err := PostSMTP(&smtp)
	c.Assert(err, check.Equals, nil)
	ss, err := GetSMTPs(s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ss), check.Equals, 1)
}

func (s *ModelsSuite) TestSMTPGetDialer(ch *check.C) {
	host := "localhost"
	port := 25
	smtp := SMTP{
		Host:             fmt.Sprintf("%s:%d", host, port),
		IgnoreCertErrors: false,
	}
	d, err := smtp.GetDialer()
	ch.Assert(err, check.Equals, nil)

	dialer := d.(*Dialer).Dialer
	ch.Assert(dialer.Host, check.Equals, host)
	ch.Assert(dialer.Port, check.Equals, port)
	ch.Assert(dialer.TLSConfig.ServerName, check.Equals, host)
	ch.Assert(dialer.TLSConfig.InsecureSkipVerify, check.Equals, smtp.IgnoreCertErrors)
}

func (s *ModelsSuite) TestGetInvalidSMTP(ch *check.C) {
	_, err := GetSMTP(-1, s.scope())
	ch.Assert(err, check.Equals, gorm.ErrRecordNotFound)
}

func (s *ModelsSuite) TestDefaultDeniedDial(ch *check.C) {
	host := "169.254.169.254"
	port := 25
	smtp := SMTP{
		Host: fmt.Sprintf("%s:%d", host, port),
	}
	d, err := smtp.GetDialer()
	ch.Assert(err, check.Equals, nil)
	_, err = d.Dial()
	ch.Assert(err, check.ErrorMatches, ".*upstream connection denied.*")
}

func (s *ModelsSuite) TestSMTPJSONOmitsPassword(c *check.C) {
	smtp := SMTP{Name: "p", Host: "1.1.1.1:25", FromAddress: "foo@example.com", Username: "u", Password: "pw-value-123"}
	for _, v := range []interface{}{smtp, &smtp, Campaign{SMTP: smtp}} {
		b, err := json.Marshal(v)
		c.Assert(err, check.IsNil)
		c.Assert(strings.Contains(string(b), "pw-value-123"), check.Equals, false)
	}
}

func (s *ModelsSuite) TestSMTPJSONAcceptsPassword(c *check.C) {
	smtp := SMTP{}
	c.Assert(json.Unmarshal([]byte(`{"password":"typed"}`), &smtp), check.IsNil)
	c.Assert(smtp.Password, check.Equals, "typed")
}

func postScopedSMTP(c *check.C, sc Scope, name string) SMTP {
	p := SMTP{Name: name, Host: "1.1.1.1:25", FromAddress: "foo@example.com", UserId: sc.UserId, TeamId: sc.TeamId}
	p.Headers = []Header{{Key: "X-Team", Value: "a"}}
	c.Assert(PostSMTP(&p), check.IsNil)
	return p
}

func (s *ModelsSuite) TestSMTPTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	p := postScopedSMTP(c, a, "Relay")

	ps, err := GetSMTPs(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 0)
	_, err = GetSMTP(p.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetSMTPByName("Relay", b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := SMTP{Id: p.Id, Name: "Taken", Host: "2.2.2.2:25", FromAddress: "bar@example.com", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PutSMTP(&put), check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeleteSMTP(p.Id, b), check.Equals, gorm.ErrRecordNotFound)

	got, err := GetSMTP(p.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Relay")
	c.Assert(got.Host, check.Equals, "1.1.1.1:25")
	c.Assert(got.Headers, check.HasLen, 1)
}

func (s *ModelsSuite) TestSMTPSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	p := postScopedSMTP(c, x, "Relay")

	ps, err := GetSMTPs(y)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
	got, err := GetSMTP(p.Id, y)
	c.Assert(err, check.IsNil)
	got.Host = "2.2.2.2:25"
	got.TeamId, got.UserId = y.TeamId, y.UserId
	c.Assert(PutSMTP(&got), check.IsNil)

	again, err := GetSMTP(p.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.Host, check.Equals, "2.2.2.2:25")
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestSMTPPostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedSMTP(c, a, "Relay")
	stored, err := GetSMTP(orig.Id, a)
	c.Assert(err, check.IsNil)

	p := SMTP{Id: orig.Id, Name: "Taken", Host: "2.2.2.2:25", FromAddress: "bar@example.com", UserId: b.UserId, TeamId: b.TeamId}
	p.Headers = []Header{{Id: stored.Headers[0].Id, Key: "X-B", Value: "b"}}
	c.Assert(PostSMTP(&p), check.IsNil)
	c.Assert(p.Id, check.Not(check.Equals), orig.Id)

	got, err := GetSMTP(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Relay")
	c.Assert(got.Headers, check.HasLen, 1)
	c.Assert(got.Headers[0].Key, check.Equals, "X-Team")
	_, err = GetSMTP(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ps, err := GetSMTPs(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
}

func (s *ModelsSuite) TestSMTPNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedSMTP(c, a, "Relay")
	dup := SMTP{Name: "Relay", Host: "1.1.1.1:25", FromAddress: "foo@example.com", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostSMTP(&dup), check.Equals, ErrSMTPNameInUse)
	postScopedSMTP(c, b, "Relay")

	other := postScopedSMTP(c, a, "Other")
	other.Name = "Relay"
	c.Assert(PutSMTP(&other), check.Equals, ErrSMTPNameInUse)

	legacy := SMTP{Name: "Relay", Host: "1.1.1.1:25", FromAddress: "foo@example.com", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.Host = "2.2.2.2:25"
	c.Assert(PutSMTP(&legacy), check.IsNil)
}
