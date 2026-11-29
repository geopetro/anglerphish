package models

import (
	"math"
	"sort"
	"time"

	"github.com/jinzhu/gorm"
	"gopkg.in/check.v1"
)

// campaignSendMinutes returns the scheduled send time of every result in a
// campaign, expressed as whole minutes after launch.
func campaignSendMinutes(c *check.C, cid int64, launch time.Time) []int {
	var results []Result
	c.Assert(db.Where("campaign_id = ?", cid).Find(&results).Error, check.Equals, nil)
	mins := make([]int, 0, len(results))
	for _, r := range results {
		mins = append(mins, int(math.Round(r.SendDate.Sub(launch).Minutes())))
	}
	return mins
}

// buildTwoCampaignSet creates a campaign set containing two campaigns, where
// test1@example.com appears in BOTH and clicks in both. That overlap is what
// distinguishes Stats (counts twice) from UniqueStats (counts once).
func (s *ModelsSuite) buildTwoCampaignSet(c *check.C) CampaignSet {
	first := s.createCampaignDependencies(c)
	first.Name = "First Campaign"
	second := s.createCampaignDependencies(c)
	second.Name = "Second Campaign"

	cs := CampaignSet{Name: "Test Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.Campaigns = []Campaign{first, second}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)

	for _, campaign := range cs.Campaigns {
		c.Assert(AddEvent(&Event{Email: "test1@example.com", Message: EventSent}, campaign.Id), check.Equals, nil)
		c.Assert(AddEvent(&Event{Email: "test1@example.com", Message: EventClicked}, campaign.Id), check.Equals, nil)
	}
	// test2 only exists in the first campaign.
	c.Assert(AddEvent(&Event{Email: "test2@example.com", Message: EventSent}, cs.Campaigns[0].Id), check.Equals, nil)

	return cs
}

// TestCampaignSetSharedScheduleStaggersAcrossSet verifies that when a set uses
// a shared send window, recipients across ALL campaigns are staggered as a
// single stream. Previously each campaign spread its own recipients over the
// whole window independently, so the campaigns synchronized and fired in
// bursts (multiple emails per minute) instead of an even drip.
//
// Two 4-recipient campaigns sharing an 8-minute window must produce 8 sends on
// 8 distinct minute offsets. The buggy per-campaign behavior collapses them
// onto 4 minutes (two sends each).
func (s *ModelsSuite) TestCampaignSetSharedScheduleStaggersAcrossSet(c *check.C) {
	first := s.createCampaignDependencies(c)
	first.Name = "First Campaign"
	second := s.createCampaignDependencies(c)
	second.Name = "Second Campaign"

	launch := time.Now().UTC().Add(time.Hour)
	sendBy := launch.Add(8 * time.Minute)

	cs := CampaignSet{Name: "Staggered Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.LaunchDate = launch
	cs.SendByDate = &sendBy
	cs.UseSharedSchedule = true
	cs.Campaigns = []Campaign{first, second}

	// Validate propagates the shared schedule onto each campaign, mirroring the
	// real launch path (LaunchDraftCampaignSet).
	c.Assert(cs.Validate(), check.Equals, nil)
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)

	minutes := map[int]int{}
	totalLogs := 0
	for _, campaign := range cs.Campaigns {
		ms, err := GetMailLogsByCampaign(campaign.Id)
		c.Assert(err, check.Equals, nil)
		for _, m := range ms {
			offset := int(math.Round(m.SendDate.Sub(cs.Campaigns[0].LaunchDate).Minutes()))
			minutes[offset]++
			totalLogs++
		}
	}

	c.Assert(totalLogs, check.Equals, 8)
	// No minute may hold more than one send across the whole set.
	for offset, count := range minutes {
		c.Assert(count, check.Equals, 1, check.Commentf("minute offset %d held %d sends", offset, count))
	}
	// The 8 sends fill 8 distinct minutes.
	c.Assert(len(minutes), check.Equals, 8)
}

// TestCampaignSetSequentialSendOrderFillsBlocks verifies that the default
// (sequential) send order schedules one campaign's recipients fully before the
// next campaign's, across the shared window.
func (s *ModelsSuite) TestCampaignSetSequentialSendOrderFillsBlocks(c *check.C) {
	first := s.createCampaignDependencies(c)
	first.Name = "First Campaign"
	second := s.createCampaignDependencies(c)
	second.Name = "Second Campaign"

	launch := time.Now().UTC().Add(time.Hour)
	sendBy := launch.Add(8 * time.Minute)

	cs := CampaignSet{Name: "Sequential Set", UserId: 1, TeamId: s.scope().TeamId, SendOrder: SendOrderSequential}
	cs.LaunchDate = launch
	cs.SendByDate = &sendBy
	cs.UseSharedSchedule = true
	cs.Campaigns = []Campaign{first, second}

	c.Assert(cs.Validate(), check.Equals, nil)
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)

	firstMin := campaignSendMinutes(c, cs.Campaigns[0].Id, launch)
	secondMin := campaignSendMinutes(c, cs.Campaigns[1].Id, launch)
	sort.Ints(firstMin)
	sort.Ints(secondMin)

	// First campaign fills the first half of the window, second the latter.
	c.Assert(firstMin, check.DeepEquals, []int{0, 1, 2, 3})
	c.Assert(secondMin, check.DeepEquals, []int{4, 5, 6, 7})
}

// TestCampaignSetInterleavedSendOrderDeclusters verifies that interleaved send
// order weaves the campaigns together AND keeps a recipient who appears in both
// campaigns from being emailed in back-to-back slots. Both campaigns target the
// same four addresses, so every recipient is a cross-campaign overlap.
func (s *ModelsSuite) TestCampaignSetInterleavedSendOrderDeclusters(c *check.C) {
	first := s.createCampaignDependencies(c)
	first.Name = "First Campaign"
	second := s.createCampaignDependencies(c)
	second.Name = "Second Campaign"

	launch := time.Now().UTC().Add(time.Hour)
	sendBy := launch.Add(8 * time.Minute)

	cs := CampaignSet{Name: "Interleaved Set", UserId: 1, TeamId: s.scope().TeamId, SendOrder: SendOrderInterleaved}
	cs.LaunchDate = launch
	cs.SendByDate = &sendBy
	cs.UseSharedSchedule = true
	cs.Campaigns = []Campaign{first, second}

	c.Assert(cs.Validate(), check.Equals, nil)
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)

	byEmail := map[string][]int{}
	distinct := map[int]bool{}
	totalLogs := 0
	for _, campaign := range cs.Campaigns {
		var results []Result
		c.Assert(db.Where("campaign_id = ?", campaign.Id).Find(&results).Error, check.Equals, nil)
		for _, r := range results {
			m := int(math.Round(r.SendDate.Sub(launch).Minutes()))
			byEmail[r.Email] = append(byEmail[r.Email], m)
			distinct[m] = true
			totalLogs++
		}
	}

	// 8 sends on 8 distinct minutes: the set is woven into one even stream.
	c.Assert(totalLogs, check.Equals, 8)
	c.Assert(len(distinct), check.Equals, 8)

	// Each address appears in both campaigns; its two sends must be at least
	// two minutes apart (minGap = number of campaigns) so the recipient is not
	// hit twice in a row.
	c.Assert(len(byEmail), check.Equals, 4)
	for email, mins := range byEmail {
		c.Assert(len(mins), check.Equals, 2, check.Commentf("address %s", email))
		sort.Ints(mins)
		c.Assert(mins[1]-mins[0] >= 2, check.Equals, true, check.Commentf("address %s sent at minutes %v", email, mins))
	}
}

func (s *ModelsSuite) TestGetCampaignSetSummaryTotalsDoubleCountOverlap(c *check.C) {
	cs := s.buildTwoCampaignSet(c)

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(summary.CampaignCount, check.Equals, 2)

	// test1 sent+clicked in both campaigns, test2 sent in one.
	c.Assert(summary.Stats.EmailsSent, check.Equals, int64(3))
	c.Assert(summary.Stats.ClickedLink, check.Equals, int64(2))
	// Each campaign has 4 targets (test1..test4), so Stats.Total sums to 8
	// rather than deduping like UniqueStats.Total does.
	c.Assert(summary.Stats.Total, check.Equals, int64(8))
}

func (s *ModelsSuite) TestGetCampaignSetSummaryCountsAttachmentOpened(c *check.C) {
	cs := s.buildTwoCampaignSet(c)
	// test1 opens a tracked attachment in BOTH campaigns.
	for _, campaign := range cs.Campaigns {
		c.Assert(AddEvent(&Event{Email: "test1@example.com", Message: EventAttachmentOpened}, campaign.Id), check.Equals, nil)
	}

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	// Totals double-count across the two campaigns.
	c.Assert(summary.Stats.OpenedAttachment, check.Equals, int64(2))
	// Unique dedups test1 to a single contact.
	c.Assert(summary.UniqueStats.OpenedAttachment, check.Equals, int64(1))
}

func (s *ModelsSuite) TestGetCampaignSetSummaryCountsMacroExecuted(c *check.C) {
	cs := s.buildTwoCampaignSet(c)
	// test1 runs the macro in BOTH campaigns.
	for _, campaign := range cs.Campaigns {
		c.Assert(AddEvent(&Event{Email: "test1@example.com", Message: EventMacroExecuted}, campaign.Id), check.Equals, nil)
	}

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	c.Assert(summary.Stats.MacroExecuted, check.Equals, int64(2))
	c.Assert(summary.UniqueStats.MacroExecuted, check.Equals, int64(1))
}

func (s *ModelsSuite) TestGetCampaignSetSummaryUniqueDedupsOverlap(c *check.C) {
	cs := s.buildTwoCampaignSet(c)

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	// test1 counts once despite appearing in both campaigns.
	c.Assert(summary.UniqueStats.EmailsSent, check.Equals, int64(2))
	c.Assert(summary.UniqueStats.ClickedLink, check.Equals, int64(1))
	// Opened is backfilled from clicked.
	c.Assert(summary.UniqueStats.OpenedEmail, check.Equals, int64(1))
	// Four distinct contacts across both campaigns: test1..test4. Blank-email
	// system events (e.g. "Campaign Created") must not inflate this count.
	c.Assert(summary.UniqueStats.Total, check.Equals, int64(4))
}

// TestGetCampaignSetSummaryIgnoresBlankEmailSystemEvents pins the bug where a
// blank-email system event (e.g. "Campaign Created", which every campaign
// emits automatically) was merged into the unique-recipient keyspace as a
// phantom "" recipient, inflating UniqueStats.Total by one. This test adds an
// explicit extra blank-email event on top of the four real recipients and
// asserts it does not change UniqueStats.Total.
func (s *ModelsSuite) TestGetCampaignSetSummaryIgnoresBlankEmailSystemEvents(c *check.C) {
	cs := s.buildTwoCampaignSet(c)

	// Simulate additional system events that carry a blank email, as seen in
	// production ("Campaign Created", "Failed Emails Re-queued", "Failed SMS
	// Re-queued").
	c.Assert(AddEvent(&Event{Message: "Campaign Created"}, cs.Campaigns[0].Id), check.Equals, nil)
	c.Assert(AddEvent(&Event{Message: "Failed Emails Re-queued"}, cs.Campaigns[1].Id), check.Equals, nil)

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)

	// Still only four distinct contacts: test1..test4. A blank-email system
	// event must not be counted as a unique contact.
	c.Assert(summary.UniqueStats.Total, check.Equals, int64(4))
}

func (s *ModelsSuite) TestGetCampaignSetSummaryTypeIsPopulated(c *check.C) {
	cs := s.buildTwoCampaignSet(c)

	summary, err := GetCampaignSetSummary(cs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(len(summary.Campaigns), check.Equals, 2)
	// The frontend branches on this to pick email vs SMS stat badges.
	c.Assert(summary.Campaigns[0].Type, check.Equals, "email")
}

func (s *ModelsSuite) TestGetCampaignSetSummaryRejectsOtherTeam(c *check.C) {
	cs := s.buildTwoCampaignSet(c)

	_, err := GetCampaignSetSummary(cs.Id, s.newTeamScope(c, "B"))
	c.Assert(err, check.NotNil)
}

func (s *ModelsSuite) TestGetCampaignSetSummaryMissingSet(c *check.C) {
	_, err := GetCampaignSetSummary(999999, s.scope())
	c.Assert(err, check.NotNil)
}

func (s *ModelsSuite) TestPostCampaignSetUsesTemplateIdWithDuplicateNames(c *check.C) {
	first := s.createCampaignDependencies(c)
	second := s.createCampaignDependencies(c)
	c.Assert(first.Template.Name, check.Equals, second.Template.Name)

	cs := CampaignSet{Name: "Duplicate Names Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.Campaigns = []Campaign{second}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)
	c.Assert(cs.Campaigns[0].TemplateId, check.Equals, second.Template.Id)
	c.Assert(cs.Campaigns[0].Groups[0].Id, check.Equals, second.Groups[0].Id)
}

func (s *ModelsSuite) TestPostCampaignSetTemplateByUniqueName(c *check.C) {
	campaign := s.createCampaignDependencies(c)
	want := campaign.Template.Id
	campaign.Template = Template{Name: campaign.Template.Name}

	cs := CampaignSet{Name: "Name Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.Campaigns = []Campaign{campaign}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)
	c.Assert(cs.Campaigns[0].TemplateId, check.Equals, want)
}

func (s *ModelsSuite) TestPostCampaignSetAmbiguousTemplateNameRefused(c *check.C) {
	s.createCampaignDependencies(c)
	campaign := s.createCampaignDependencies(c)
	campaign.Template = Template{Name: campaign.Template.Name}

	cs := CampaignSet{Name: "Ambiguous Set", UserId: 1, TeamId: s.scope().TeamId}
	cs.Campaigns = []Campaign{campaign}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestLaunchDraftCampaignSetUsesTemplateIdWithDuplicateNames(c *check.C) {
	s.createCampaignDependencies(c)
	second := s.createCampaignDependencies(c)

	dcs := DraftCampaignSet{Name: "Duplicate Names Draft"}
	dcs.DraftCampaigns = []DraftCampaign{{
		Name:     "Draft Campaign",
		Type:     "email",
		URL:      "http://example.com",
		Template: Template{Id: second.Template.Id},
		Page:     Page{Id: second.Page.Id},
		SMTP:     SMTP{Id: second.SMTP.Id},
		Groups:   []Group{{Id: second.Groups[0].Id}},
	}}
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)

	cs, err := LaunchDraftCampaignSet(dcs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(cs.Campaigns[0].TemplateId, check.Equals, second.Template.Id)
	c.Assert(cs.Campaigns[0].Groups[0].Id, check.Equals, second.Groups[0].Id)
}

func (s *ModelsSuite) draftWithGroups(dep Campaign, groups []Group) DraftCampaignSet {
	dcs := DraftCampaignSet{Name: "Draft Groups"}
	dcs.DraftCampaigns = []DraftCampaign{{
		Name:     "Draft Campaign",
		Type:     "email",
		URL:      "http://example.com",
		Template: Template{Id: dep.Template.Id},
		Page:     Page{Id: dep.Page.Id},
		SMTP:     SMTP{Id: dep.SMTP.Id},
		Groups:   groups,
	}}
	return dcs
}

func (s *ModelsSuite) TestPostDraftCampaignSetGroupByUniqueName(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Name: dep.Groups[0].Name}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	gs, err := GetGroupsByDraftCampaignId(dcs.DraftCampaigns[0].Id)
	c.Assert(err, check.Equals, nil)
	c.Assert(gs, check.HasLen, 1)
	c.Assert(gs[0].Id, check.Equals, dep.Groups[0].Id)
}

func (s *ModelsSuite) TestPostDraftCampaignSetAmbiguousGroupNameRefused(c *check.C) {
	s.createCampaignDependencies(c)
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Name: dep.Groups[0].Name}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestPostDraftCampaignSetOtherTeamsGroupRefused(c *check.C) {
	dep := s.createCampaignDependencies(c)
	b := s.newTeamScope(c, "B")
	other := Group{Name: "Other Team Group", UserId: b.UserId, TeamId: b.TeamId}
	other.Targets = []Target{{BaseRecipient: BaseRecipient{Email: "x@example.com"}}}
	c.Assert(PostGroup(&other), check.Equals, nil)
	dcs := s.draftWithGroups(dep, []Group{{Id: other.Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, ErrGroupNotFound)
}

func (s *ModelsSuite) TestUpdateDraftCampaignSetAmbiguousGroupNameRefused(c *check.C) {
	dep := s.createCampaignDependencies(c)
	s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	dcs.DraftCampaigns[0].Groups = []Group{{Name: dep.Groups[0].Name}}
	c.Assert(UpdateDraftCampaignSet(&dcs, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestPostDraftCampaignSetTemplateByUniqueName(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	dcs.DraftCampaigns[0].Template = Template{Name: dep.Template.Name}
	dcs.Page = Page{Name: dep.Page.Name}
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	got, err := GetDraftCampaignSet(dcs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.DraftCampaigns[0].TemplateId, check.Equals, dep.Template.Id)
	c.Assert(got.PageId, check.Equals, dep.Page.Id)
}

func (s *ModelsSuite) TestPostDraftCampaignSetAmbiguousTemplateNameRefused(c *check.C) {
	s.createCampaignDependencies(c)
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	dcs.DraftCampaigns[0].Template = Template{Name: dep.Template.Name}
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, ErrAmbiguousName)
}

func (s *ModelsSuite) TestUpdateDraftCampaignSetTemplateByUniqueName(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	dcs.DraftCampaigns[0].Template = Template{Name: dep.Template.Name}
	c.Assert(UpdateDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	got, err := GetDraftCampaignSet(dcs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.DraftCampaigns[0].TemplateId, check.Equals, dep.Template.Id)
}

func (s *ModelsSuite) TestUpdateDraftCampaignSetOtherTeamRefused(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	c.Assert(UpdateDraftCampaignSet(&dcs, s.newTeamScope(c, "B")), check.Equals, ErrDraftCampaignSetNotFound)
	got, err := GetDraftCampaignSet(dcs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.DraftCampaigns, check.HasLen, 1)
}

func (s *ModelsSuite) TestDeleteDraftCampaignSetOtherTeamRefused(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	c.Assert(DeleteDraftCampaignSet(dcs.Id, s.newTeamScope(c, "B")), check.Equals, ErrDraftCampaignSetNotFound)
	got, err := GetDraftCampaignSet(dcs.Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.DraftCampaigns, check.HasLen, 1)
}

func (s *ModelsSuite) TestDeleteDraftCampaignSetRemovesGroupLinks(c *check.C) {
	dep := s.createCampaignDependencies(c)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, s.scope()), check.Equals, nil)
	var ids []int64
	c.Assert(db.Table("draft_campaigns").Where("draft_campaign_set_id = ?", dcs.Id).Pluck("id", &ids).Error, check.Equals, nil)
	c.Assert(ids, check.Not(check.HasLen), 0)
	c.Assert(DeleteDraftCampaignSet(dcs.Id, s.scope()), check.Equals, nil)
	var n int
	c.Assert(db.Table("draft_campaign_groups").Where("draft_campaign_id IN (?)", ids).Count(&n).Error, check.Equals, nil)
	c.Assert(n, check.Equals, 0)
}

func (s *ModelsSuite) postScopedCampaignSet(c *check.C, sc Scope) CampaignSet {
	cs := CampaignSet{Name: "Team Set"}
	cs.Campaigns = []Campaign{s.createScopedCampaignDependencies(c, sc)}
	c.Assert(PostCampaignSet(&cs, sc), check.IsNil)
	return cs
}

func (s *ModelsSuite) TestCampaignSetTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	cs := s.postScopedCampaignSet(c, a)

	css, err := GetCampaignSets(b)
	c.Assert(err, check.IsNil)
	c.Assert(css, check.HasLen, 0)
	sums, err := GetCampaignSetSummaries(b)
	c.Assert(err, check.IsNil)
	c.Assert(sums.Total, check.Equals, int64(0))
	_, err = GetCampaignSet(cs.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetCampaignSetSummary(cs.Id, b)
	c.Assert(err, check.NotNil)
	c.Assert(CompleteCampaignSet(cs.Id, b), check.Equals, gorm.ErrRecordNotFound)

	got, err := GetCampaignSet(cs.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Status, check.Not(check.Equals), CampaignComplete)
	c.Assert(got.Campaigns, check.HasLen, 1)
}

func (s *ModelsSuite) TestCampaignSetSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	cs := s.postScopedCampaignSet(c, x)

	css, err := GetCampaignSets(y)
	c.Assert(err, check.IsNil)
	c.Assert(css, check.HasLen, 1)
	got, err := GetCampaignSet(cs.Id, y)
	c.Assert(err, check.IsNil)
	c.Assert(got.UserId, check.Equals, x.UserId)
	c.Assert(CompleteCampaignSet(cs.Id, y), check.IsNil)

	again, err := GetCampaignSet(cs.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.Status, check.Equals, CampaignComplete)
}

func (s *ModelsSuite) postScopedDraft(c *check.C, sc Scope) DraftCampaignSet {
	dep := s.createScopedCampaignDependencies(c, sc)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	c.Assert(PostDraftCampaignSet(&dcs, sc), check.IsNil)
	return dcs
}

func (s *ModelsSuite) TestDraftCampaignSetTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	dcs := s.postScopedDraft(c, a)

	all, err := GetDraftCampaignSets(b)
	c.Assert(err, check.IsNil)
	c.Assert(all, check.HasLen, 0)
	_, err = GetDraftCampaignSet(dcs.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := dcs
	put.Name = "Taken"
	c.Assert(UpdateDraftCampaignSet(&put, b), check.Equals, ErrDraftCampaignSetNotFound)
	c.Assert(DeleteDraftCampaignSet(dcs.Id, b), check.Equals, ErrDraftCampaignSetNotFound)
	_, err = LaunchDraftCampaignSet(dcs.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	got, err := GetDraftCampaignSet(dcs.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Draft Groups")
	c.Assert(got.DraftCampaigns, check.HasLen, 1)
}

func (s *ModelsSuite) TestDraftCampaignSetSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	dcs := s.postScopedDraft(c, x)

	all, err := GetDraftCampaignSets(y)
	c.Assert(err, check.IsNil)
	c.Assert(all, check.HasLen, 1)
	got, err := GetDraftCampaignSet(dcs.Id, y)
	c.Assert(err, check.IsNil)
	dcs.Name = "Renamed by Y"
	c.Assert(UpdateDraftCampaignSet(&dcs, y), check.IsNil)

	again, err := GetDraftCampaignSet(got.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(again.Name, check.Equals, "Renamed by Y")
	c.Assert(again.UserId, check.Equals, x.UserId)
	c.Assert(again.DraftCampaigns, check.HasLen, 1)
	c.Assert(again.DraftCampaigns[0].UserId, check.Equals, x.UserId)
	c.Assert(again.DraftCampaigns[0].TeamId, check.Equals, x.TeamId)
}

func (s *ModelsSuite) TestCampaignSetPostIgnoresForeignIds(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := s.postScopedCampaignSet(c, a)

	cs := CampaignSet{Id: orig.Id, Name: "Taken"}
	camp := s.createScopedCampaignDependencies(c, b)
	camp.Id = orig.Campaigns[0].Id
	cs.Campaigns = []Campaign{camp}
	c.Assert(PostCampaignSet(&cs, b), check.IsNil)
	c.Assert(cs.Id, check.Not(check.Equals), orig.Id)
	c.Assert(cs.Campaigns[0].Id, check.Not(check.Equals), orig.Campaigns[0].Id)

	got, err := GetCampaignSet(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Team Set")
	c.Assert(got.Campaigns, check.HasLen, 1)
	gotCampaign, err := GetCampaign(orig.Campaigns[0].Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(gotCampaign.CampaignSetId, check.Equals, orig.Id)
	_, err = GetCampaignSet(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	css, err := GetCampaignSets(b)
	c.Assert(err, check.IsNil)
	c.Assert(css, check.HasLen, 1)
}

func (s *ModelsSuite) TestDraftCampaignSetPostIgnoresForeignIds(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := s.postScopedDraft(c, a)

	dep := s.createScopedCampaignDependencies(c, b)
	dcs := s.draftWithGroups(dep, []Group{{Id: dep.Groups[0].Id}})
	dcs.Id, dcs.Name = orig.Id, "Taken"
	dcs.DraftCampaigns[0].Id = orig.DraftCampaigns[0].Id
	c.Assert(PostDraftCampaignSet(&dcs, b), check.IsNil)
	c.Assert(dcs.Id, check.Not(check.Equals), orig.Id)
	c.Assert(dcs.DraftCampaigns[0].Id, check.Not(check.Equals), orig.DraftCampaigns[0].Id)

	got, err := GetDraftCampaignSet(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Draft Groups")
	c.Assert(got.DraftCampaigns, check.HasLen, 1)
	c.Assert(got.DraftCampaigns[0].Id, check.Equals, orig.DraftCampaigns[0].Id)
	_, err = GetDraftCampaignSet(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	// An update cannot move another set's draft campaign into this one either.
	mine, err := GetDraftCampaignSet(dcs.Id, b)
	c.Assert(err, check.IsNil)
	mine.DraftCampaigns[0].Id = orig.DraftCampaigns[0].Id
	c.Assert(UpdateDraftCampaignSet(&mine, b), check.IsNil)
	got, err = GetDraftCampaignSet(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.DraftCampaigns, check.HasLen, 1)
	c.Assert(got.DraftCampaigns[0].Id, check.Equals, orig.DraftCampaigns[0].Id)
}

func (s *ModelsSuite) TestLaunchedByDraftOtherMember(c *check.C) {
	x := s.newTeamScope(c, "LBX")
	y := s.newMemberScope(c, x.TeamId, "LBY")
	dcs := s.postScopedDraft(c, x)
	cs, err := LaunchDraftCampaignSet(dcs.Id, y)
	c.Assert(err, check.IsNil)
	c.Assert(cs.Campaigns, check.HasLen, 1)
	for _, camp := range cs.Campaigns {
		got, err := GetCampaign(camp.Id, y)
		c.Assert(err, check.IsNil)
		c.Assert(got.UserId, check.Equals, x.UserId)
		c.Assert(got.CreatedBy, check.Equals, x.UserId)
		c.Assert(got.LaunchedBy, check.Equals, y.UserId)
	}
}

// sharedRefSet builds a shared-settings set whose campaigns carry no page or
// sending profile of their own.
func (s *ModelsSuite) sharedRefSet(c *check.C) (CampaignSet, Campaign) {
	dep := s.createCampaignDependencies(c)
	bare := dep
	bare.Page = Page{}
	bare.SMTP = SMTP{}
	cs := CampaignSet{Name: "Shared Refs Set", UserId: 1, TeamId: s.scope().TeamId, UseSharedSettings: true}
	cs.Campaigns = []Campaign{bare}
	return cs, dep
}

func (s *ModelsSuite) TestCampaignSetSharedPageAndSMTPByID(c *check.C) {
	cs, dep := s.sharedRefSet(c)
	cs.Page = Page{Id: dep.Page.Id}
	cs.SMTP = SMTP{Id: dep.SMTP.Id}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)
	got, err := GetCampaign(cs.Campaigns[0].Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.PageId, check.Equals, dep.Page.Id)
	c.Assert(got.SMTPId, check.Equals, dep.SMTP.Id)
}

func (s *ModelsSuite) TestCampaignSetSharedPageAndSMTPByName(c *check.C) {
	cs, dep := s.sharedRefSet(c)
	cs.Page = Page{Name: dep.Page.Name}
	cs.SMTP = SMTP{Name: dep.SMTP.Name}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, nil)
	got, err := GetCampaign(cs.Campaigns[0].Id, s.scope())
	c.Assert(err, check.Equals, nil)
	c.Assert(got.PageId, check.Equals, dep.Page.Id)
	c.Assert(got.SMTPId, check.Equals, dep.SMTP.Id)
}

func (s *ModelsSuite) TestCampaignSetSharedPageAmbiguousNameRefused(c *check.C) {
	cs, dep := s.sharedRefSet(c)
	dup := Page{Name: "Dup Page", HTML: "<html>x</html>", UserId: 1, TeamId: s.scope().TeamId}
	c.Assert(PostPage(&dup), check.Equals, nil)
	s.legacyName(c, "pages", dep.Page.Id, "Dup Page")
	cs.Page = Page{Name: "Dup Page"}
	cs.SMTP = SMTP{Id: dep.SMTP.Id}
	c.Assert(PostCampaignSet(&cs, s.scope()), check.Equals, ErrAmbiguousName)
}
