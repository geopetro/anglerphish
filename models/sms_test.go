package models

import (
	"encoding/json"

	"github.com/jinzhu/gorm"

	check "gopkg.in/check.v1"
)

func (s *ModelsSuite) TestPostSMS(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, nil)
	ss, err := GetSMSs(s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(ss), check.Equals, 1)
}

func (s *ModelsSuite) TestPostSMSNoFrom(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, ErrFromNotSpecified)
}

func (s *ModelsSuite) TestPostSMSNoProvider(c *check.C) {
	sms := SMS{
		Name: "Test SMS",
		From: "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, ErrProviderNotSpecified)
}

func (s *ModelsSuite) TestPostSMSNoProviderConfig(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		UserId:   1,
		TeamId:   s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, ErrProviderConfigNotSpecified)
}

func (s *ModelsSuite) TestPostSMSInvalidProviderConfig(c *check.C) {
	sms := SMS{
		Name:           "Test SMS",
		Provider:       "twilio",
		From:           "+15555555555",
		ProviderConfig: `invalid json`,
		UserId:         1,
		TeamId:         s.scope().TeamId,
	}
	err := PostSMS(&sms)
	_, ok := err.(*json.SyntaxError)
	c.Assert(ok, check.Equals, true)
}

func (s *ModelsSuite) TestPostSMSInvalidTwilioConfig(c *check.C) {
	sms := SMS{
		Name:           "Test SMS",
		Provider:       "twilio",
		From:           "+15555555555",
		ProviderConfig: `{}`,
		UserId:         1,
		TeamId:         s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err.Error(), check.Equals, "Twilio Account SID and Auth Token are required")
}

func (s *ModelsSuite) TestPostSMSInvalidNexmoConfig(c *check.C) {
	sms := SMS{
		Name:           "Test SMS",
		Provider:       "nexmo",
		From:           "+15555555555",
		ProviderConfig: `{}`,
		UserId:         1,
		TeamId:         s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err.Error(), check.Equals, "Nexmo API Key and API Secret are required")
}

func (s *ModelsSuite) TestPostSMSUnsupportedProvider(c *check.C) {
	sms := SMS{
		Name:           "Test SMS",
		Provider:       "unsupported",
		From:           "+15555555555",
		ProviderConfig: `{}`,
		UserId:         1,
		TeamId:         s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err.Error(), check.Equals, "Unsupported SMS provider")
}

func (s *ModelsSuite) TestGetSMS(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, nil)

	ss, err := GetSMS(sms.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(ss.Name, check.Equals, sms.Name)
	c.Assert(ss.Provider, check.Equals, sms.Provider)
	c.Assert(ss.From, check.Equals, sms.From)
}

func (s *ModelsSuite) TestGetSMSByName(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, nil)

	ss, err := GetSMSByName(sms.Name, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(ss.Name, check.Equals, sms.Name)
	c.Assert(ss.Provider, check.Equals, sms.Provider)
	c.Assert(ss.From, check.Equals, sms.From)
}

func (s *ModelsSuite) TestGetInvalidSMS(c *check.C) {
	_, err := GetSMS(-1, s.scope())
	c.Assert(err, check.Not(check.Equals), nil)
}

func (s *ModelsSuite) TestPutSMS(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, nil)

	sms.Name = "Updated SMS"
	err = PutSMS(&sms)
	c.Assert(err, check.Equals, nil)

	ss, err := GetSMS(sms.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(ss.Name, check.Equals, "Updated SMS")
}

func (s *ModelsSuite) TestDeleteSMS(c *check.C) {
	sms := SMS{
		Name:     "Test SMS",
		Provider: "twilio",
		From:     "+15555555555",
		ProviderConfig: `{
			"account_sid": "test_sid",
			"auth_token": "test_token"
		}`,
		UserId: 1,
		TeamId: s.scope().TeamId,
	}
	err := PostSMS(&sms)
	c.Assert(err, check.Equals, nil)

	err = DeleteSMS(sms.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	_, err = GetSMS(sms.Id, s.scope())
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
}

func postScopedSMS(c *check.C, sc Scope, name string) SMS {
	p := SMS{Name: name, Provider: "twilio", From: "+15555555555",
		ProviderConfig: `{"account_sid": "sid", "auth_token": "token"}`, UserId: sc.UserId, TeamId: sc.TeamId}
	c.Assert(PostSMS(&p), check.IsNil)
	return p
}

func (s *ModelsSuite) TestSMSTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	p := postScopedSMS(c, a, "Twilio")

	ps, err := GetSMSs(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 0)
	_, err = GetSMS(p.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetSMSByName("Twilio", b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put, err := GetSMS(p.Id, a)
	c.Assert(err, check.IsNil)
	put.Name, put.From, put.UserId, put.TeamId = "Taken", "+15550000000", b.UserId, b.TeamId
	c.Assert(PutSMS(&put), check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeleteSMS(p.Id, b), check.IsNil)

	got, err := GetSMS(p.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Twilio")
	c.Assert(got.From, check.Equals, "+15555555555")
}

func (s *ModelsSuite) TestSMSSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	p := postScopedSMS(c, x, "Twilio")

	ps, err := GetSMSs(y)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
	got, err := GetSMS(p.Id, y)
	c.Assert(err, check.IsNil)
	got.From = "+15550000000"
	got.TeamId, got.UserId = y.TeamId, y.UserId
	c.Assert(PutSMS(&got), check.IsNil)

	again, err := GetSMS(p.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.From, check.Equals, "+15550000000")
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestSMSPostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedSMS(c, a, "Twilio")

	p := SMS{Id: orig.Id, Name: "Taken", Provider: "twilio", From: "+15550000000",
		ProviderConfig: `{"account_sid": "sid", "auth_token": "token"}`, UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PostSMS(&p), check.IsNil)
	c.Assert(p.Id, check.Not(check.Equals), orig.Id)

	got, err := GetSMS(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Twilio")
	_, err = GetSMS(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ps, err := GetSMSs(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
}

func (s *ModelsSuite) TestSMSNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedSMS(c, a, "Twilio")
	dup := SMS{Name: "Twilio", Provider: "twilio", From: "+15555555555",
		ProviderConfig: `{"account_sid": "sid", "auth_token": "token"}`, UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostSMS(&dup), check.Equals, ErrSMSNameInUse)
	postScopedSMS(c, b, "Twilio")

	other := postScopedSMS(c, a, "Other")
	other.Name = "Twilio"
	c.Assert(PutSMS(&other), check.Equals, ErrSMSNameInUse)

	legacy := SMS{Name: "Twilio", Provider: "twilio", From: "+15555555555",
		ProviderConfig: `{"account_sid": "sid", "auth_token": "token"}`, UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.From = "+15555555556"
	c.Assert(PutSMS(&legacy), check.IsNil)
}
