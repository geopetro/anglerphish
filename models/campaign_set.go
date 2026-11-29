package models

import (
	"errors"
	"math/rand"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/jinzhu/gorm"
	"github.com/sirupsen/logrus"
)

// CampaignSet is a struct representing a set of campaigns to be launched together
type CampaignSet struct {
	Id                int64      `json:"id"`
	UserId            int64      `json:"-"`
	TeamId            int64      `json:"-" gorm:"column:team_id"`
	Name              string     `json:"name" sql:"not null"`
	CreatedDate       time.Time  `json:"created_date"`
	LaunchDate        time.Time  `json:"launch_date"`
	SendByDate        *time.Time `json:"send_by_date"`
	CompletedDate     time.Time  `json:"completed_date"`
	Status            string     `json:"status"`
	URL               string     `json:"url"`
	URLParam          string     `json:"urlparam" sql:"column:urlparam"`
	QRSize            string     `json:"qrsize" sql:"column:qrsize"`
	HTTPAuth          bool       `json:"basicauth" sql:"column:basicauth"`
	UseSharedSettings bool       `json:"use_shared_settings" sql:"column:use_shared_settings"`
	UseSharedPage     bool       `json:"use_shared_page" sql:"column:use_shared_page"`
	UseSharedURL      bool       `json:"use_shared_url" sql:"column:use_shared_url"`
	UseSharedURLParam bool       `json:"use_shared_urlparam" sql:"column:use_shared_urlparam"`
	UseSharedQRSize   bool       `json:"use_shared_qrsize" sql:"column:use_shared_qrsize"`
	UseSharedHTTPAuth bool       `json:"use_shared_httpauth" sql:"column:use_shared_httpauth"`
	UseSharedSchedule bool       `json:"use_shared_schedule" sql:"column:use_shared_schedule"`
	SendOrder         string     `json:"send_order" sql:"column:send_order"`
	PageId            int64      `json:"-"`
	Page              Page       `json:"page"`
	SMTPId            int64      `json:"-"`
	SMTP              SMTP       `json:"smtp"`
	SMSId             int64      `json:"-"`
	SMS               SMS        `json:"sms,omitempty"`
	Campaigns         []Campaign `json:"campaigns,omitempty"`
}

// CampaignSetSummary is a struct representing the overview of a campaign set
type CampaignSetSummary struct {
	Id            int64             `json:"id"`
	Name          string            `json:"name"`
	CreatedDate   time.Time         `json:"created_date"`
	LaunchDate    time.Time         `json:"launch_date"`
	SendByDate    time.Time         `json:"send_by_date"`
	CompletedDate time.Time         `json:"completed_date"`
	Status        string            `json:"status"`
	CampaignCount int               `json:"campaign_count"`
	Campaigns     []CampaignSummary `json:"campaigns,omitempty"`
	// Stats sums the per-campaign figures. A recipient who appears in two
	// campaigns is counted twice, so this measures sends, not people.
	Stats CampaignStats `json:"stats"`
	// UniqueStats dedups by contact identifier across the whole set. Note that
	// the same human reached by email in one campaign and by phone in another
	// counts as two contacts.
	UniqueStats CampaignStats `json:"unique_stats"`
}

// CampaignSetSummaries is a struct representing the overview of campaign sets
type CampaignSetSummaries struct {
	Total        int64                `json:"total"`
	CampaignSets []CampaignSetSummary `json:"campaign_sets"`
}

// Campaign set send-order modes control how a shared send window staggers the
// recipients of the campaigns in the set.
const (
	// SendOrderSequential schedules one campaign's recipients fully before the
	// next campaign's, so a recipient listed in several campaigns receives
	// those emails spaced far apart across the window. This is the default.
	SendOrderSequential = "sequential"
	// SendOrderInterleaved weaves the campaigns together round-robin so they
	// all progress in parallel across the window.
	SendOrderInterleaved = "interleaved"
)

// ErrCampaignSetNameNotSpecified indicates there was no name given by the user
var ErrCampaignSetNameNotSpecified = errors.New("Campaign set name not specified")

// ErrNoCampaignsSpecified indicates there were no campaigns provided for the set
var ErrNoCampaignsSpecified = errors.New("No campaigns specified for the set")

// ErrInvalidCampaignSetSendByDate indicates that the user specified a send by date that occurs before the
// launch date
var ErrInvalidCampaignSetSendByDate = errors.New("The launch date must be before the \"send emails by\" date")

// Validate checks to make sure there are no invalid fields in a submitted campaign set
func (cs *CampaignSet) Validate() error {
	switch {
	case cs.Name == "":
		return ErrCampaignSetNameNotSpecified
	case len(cs.Campaigns) == 0:
		return ErrNoCampaignsSpecified
	case cs.SendByDate != nil && !cs.LaunchDate.IsZero() && cs.SendByDate.Before(cs.LaunchDate):
		return ErrInvalidCampaignSetSendByDate
	}

	// Validate each campaign in the set
	for i := range cs.Campaigns {
		// Apply shared schedule if enabled
		if cs.UseSharedSettings || cs.UseSharedSchedule {
			// Set campaign launch date to match the set
			cs.Campaigns[i].LaunchDate = cs.LaunchDate

			// Only set send by date if it's not nil - otherwise keep it empty
			if cs.SendByDate != nil {
				cs.Campaigns[i].SendByDate = *cs.SendByDate
			}
		}

		// Apply other shared settings based on individual flags or the global flag

		// If shared URL is enabled and set, use it for all campaigns
		if (cs.UseSharedSettings || cs.UseSharedURL) && cs.URL != "" {
			cs.Campaigns[i].URL = cs.URL
		}

		// If shared URL parameter is enabled, use it for all campaigns
		// If it's empty, set it to "rid" by default
		if cs.UseSharedSettings || cs.UseSharedURLParam {
			if cs.URLParam != "" {
				cs.Campaigns[i].URLParam = cs.URLParam
			} else {
				cs.Campaigns[i].URLParam = "rid"
				log.Infof("Applied default URL parameter 'rid' to campaign %s", cs.Campaigns[i].Name)
			}
		}

		// Final safety check - ensure no campaign has an empty URL parameter
		if cs.Campaigns[i].URLParam == "" {
			cs.Campaigns[i].URLParam = "rid"
			log.Infof("Applied default URL parameter 'rid' to campaign %s (safety check)", cs.Campaigns[i].Name)
		}

		// If shared QR size is enabled, use it for all campaigns
		// This allows empty QR size to be passed through to campaigns
		if cs.UseSharedSettings || cs.UseSharedQRSize {
			cs.Campaigns[i].QRSize = cs.QRSize
		}

		// If shared HTTP auth is enabled, use it for all campaigns
		if cs.UseSharedSettings || cs.UseSharedHTTPAuth {
			cs.Campaigns[i].HTTPAuth = cs.HTTPAuth
		}

		// If shared page is enabled and set, use it for all campaigns
		if (cs.UseSharedSettings || cs.UseSharedPage) && cs.PageId != 0 {
			cs.Campaigns[i].PageId = cs.PageId
			cs.Campaigns[i].Page = cs.Page
		}

		// If shared SMTP profile is set and campaign is email type, use it
		// Note: SMTP profile sharing is not controlled by granular settings yet
		if cs.UseSharedSettings && cs.SMTPId != 0 && (cs.Campaigns[i].Type == "" || cs.Campaigns[i].Type == "email") {
			cs.Campaigns[i].SMTPId = cs.SMTPId
			cs.Campaigns[i].SMTP = cs.SMTP
			// Ensure campaign type is set to email
			cs.Campaigns[i].Type = "email"
		}

		// If shared SMS profile is set and campaign is SMS type, use it
		// Note: SMS profile sharing is not controlled by granular settings yet
		if cs.UseSharedSettings && cs.SMSId != 0 && cs.Campaigns[i].Type == "sms" {
			cs.Campaigns[i].SMSId = cs.SMSId
			cs.Campaigns[i].SMS = cs.SMS
		}

		// Validate the campaign
		err := cs.Campaigns[i].Validate()
		if err != nil {
			return err
		}
	}

	return nil
}

// UpdateStatus changes the campaign set status appropriately
func (cs *CampaignSet) UpdateStatus(s string) error {
	return db.Table("campaign_sets").Where("id=?", cs.Id).Update("status", s).Error
}

// GetCampaignSets returns the campaign sets of the scope's team.
func GetCampaignSets(sc Scope) ([]CampaignSet, error) {
	css := []CampaignSet{}
	err := db.Where("team_id = ?", sc.TeamId).Find(&css).Error
	if err != nil {
		log.Error(err)
		return css, err
	}

	for i := range css {
		// Get the campaigns for this set
		err = db.Model(&css[i]).Related(&css[i].Campaigns).Error
		if err != nil {
			log.Error(err)
			return css, err
		}

	}

	return css, nil
}

// GetCampaignSet returns the campaign set with the given id in the scope's team.
func GetCampaignSet(id int64, sc Scope) (CampaignSet, error) {
	cs := CampaignSet{}
	err := db.Where("id = ?", id).Where("team_id = ?", sc.TeamId).Find(&cs).Error
	if err != nil {
		log.Errorf("%s: campaign set not found", err)
		return cs, err
	}

	// Get the campaigns for this set
	err = db.Model(&cs).Related(&cs.Campaigns).Error
	if err != nil {
		log.Error(err)
		return cs, err
	}

	// Load summary (id+name only) for each campaign's related entities
	for i := range cs.Campaigns {
		if err = cs.Campaigns[i].getCampaignSummary(); err != nil {
			log.Error(err)
		}
	}

	return cs, nil
}

// mergeRecipientStats unions src into dst, so that a recipient counts as having
// taken an action if they took it in any campaign in the set.
func mergeRecipientStats(dst map[string]recipientFlags, src map[string]recipientFlags) {
	for email, flags := range src {
		if dst[email] == nil {
			dst[email] = newRecipientFlags()
		}
		for action, done := range flags {
			if done {
				dst[email][action] = true
			}
		}
	}
}

// loadCampaignSetCampaigns fills in the campaigns, campaign count, and both stat
// rollups for a campaign set summary.
//
// The loop is intentionally serial. Per-campaign stat work is measured in
// microseconds at realistic set sizes, so concurrency would add race and
// error-handling risk for no measurable gain.
func loadCampaignSetCampaigns(css *CampaignSetSummary) error {
	var campaigns []CampaignSummary
	query := db.Table("campaigns").Where("campaign_set_id = ?", css.Id)
	query = query.Select("id, name, type, created_date, launch_date, send_by_date, completed_date, status")
	if err := query.Scan(&campaigns).Error; err != nil {
		log.Error(err)
		return err
	}

	totals := CampaignStats{}
	unique := make(map[string]recipientFlags)

	for j := range campaigns {
		recipientStats, total, err := buildRecipientStats(campaigns[j].Id)
		if err != nil {
			log.Error(err)
			return err
		}

		stats := collapseRecipientStats(recipientStats)
		stats.Total = total
		campaigns[j].Stats = stats

		totals.Total += stats.Total
		totals.EmailsSent += stats.EmailsSent
		totals.OpenedEmail += stats.OpenedEmail
		totals.OpenedAttachment += stats.OpenedAttachment
		totals.MacroExecuted += stats.MacroExecuted
		totals.ClickedLink += stats.ClickedLink
		totals.SubmittedData += stats.SubmittedData
		totals.Replied += stats.Replied
		totals.EmailReported += stats.EmailReported
		totals.Error += stats.Error

		mergeRecipientStats(unique, recipientStats)
	}

	uniqueStats := collapseRecipientStats(unique)
	uniqueStats.Total = int64(len(unique))

	css.CampaignCount = len(campaigns)
	css.Campaigns = campaigns
	css.Stats = totals
	css.UniqueStats = uniqueStats
	return nil
}

// GetCampaignSetSummary gets the summary object for a single campaign set owned
// by the given user.
//
// Ownership is scoped in the query rather than checked afterward, so another
// user's set is indistinguishable from one that does not exist.
func GetCampaignSetSummary(id int64, sc Scope) (CampaignSetSummary, error) {
	cs := CampaignSetSummary{}
	query := db.Table("campaign_sets").Where("id = ? AND team_id = ?", id, sc.TeamId)
	query = query.Select("id, name, created_date, launch_date, send_by_date, completed_date, status")
	if err := query.Scan(&cs).Error; err != nil {
		log.Error(err)
		return cs, err
	}
	// Scan does not report missing rows as an error, so check explicitly.
	if cs.Id == 0 {
		return cs, gorm.ErrRecordNotFound
	}
	if err := loadCampaignSetCampaigns(&cs); err != nil {
		return cs, err
	}
	return cs, nil
}

// GetCampaignSetSummaries gets the summary objects for all the campaign sets
// owned by the current user
func GetCampaignSetSummaries(sc Scope) (CampaignSetSummaries, error) {
	overview := CampaignSetSummaries{}
	css := []CampaignSetSummary{}

	// Get the basic campaign set information
	query := db.Table("campaign_sets").Where("team_id = ?", sc.TeamId)
	query = query.Select("id, name, created_date, launch_date, send_by_date, completed_date, status")
	err := query.Scan(&css).Error
	if err != nil {
		log.Error(err)
		return overview, err
	}

	for i := range css {
		if err := loadCampaignSetCampaigns(&css[i]); err != nil {
			return overview, err
		}
	}

	overview.Total = int64(len(css))
	overview.CampaignSets = css
	return overview, nil
}

// resolveSharedRefs resolves the set-level page and sending profiles by id or
// unique name and applies them to the campaigns, as Validate does for ids.
func resolveSharedRefs(cs *CampaignSet, sc Scope) error {
	given := func(id int64, name string) bool { return id != 0 || name != "" }
	if (cs.UseSharedSettings || cs.UseSharedPage) && (cs.PageId != 0 || given(cs.Page.Id, cs.Page.Name)) {
		id := cs.PageId
		if id == 0 {
			id = cs.Page.Id
		}
		id, err := ResolveRefID("pages", id, cs.Page.Name, sc, ErrPageNotFound)
		if err != nil {
			return err
		}
		cs.PageId = id
		cs.Page = Page{Id: id}
		for i := range cs.Campaigns {
			cs.Campaigns[i].PageId = id
			cs.Campaigns[i].Page = Page{Id: id}
		}
	}
	if cs.UseSharedSettings && (cs.SMTPId != 0 || given(cs.SMTP.Id, cs.SMTP.Name)) {
		id := cs.SMTPId
		if id == 0 {
			id = cs.SMTP.Id
		}
		id, err := ResolveRefID("smtp", id, cs.SMTP.Name, sc, ErrSMTPNotFound)
		if err != nil {
			return err
		}
		cs.SMTPId = id
		cs.SMTP = SMTP{Id: id}
		for i := range cs.Campaigns {
			if t := cs.Campaigns[i].Type; t == "" || t == "email" {
				cs.Campaigns[i].SMTPId = id
				cs.Campaigns[i].SMTP = SMTP{Id: id}
				cs.Campaigns[i].Type = "email"
			}
		}
	}
	if cs.UseSharedSettings && (cs.SMSId != 0 || given(cs.SMS.Id, cs.SMS.Name)) {
		id := cs.SMSId
		if id == 0 {
			id = cs.SMS.Id
		}
		id, err := ResolveRefID("sms_profiles", id, cs.SMS.Name, sc, ErrSMSNotFound)
		if err != nil {
			return err
		}
		cs.SMSId = id
		cs.SMS = SMS{Id: id}
		for i := range cs.Campaigns {
			if cs.Campaigns[i].Type == "sms" {
				cs.Campaigns[i].SMSId = id
				cs.Campaigns[i].SMS = SMS{Id: id}
			}
		}
	}
	return nil
}

// PostCampaignSet inserts a campaign set and all associated campaigns into the database.
func PostCampaignSet(cs *CampaignSet, sc Scope) error {
	var err error
	cs.Id = 0

	// Validate basic campaign set properties, but not the campaigns yet
	// since their groups haven't been loaded with targets
	if cs.Name == "" {
		return ErrCampaignSetNameNotSpecified
	}
	if len(cs.Campaigns) == 0 {
		return ErrNoCampaignsSpecified
	}
	if cs.SendByDate != nil && !cs.LaunchDate.IsZero() && cs.SendByDate.Before(cs.LaunchDate) {
		return ErrInvalidCampaignSetSendByDate
	}

	// Fill in the details
	cs.TeamId = sc.TeamId
	cs.UserId = sc.UserId
	cs.CreatedDate = time.Now().UTC()
	cs.CompletedDate = time.Time{}
	cs.Status = CampaignQueued
	if cs.LaunchDate.IsZero() {
		cs.LaunchDate = cs.CreatedDate
	} else {
		cs.LaunchDate = cs.LaunchDate.UTC()
	}
	if cs.SendByDate != nil {
		utcTime := cs.SendByDate.UTC()
		cs.SendByDate = &utcTime
	}
	if cs.LaunchDate.Before(cs.CreatedDate) || cs.LaunchDate.Equal(cs.CreatedDate) {
		cs.Status = CampaignInProgress
	}

	if err = resolveSharedRefs(cs, sc); err != nil {
		return err
	}

	// Start a transaction
	tx := db.Begin()

	// Insert the campaign set
	log.Infof("Saving campaign set with ID: %d, Name: %s", cs.Id, cs.Name)
	// Campaigns are saved below once their references resolve by id.
	err = tx.Set("gorm:save_associations", false).Save(cs).Error
	if err != nil {
		tx.Rollback()
		log.Errorf("Error saving campaign set: %v", err)
		return err
	}
	log.Infof("Campaign set saved successfully with ID: %d", cs.Id)

	// Create each campaign in the set.
	//
	// When the set uses a shared send window, schedule every recipient across
	// the whole set as a single staggered stream. Otherwise each campaign keeps
	// its own independent schedule.
	if cs.UseSharedSettings || cs.UseSharedSchedule {
		if err = postCampaignSetShared(cs, sc, tx); err != nil {
			return err
		}
	} else {
		for i := range cs.Campaigns {
			cs.Campaigns[i].CampaignSetId = cs.Id
			log.Infof("Creating campaign %d of %d: %s with campaign_set_id: %d", i+1, len(cs.Campaigns), cs.Campaigns[i].Name, cs.Id)

			if err = PostCampaignTx(&cs.Campaigns[i], sc, tx); err != nil {
				tx.Rollback()
				log.Errorf("Error creating campaign %s: %v", cs.Campaigns[i].Name, err)
				return err
			}
			log.Infof("Campaign %s created successfully with ID: %d", cs.Campaigns[i].Name, cs.Campaigns[i].Id)
		}
	}

	// Commit the transaction
	return tx.Commit().Error
}

// postCampaignSetShared creates every campaign in a set that shares one send
// window, scheduling all recipients as a single stream so the campaigns do not
// each independently spread their own recipients over the whole window (which
// would synchronize their sends into per-minute bursts). It rolls the
// transaction back on error.
func postCampaignSetShared(cs *CampaignSet, sc Scope, tx *gorm.DB) error {
	// First pass: resolve and save each campaign, collecting its ordered
	// recipients, so the set-wide total is known before any send date is
	// assigned.
	preparedTargets := make([][]Target, len(cs.Campaigns))
	total := 0
	for i := range cs.Campaigns {
		cs.Campaigns[i].CampaignSetId = cs.Id
		log.Infof("Creating campaign %d of %d: %s with campaign_set_id: %d", i+1, len(cs.Campaigns), cs.Campaigns[i].Name, cs.Id)

		targets, err := prepareCampaignTx(&cs.Campaigns[i], sc, tx)
		if err != nil {
			tx.Rollback()
			log.Errorf("Error creating campaign %s: %v", cs.Campaigns[i].Name, err)
			return err
		}
		preparedTargets[i] = targets
		total += len(targets)
	}

	// Assign every recipient a slot in the single set-wide stream according to
	// the set's send order, then write each campaign against those slots.
	slots := assignSetSendSlots(cs.SendOrder, preparedTargets)
	for i := range cs.Campaigns {
		c := &cs.Campaigns[i]
		campaignSlots := slots[i]
		err := writeCampaignRecipientsTx(c, tx, preparedTargets[i], func(localIdx int) time.Time {
			return c.generateSendDate(campaignSlots[localIdx], total)
		})
		if err != nil {
			tx.Rollback()
			log.Errorf("Error scheduling campaign %s: %v", c.Name, err)
			return err
		}
		log.Infof("Campaign %s created successfully with ID: %d", c.Name, c.Id)
	}
	return nil
}

// assignSetSendSlots maps each recipient of a shared-window set to a global
// slot in [0, total) that determines its send time. slots[i][j] is the slot for
// campaign i's j-th recipient.
//
// Sequential order (the default) fills one campaign's block before the next.
// Interleaved order weaves the campaigns together round-robin so they progress
// in parallel; where a recipient appears in more than one campaign, its sends
// are kept at least len(targets) slots apart where possible, so a person in
// several scenarios is not emailed several times in a row. The declustering is
// best-effort: it never leaves a slot empty.
func assignSetSendSlots(order string, targets [][]Target) [][]int {
	slots := make([][]int, len(targets))
	for i := range targets {
		slots[i] = make([]int, len(targets[i]))
	}

	if order != SendOrderInterleaved {
		slot := 0
		for i := range targets {
			for j := range targets[i] {
				slots[i][j] = slot
				slot++
			}
		}
		return slots
	}

	// Build the round-robin base order: one recipient from each campaign per
	// round, skipping campaigns that have already been exhausted.
	type ref struct{ i, j int }
	remaining := []ref{}
	for round := 0; ; round++ {
		progressed := false
		for i := range targets {
			if round < len(targets[i]) {
				remaining = append(remaining, ref{i, round})
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}

	// Greedily place recipients into slots, preferring one whose email has not
	// been sent within the last minGap slots. If none qualifies, place the next
	// in line anyway so the stream stays dense.
	minGap := len(targets)
	lastSlot := make(map[string]int)
	for slot := 0; len(remaining) > 0; slot++ {
		pick := 0
		for k := range remaining {
			email := targets[remaining[k].i][remaining[k].j].Email
			if last, ok := lastSlot[email]; !ok || slot-last >= minGap {
				pick = k
				break
			}
		}
		r := remaining[pick]
		slots[r.i][r.j] = slot
		lastSlot[targets[r.i][r.j].Email] = slot
		remaining = append(remaining[:pick], remaining[pick+1:]...)
	}

	return slots
}

// PostCampaignTx creates a campaign within a transaction.
// This is a modified version of PostCampaign that works within a transaction.
// Each campaign is scheduled over its own send window.
func PostCampaignTx(c *Campaign, sc Scope, tx *gorm.DB) error {
	targets, err := prepareCampaignTx(c, sc, tx)
	if err != nil {
		return err
	}
	total := len(targets)
	return writeCampaignRecipientsTx(c, tx, targets, func(localIdx int) time.Time {
		return c.generateSendDate(localIdx, total)
	})
}

// prepareCampaignTx resolves a campaign's dependencies (groups and their
// targets, landing page, template/SMTP or SMS profile), validates it, saves the
// campaign row and its "Campaign Created" event within the transaction, and
// returns the ordered, deduplicated list of recipients to be scheduled.
//
// It does not write any Result or log rows; writeCampaignRecipientsTx does that
// once the caller has decided how to stagger the sends. Splitting the two lets
// a campaign set schedule every campaign's recipients as a single stream.
func prepareCampaignTx(c *Campaign, sc Scope, tx *gorm.DB) ([]Target, error) {
	var err error
	c.Id = 0

	// Set the campaign type if not specified
	if c.Type == "" {
		c.Type = "email"
	}

	// Set the custom parameter provided for the URL
	if c.URLParam == "" {
		RecipientParameter = "rid" // Default to "rid" if empty
		log.Infof("Using default URL parameter 'rid' for campaign %s", c.Name)
	} else {
		RecipientParameter = c.URLParam
	}

	// Fill in the details
	c.TeamId = sc.TeamId
	if c.UserId == 0 {
		c.UserId = sc.UserId
	}
	c.LaunchedBy = sc.UserId
	c.CreatedDate = time.Now().UTC()
	c.CompletedDate = time.Time{}
	c.Status = CampaignQueued
	if c.LaunchDate.IsZero() {
		c.LaunchDate = c.CreatedDate
	} else {
		c.LaunchDate = c.LaunchDate.UTC()
	}
	if !c.SendByDate.IsZero() {
		c.SendByDate = c.SendByDate.UTC()
	}
	if c.LaunchDate.Before(c.CreatedDate) || c.LaunchDate.Equal(c.CreatedDate) {
		c.Status = CampaignInProgress
	}

	// Create a new slice to hold the resolved groups
	resolvedGroups := make([]Group, 0, len(c.Groups))

	for _, g := range c.Groups {
		if g.Id, err = resolveRefID(tx, "groups", g.Id, g.Name, sc, ErrGroupNotFound); err != nil {
			return nil, err
		}
		log.Infof("Looking up group: %d for team ID: %d", g.Id, sc.TeamId)

		var group Group
		err := tx.Where("id = ? AND team_id = ?", g.Id, sc.TeamId).First(&group).Error
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"group": g.Id,
			}).Error("Group does not exist")
			return nil, ErrGroupNotFound
		} else if err != nil {
			log.Error(err)
			return nil, err
		}

		log.Infof("Found group %s with ID: %d", group.Name, group.Id)

		// Get the targets for this group using the transaction
		// This is similar to GetTargets but uses the transaction
		var targets []Target
		err = tx.Table("targets").
			Select("targets.id, targets.email, targets.phone, targets.first_name, targets.last_name, targets.position, targets.custom").
			Joins("left join group_targets gt ON targets.id = gt.target_id").
			Where("gt.group_id=?", group.Id).
			Scan(&targets).Error
		if err != nil {
			log.Errorf("Error getting targets for group %s: %v", group.Name, err)
			return nil, err
		}

		log.Infof("Found %d targets for group %s", len(targets), group.Name)

		// Assign the targets to the group
		group.Targets = targets

		// Add the group to our resolved groups
		resolvedGroups = append(resolvedGroups, group)
	}

	// Replace the original groups with the resolved ones
	c.Groups = resolvedGroups

	// Now that we have loaded all the groups with their targets,
	// validate the campaign to ensure targets match the campaign type
	err = c.Validate()
	if err != nil {
		return nil, err
	}

	// Check to make sure the page exists
	if c.Page.Id, err = resolveRefID(tx, "pages", c.Page.Id, c.Page.Name, sc, ErrPageNotFound); err != nil {
		return nil, err
	}
	p := Page{}
	err = tx.Where("id = ? AND team_id = ?", c.Page.Id, sc.TeamId).First(&p).Error
	if err == gorm.ErrRecordNotFound {
		log.WithFields(logrus.Fields{
			"page": c.Page.Id,
		}).Error("Page does not exist")
		return nil, ErrPageNotFound
	} else if err != nil {
		log.Error(err)
		return nil, err
	}
	c.Page = p
	c.PageId = p.Id

	// Type-specific setup
	switch c.Type {
	case "sms":
		// Check to make sure the SMS template exists
		if c.SMSTemplate.Id, err = resolveRefID(tx, "sms_templates", c.SMSTemplate.Id, c.SMSTemplate.Name, sc, ErrSMSTemplateNotFound); err != nil {
			return nil, err
		}
		st := SMSTemplate{}
		err = tx.Where("id = ? AND team_id = ?", c.SMSTemplate.Id, sc.TeamId).First(&st).Error
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"sms_template": c.SMSTemplate.Id,
			}).Error("SMS template does not exist")
			return nil, ErrSMSTemplateNotFound
		} else if err != nil {
			log.Error(err)
			return nil, err
		}
		c.SMSTemplate = st
		c.SMSTemplateId = st.Id

		// Check to make sure the SMS sending profile exists
		if c.SMS.Id, err = resolveRefID(tx, "sms_profiles", c.SMS.Id, c.SMS.Name, sc, ErrSMSNotFound); err != nil {
			return nil, err
		}
		s := SMS{}
		err = tx.Where("id = ? AND team_id = ?", c.SMS.Id, sc.TeamId).First(&s).Error
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"sms": c.SMS.Id,
			}).Error("SMS sending profile does not exist")
			return nil, ErrSMSNotFound
		} else if err != nil {
			log.Error(err)
			return nil, err
		}
		c.SMS = s
		c.SMSId = s.Id
	default: // Default to email campaign setup
		// Check to make sure the template exists
		if c.Template.Id, err = resolveRefID(tx, "templates", c.Template.Id, c.Template.Name, sc, ErrTemplateNotFound); err != nil {
			return nil, err
		}
		t := Template{}
		err = tx.Where("id = ? AND team_id = ?", c.Template.Id, sc.TeamId).First(&t).Error
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"template": c.Template.Id,
			}).Error("Template does not exist")
			return nil, ErrTemplateNotFound
		} else if err != nil {
			log.Error(err)
			return nil, err
		}
		c.Template = t
		c.TemplateId = t.Id

		// Check to make sure the sending profile exists
		if c.SMTP.Id, err = resolveRefID(tx, "smtp", c.SMTP.Id, c.SMTP.Name, sc, ErrSMTPNotFound); err != nil {
			return nil, err
		}
		s := SMTP{}
		err = tx.Where("id = ? AND team_id = ?", c.SMTP.Id, sc.TeamId).First(&s).Error
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"smtp": c.SMTP.Id,
			}).Error("Sending profile does not exist")
			return nil, ErrSMTPNotFound
		} else if err != nil {
			log.Error(err)
			return nil, err
		}
		c.SMTP = s
		c.SMTPId = s.Id
	}

	// Insert into the DB
	err = tx.Save(c).Error
	if err != nil {
		log.Error(err)
		return nil, err
	}
	if err = saveCampaignGroups(tx, c.Id, c.Groups); err != nil {
		log.Error(err)
		return nil, err
	}

	// Create an event for the campaign
	e := Event{
		Message:    "Campaign Created",
		CampaignId: c.Id,
		Time:       time.Now().UTC(),
	}
	err = tx.Save(&e).Error
	if err != nil {
		log.Error(err)
		return nil, err
	}

	// Collect all the unique targets across the campaign's groups. We
	// deduplicate here so that the recipient index (and therefore the
	// send date) is only assigned once per unique recipient.
	resultMap := make(map[string]bool)
	targets := []Target{}
	for _, g := range c.Groups {
		for _, t := range g.Targets {
			// Remove duplicate results - we should only
			// send messages to unique addresses.
			if _, ok := resultMap[t.Email]; ok {
				continue
			}
			resultMap[t.Email] = true
			targets = append(targets, t)
		}
	}

	// If requested, randomize the order in which recipients are sent
	// messages, rather than the default order derived from the groups.
	if c.RandomizeSendOrder {
		rand.Shuffle(len(targets), func(i, j int) {
			targets[i], targets[j] = targets[j], targets[i]
		})
	}

	return targets, nil
}

// writeCampaignRecipientsTx writes the Result and MailLog/SMSLog rows for a
// campaign's recipients within the transaction. sendDate maps a recipient's
// index within targets to its scheduled send time, which lets a caller stagger
// a single campaign or a whole set as one stream.
func writeCampaignRecipientsTx(c *Campaign, tx *gorm.DB, targets []Target, sendDate func(localIdx int) time.Time) error {
	for recipientIndex, t := range targets {
		sd := sendDate(recipientIndex)
		r := &Result{
			BaseRecipient: BaseRecipient{
				Email:     t.Email,
				Phone:     t.Phone,
				Position:  t.Position,
				FirstName: t.FirstName,
				LastName:  t.LastName,
				Custom:    t.Custom,
			},
			Status:       StatusScheduled,
			CampaignId:   c.Id,
			UserId:       c.UserId,
			TeamId:       c.TeamId,
			SendDate:     sd,
			Reported:     false,
			ModifiedDate: c.CreatedDate,
			SMSTarget:    c.Type == "sms",
		}

		// For SMS campaigns, ensure the Phone field is set
		// since we're using the Email field to store the phone number
		if c.Type == "sms" && r.Phone == "" {
			r.Phone = r.Email
		}
		err := r.GenerateId(tx)
		if err != nil {
			log.Error(err)
			return err
		}
		processing := false
		if r.SendDate.Before(c.CreatedDate) || r.SendDate.Equal(c.CreatedDate) {
			r.Status = StatusSending
			processing = true
		}
		err = tx.Save(r).Error
		if err != nil {
			log.WithFields(logrus.Fields{
				"email": t.Email,
			}).Errorf("error creating result: %v", err)
			return err
		}
		c.Results = append(c.Results, *r)

		// Create the appropriate log entry based on campaign type
		if c.Type == "sms" {
			// Create SMS log entry
			s := &SMSLog{
				UserId:     c.UserId,
				TeamId:     c.TeamId,
				CampaignId: c.Id,
				RId:        r.RId,
				SendDate:   sd,
				Processing: processing,
			}
			err = tx.Save(s).Error
			if err != nil {
				log.WithFields(logrus.Fields{
					"phone": t.Email, // Phone number is stored in Email field
				}).Errorf("error creating smslog entry: %v", err)
				return err
			}
		} else {
			// Create mail log entry
			m := &MailLog{
				UserId:     c.UserId,
				TeamId:     c.TeamId,
				CampaignId: c.Id,
				RId:        r.RId,
				SendDate:   sd,
				Processing: processing,
			}
			err = tx.Save(m).Error
			if err != nil {
				log.WithFields(logrus.Fields{
					"email": t.Email,
				}).Errorf("error creating maillog entry: %v", err)
				return err
			}
		}
	}

	return nil
}

// DeleteCampaignSet deletes the specified campaign set and all its campaigns
func DeleteCampaignSet(id int64) error {
	log.WithFields(logrus.Fields{
		"campaign_set_id": id,
	}).Info("Deleting campaign set")

	// Start a transaction
	tx := db.Begin()

	// Get all campaigns in this set
	var campaigns []Campaign
	err := tx.Where("campaign_set_id = ?", id).Find(&campaigns).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		tx.Rollback()
		log.Error(err)
		return err
	}

	// Delete each campaign
	for _, campaign := range campaigns {
		// Delete all the campaign results
		err := tx.Where("campaign_id = ?", campaign.Id).Delete(&Result{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		err = tx.Where("campaign_id = ?", campaign.Id).Delete(&Event{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		err = tx.Where("campaign_id = ?", campaign.Id).Delete(&MailLog{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		err = tx.Where("campaign_id = ?", campaign.Id).Delete(&SMSLog{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}
	}

	// Delete all campaigns in this set
	err = tx.Where("campaign_set_id = ?", id).Delete(&Campaign{}).Error
	if err != nil {
		tx.Rollback()
		log.Error(err)
		return err
	}

	// Delete the campaign set
	err = tx.Delete(&CampaignSet{Id: id}).Error
	if err != nil {
		tx.Rollback()
		log.Error(err)
		return err
	}

	// Commit the transaction
	return tx.Commit().Error
}

// CompleteCampaignSet effectively "ends" a campaign set and all its campaigns.
func CompleteCampaignSet(id int64, sc Scope) error {
	log.WithFields(logrus.Fields{
		"campaign_set_id": id,
	}).Info("Marking campaign set as complete")

	// Get the campaign set
	cs, err := GetCampaignSet(id, sc)
	if err != nil {
		return err
	}

	// Don't overwrite original completed time
	if cs.Status == CampaignComplete {
		return nil
	}

	// Start a transaction
	tx := db.Begin()

	// Complete each campaign in the set
	for _, campaign := range cs.Campaigns {
		// Delete any maillogs still set to be sent out, preventing future emails
		err = tx.Where("campaign_id = ?", campaign.Id).Delete(&MailLog{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		// Delete any smslogs still set to be sent out, preventing future SMS messages
		err = tx.Where("campaign_id = ?", campaign.Id).Delete(&SMSLog{}).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}

		// Mark the campaign as complete
		campaign.CompletedDate = time.Now().UTC()
		campaign.Status = CampaignComplete
		err = tx.Model(&Campaign{}).Where("id = ? and team_id = ?", campaign.Id, sc.TeamId).
			Select([]string{"completed_date", "status"}).UpdateColumns(&campaign).Error
		if err != nil {
			tx.Rollback()
			log.Error(err)
			return err
		}
	}

	// Mark the campaign set as complete
	cs.CompletedDate = time.Now().UTC()
	cs.Status = CampaignComplete
	err = tx.Model(&CampaignSet{}).Where("id = ? and team_id = ?", id, sc.TeamId).
		Select([]string{"completed_date", "status"}).UpdateColumns(&cs).Error
	if err != nil {
		tx.Rollback()
		log.Error(err)
		return err
	}

	// Commit the transaction
	return tx.Commit().Error
}
