package models

import (
	"github.com/jinzhu/gorm"
	check "gopkg.in/check.v1"
)

func postScopedReport(c *check.C, sc Scope) Report {
	r := Report{UserId: sc.UserId, TeamId: sc.TeamId, CampaignIds: "[1]", Format: "pdf"}
	c.Assert(PostReport(&r), check.IsNil)
	return r
}

func (s *ModelsSuite) TestReportTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	r := postScopedReport(c, a)

	rs, err := GetReports(b)
	c.Assert(err, check.IsNil)
	c.Assert(rs, check.HasLen, 0)
	stats, err := GetReportStats(b)
	c.Assert(err, check.IsNil)
	c.Assert(stats["total"], check.Equals, 0)
	_, err = GetReport(r.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeleteReport(r.Id, b), check.IsNil)

	got, err := GetReport(r.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.UserId, check.Equals, a.UserId)
}

func (s *ModelsSuite) TestReportSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	r := postScopedReport(c, x)

	rs, err := GetReports(y)
	c.Assert(err, check.IsNil)
	c.Assert(rs, check.HasLen, 1)
	_, err = GetReport(r.Id, y)
	c.Assert(err, check.IsNil)
	c.Assert(DeleteReport(r.Id, y), check.IsNil)
	_, err = GetReport(r.Id, x)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
}
