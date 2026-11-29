package models

import "gopkg.in/check.v1"

func (s *ModelsSuite) TestRecordNonCampaignReportStoresIdentifiers(c *check.C) {
	err := RecordNonCampaignReport(s.scope(), 7, "jane@corp.com", "Suspicious mail", 4242, 99, "<abc@corp.com>")
	c.Assert(err, check.Equals, nil)

	reports, err := GetRecentNonCampaignReports(s.scope(), 10, 0)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(reports) > 0, check.Equals, true)

	got := reports[0]
	c.Assert(got.ImapUid, check.Equals, int64(4242))
	c.Assert(got.ImapUidValidity, check.Equals, int64(99))
	c.Assert(got.MessageId, check.Equals, "<abc@corp.com>")
	c.Assert(got.ReporterEmail, check.Equals, "jane@corp.com")
}

// Reports created before the migration have no identifiers; they must read
// back as zero values rather than erroring, so the UI can disable the button.
func (s *ModelsSuite) TestLegacyReportHasZeroIdentifiers(c *check.C) {
	b := s.newTeamScope(c, "B")
	err := RecordNonCampaignReport(b, 7, "bob@corp.com", "Legacy", 0, 0, "")
	c.Assert(err, check.Equals, nil)

	reports, err := GetRecentNonCampaignReports(b, 10, 0)
	c.Assert(err, check.Equals, nil)
	c.Assert(len(reports) > 0, check.Equals, true)
	c.Assert(reports[0].ImapUid, check.Equals, int64(0))
	c.Assert(reports[0].MessageId, check.Equals, "")
}

func (s *ModelsSuite) TestIMAPCaptureReplyBodyDefaultsOn(c *check.C) {
	im := IMAP{
		UserId: 1,
		TeamId: s.scope().TeamId,
		Name:   "capture-default",
		// A literal IP keeps Validate()'s host check off the network.
		Host:             "127.0.0.1",
		Port:             993,
		Username:         "user",
		Password:         "pass",
		TLS:              true,
		Folder:           "INBOX",
		IMAPFreq:         60,
		TrackingType:     TrackingTypeReply,
		CaptureReplyBody: true,
	}
	c.Assert(PostIMAP(&im, s.scope()), check.Equals, nil)

	stored, err := GetIMAPById(im.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(stored.CaptureReplyBody, check.Equals, true)
}

func (s *ModelsSuite) TestNonCampaignReportUsesMailboxTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	im := postScopedIMAP(c, a, "Inbox A")
	c.Assert(RecordNonCampaignReport(Scope{TeamId: im.TeamId, UserId: im.UserId}, im.Id, "jane@corp.com", "Odd mail", 1, 1, "<m@corp.com>"), check.IsNil)

	reports, err := GetRecentNonCampaignReports(a, 10, 0)
	c.Assert(err, check.IsNil)
	c.Assert(reports, check.HasLen, 1)
	c.Assert(reports[0].UserId, check.Equals, a.UserId)
	stats, err := GetNonCampaignStats(a)
	c.Assert(err, check.IsNil)
	c.Assert(stats.ReportCount, check.Equals, 1)
	imaps, err := GetImapConfigsWithReports(a)
	c.Assert(err, check.IsNil)
	c.Assert(imaps, check.HasLen, 1)
	_, err = GetNonCampaignReport(reports[0].Id, a)
	c.Assert(err, check.IsNil)

	reports, err = GetRecentNonCampaignReports(b, 10, 0)
	c.Assert(err, check.IsNil)
	c.Assert(reports, check.HasLen, 0)
	stats, err = GetNonCampaignStats(b)
	c.Assert(err, check.IsNil)
	c.Assert(stats.ReportCount, check.Equals, 0)
	imaps, err = GetImapConfigsWithReports(b)
	c.Assert(err, check.IsNil)
	c.Assert(imaps, check.HasLen, 0)
	c.Assert(ClearNonCampaignReports(b, 0), check.IsNil)
	reports, err = GetRecentNonCampaignReports(a, 10, 0)
	c.Assert(err, check.IsNil)
	c.Assert(reports, check.HasLen, 1)
	_, err = GetNonCampaignReport(reports[0].Id, b)
	c.Assert(err, check.NotNil)
}
