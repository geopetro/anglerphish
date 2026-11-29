package models

import (
	"fmt"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/jinzhu/gorm"
	"gopkg.in/check.v1"
)

func (s *ModelsSuite) TestPostPage(c *check.C) {
	html := `<html>
			<head></head>
			<body><form action="example.com">
				<input name="username"/>
				<input name="password" type="password"/>
			</form></body>
		  </html>`
	p := Page{
		Name:        "Test Page",
		HTML:        html,
		RedirectURL: "http://example.com",
	}
	// Check the capturing credentials and passwords
	p.CaptureCredentials = true
	p.CapturePasswords = true
	err := PostPage(&p)
	c.Assert(err, check.Equals, nil)
	c.Assert(p.RedirectURL, check.Equals, "http://example.com")
	d, err := goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	c.Assert(err, check.Equals, nil)
	forms := d.Find("form")
	forms.Each(func(i int, f *goquery.Selection) {
		// Check the action has been set
		a, _ := f.Attr("action")
		c.Assert(a, check.Equals, "")
		// Check the password still has a name
		_, ok := f.Find("input[type=\"password\"]").Attr("name")
		c.Assert(ok, check.Equals, true)
		// Check the username is still correct
		u, ok := f.Find("input").Attr("name")
		c.Assert(ok, check.Equals, true)
		c.Assert(u, check.Equals, "username")
	})

	// Check what happens when we don't capture passwords
	p.CapturePasswords = false
	p.HTML = html
	p.RedirectURL = ""
	err = PutPage(&p)
	c.Assert(err, check.Equals, nil)
	c.Assert(p.RedirectURL, check.Equals, "")
	d, err = goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	c.Assert(err, check.Equals, nil)
	forms = d.Find("form")
	forms.Each(func(i int, f *goquery.Selection) {
		// Check the action has been set
		a, _ := f.Attr("action")
		c.Assert(a, check.Equals, "")
		// Check the password name has been removed
		_, ok := f.Find("input[type=\"password\"]").Attr("name")
		c.Assert(ok, check.Equals, false)
		// Check the username is still correct
		u, ok := f.Find("input").Attr("name")
		c.Assert(ok, check.Equals, true)
		c.Assert(u, check.Equals, "username")
	})

	// Check when we don't capture credentials
	p.CaptureCredentials = false
	p.HTML = html
	err = PutPage(&p)
	c.Assert(err, check.Equals, nil)
	d, err = goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	c.Assert(err, check.Equals, nil)
	forms = d.Find("form")
	forms.Each(func(i int, f *goquery.Selection) {
		// Check the action has been set
		a, _ := f.Attr("action")
		c.Assert(a, check.Equals, "")
		// Check the password name has been removed
		_, ok := f.Find("input[type=\"password\"]").Attr("name")
		c.Assert(ok, check.Equals, false)
		// Check the username name has been removed
		_, ok = f.Find("input").Attr("name")
		c.Assert(ok, check.Equals, false)
	})

	// Finally, re-enable capturing passwords (ref: #1267)
	p.CaptureCredentials = true
	p.CapturePasswords = true
	err = PutPage(&p)
	c.Assert(err, check.Equals, nil)
	d, err = goquery.NewDocumentFromReader(strings.NewReader(p.HTML))
	c.Assert(err, check.Equals, nil)
	forms = d.Find("form")
	forms.Each(func(i int, f *goquery.Selection) {
		// Check the password still has a name
		_, ok := f.Find("input[type=\"password\"]").Attr("name")
		c.Assert(ok, check.Equals, true)
	})
}

func (s *ModelsSuite) TestPageValidation(c *check.C) {
	html := `<html>
			<head></head>
			<body>{{.BaseURL}}</body>
		  </html>`
	p := Page{
		HTML:        html,
		RedirectURL: "http://example.com",
	}
	// Validate that a name is required
	err := p.Validate()
	c.Assert(err, check.Equals, ErrPageNameNotSpecified)

	p.Name = "Test Page"

	// Validate that CaptureCredentials is automatically set if somehow the
	// user fails to set it, but does indicate that passwords should be
	// captured
	p.CapturePasswords = true
	c.Assert(p.CaptureCredentials, check.Equals, false)
	err = p.Validate()
	c.Assert(err, check.Equals, nil)
	c.Assert(p.CaptureCredentials, check.Equals, true)

	// Validate that if the HTML contains an invalid template tag, that we
	// catch it
	p.HTML = `<html>
		<head></head>
		<body>{{.INVALIDTAG}}</body>
	  </html>`
	err = p.Validate()
	c.Assert(err, check.NotNil)

	// Validate that if the RedirectURL contains an invalid template tag, that
	// we catch it
	p.HTML = "valid data"
	p.RedirectURL = "http://example.com/{{.INVALIDTAG}}"
	err = p.Validate()
	c.Assert(err, check.NotNil)
}

func postScopedPage(c *check.C, sc Scope, name, html string) Page {
	p := Page{Name: name, HTML: html, UserId: sc.UserId, TeamId: sc.TeamId}
	c.Assert(PostPage(&p), check.IsNil)
	return p
}

func (s *ModelsSuite) TestPageTeamIsolation(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	p := postScopedPage(c, a, "Login", "<html>a</html>")

	ps, err := GetPages(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 0)
	_, err = GetPage(p.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	_, err = GetPageByName("Login", b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)

	put := Page{Id: p.Id, Name: "Taken", HTML: "<html>b</html>", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PutPage(&put), check.Equals, gorm.ErrRecordNotFound)
	c.Assert(DeletePage(p.Id, b), check.IsNil)
	c.Assert(DeletePages([]int64{p.Id}, b), check.Equals, gorm.ErrRecordNotFound)

	got, err := GetPage(p.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Login")
	c.Assert(got.HTML, check.Equals, p.HTML)
}

func (s *ModelsSuite) TestPageSharedInTeam(c *check.C) {
	x := s.newTeamScope(c, "A")
	y := s.newMemberScope(c, x.TeamId, "Y")
	p := postScopedPage(c, x, "Login", "<html>x</html>")

	ps, err := GetPages(y)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
	got, err := GetPage(p.Id, y)
	c.Assert(err, check.IsNil)
	got.HTML = "<html>y</html>"
	got.TeamId, got.UserId = y.TeamId, y.UserId
	c.Assert(PutPage(&got), check.IsNil)

	again, err := GetPage(p.Id, x)
	c.Assert(err, check.IsNil)
	c.Assert(strings.Contains(again.HTML, "<body>y</body>"), check.Equals, true)
	c.Assert(again.UserId, check.Equals, x.UserId)
}

func (s *ModelsSuite) TestPagePostIgnoresForeignId(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	orig := postScopedPage(c, a, "Login", "<html>a</html>")

	p := Page{Id: orig.Id, Name: "Taken", HTML: "<html>b</html>", UserId: b.UserId, TeamId: b.TeamId}
	c.Assert(PostPage(&p), check.IsNil)
	c.Assert(p.Id, check.Not(check.Equals), orig.Id)

	got, err := GetPage(orig.Id, a)
	c.Assert(err, check.IsNil)
	c.Assert(got.Name, check.Equals, "Login")
	_, err = GetPage(orig.Id, b)
	c.Assert(err, check.Equals, gorm.ErrRecordNotFound)
	ps, err := GetPages(b)
	c.Assert(err, check.IsNil)
	c.Assert(ps, check.HasLen, 1)
}

func (s *ModelsSuite) TestPageNameUniqueInTeam(c *check.C) {
	a := s.newTeamScope(c, "A")
	b := s.newTeamScope(c, "B")
	postScopedPage(c, a, "Login", "<html>a</html>")
	dup := Page{Name: "Login", HTML: "x", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(PostPage(&dup), check.Equals, ErrPageNameInUse)
	postScopedPage(c, b, "Login", "<html>b</html>")

	other := postScopedPage(c, a, "Other", "<html>o</html>")
	other.Name = "Login"
	c.Assert(PutPage(&other), check.Equals, ErrPageNameInUse)

	legacy := Page{Name: "Login", HTML: "l", UserId: a.UserId, TeamId: a.TeamId}
	c.Assert(db.Create(&legacy).Error, check.IsNil)
	legacy.HTML = "changed"
	c.Assert(PutPage(&legacy), check.IsNil)
}

func (s *ModelsSuite) TestPageMFAMessageValidation(c *check.C) {
	p := Page{Name: "MFA Message Page", HTML: "<html></html>", TeamId: defaultScope().TeamId, EnableMFA: true}

	p.MFAMessage = "Your code is ready"
	c.Assert(PostPage(&p), check.Equals, ErrMFAMessageNoCode)
	c.Assert(ErrMFAMessageNoCode.Error(), check.Equals, "The SMS message must contain {{.Code}}")

	p.MFAMessage = "Code {{.Code}} " + strings.Repeat("x", 160)
	c.Assert(PostPage(&p), check.Equals, ErrMFAMessageTooLong)
	c.Assert(ErrMFAMessageTooLong.Error(), check.Equals, "The SMS message must fit in 160 characters")

	p.MFAMessage = ""
	c.Assert(PostPage(&p), check.Equals, nil)

	p.MFAMessage = "Code {{.Code}}" + strings.Repeat("x", 160)
	c.Assert(PutPage(&p), check.Equals, ErrMFAMessageTooLong)
	p.MFAMessage = "Your code is {{.Code}}"
	c.Assert(PutPage(&p), check.Equals, nil)

	p.EnableMFA = false
	p.MFAMessage = "no placeholder"
	c.Assert(PutPage(&p), check.Equals, nil)
}

func (s *ModelsSuite) TestPagePhoneInputName(c *check.C) {
	cases := map[string]string{
		`<form><input name="username"></form>`:            "",
		`<form><input name="Phone"></form>`:               "Phone",
		`<form><select name="PHONE"></select></form>`:     "PHONE",
		`<form><textarea name="phone"></textarea></form>`: "phone",
		`<form><input name="phone_number"></form>`:        "",
		`<p>Enter your phone</p><div name="phone"></div>`: "",
	}
	for html, want := range cases {
		p := Page{HTML: html}
		c.Assert(p.PhoneInputName(), check.Equals, want, check.Commentf("html: %s", html))
	}
}

func (s *ModelsSuite) TestReserveMFASendLocksPhoneAndCapsSends(c *check.C) {
	rid := "mfa-lock-rid"
	for i := 1; i <= MaxMFASMSPerRecipient; i++ {
		m, err := ReserveMFASend(rid, "+15550001111")
		c.Assert(err, check.Equals, nil)
		c.Assert(m.SendCount, check.Equals, i)
		_, err = SaveMFACode(rid, fmt.Sprintf("11111%d", i), "+15550001111")
		c.Assert(err, check.Equals, nil)
		if i == 1 {
			_, err = ReserveMFASend(rid, "+15550002222")
			c.Assert(err, check.Equals, ErrMFAPhoneLocked)
		}
	}
	_, err := ReserveMFASend(rid, "+15550001111")
	c.Assert(err, check.Equals, ErrMFASendLimitReached)

	latest, err := GetLatestMFACode(rid)
	c.Assert(err, check.Equals, nil)
	c.Assert(latest.Phone, check.Equals, "+15550001111")
	c.Assert(latest.SendCount, check.Equals, MaxMFASMSPerRecipient)
	ok, err := VerifyMFACode(rid, "111113")
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, true)
}

func (s *ModelsSuite) TestReserveMFASendKeepsPreviousCode(c *check.C) {
	rid := "mfa-keep-code-rid"
	_, err := ReserveMFASend(rid, "+15550001111")
	c.Assert(err, check.Equals, nil)
	_, err = SaveMFACode(rid, "123456", "+15550001111")
	c.Assert(err, check.Equals, nil)

	m, err := ReserveMFASend(rid, "+15550001111")
	c.Assert(err, check.Equals, nil)
	c.Assert(m.SendCount, check.Equals, 2)
	ok, err := VerifyMFACode(rid, "123456")
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, true)
}

func (s *ModelsSuite) TestReserveMFASendNormalizesLockedPhone(c *check.C) {
	rid := "mfa-normalize-rid"
	_, err := ReserveMFASend(rid, "+1 (555) 000-1111")
	c.Assert(err, check.Equals, nil)
	_, err = ReserveMFASend(rid, "15550001111")
	c.Assert(err, check.Equals, nil)
	_, err = ReserveMFASend(rid, "+1.555.000.1111")
	c.Assert(err, check.Equals, nil)
	_, err = ReserveMFASend(rid, "+1 555 000 1112")
	c.Assert(err, check.Equals, ErrMFAPhoneLocked)

	latest, err := GetLatestMFACode(rid)
	c.Assert(err, check.Equals, nil)
	c.Assert(latest.Phone, check.Equals, "+1 (555) 000-1111")
}

func (s *ModelsSuite) TestReserveMFASendConcurrentFirstSubmissions(c *check.C) {
	rid := "mfa-race-rid"
	var mu sync.Mutex
	var wg sync.WaitGroup
	sent := []string{}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(phone string) {
			defer wg.Done()
			for j := 0; j < 2; j++ {
				if _, err := ReserveMFASend(rid, phone); err == nil {
					mu.Lock()
					sent = append(sent, phone)
					mu.Unlock()
				}
			}
		}(fmt.Sprintf("+1555000%04d", i))
	}
	wg.Wait()

	var rows int
	c.Assert(db.Model(&MFACode{}).Where("r_id = ?", rid).Count(&rows).Error, check.Equals, nil)
	c.Assert(rows, check.Equals, 1)
	c.Assert(len(sent) > 0, check.Equals, true)
	c.Assert(len(sent) <= MaxMFASMSPerRecipient, check.Equals, true, check.Commentf("sends: %v", sent))
	for _, phone := range sent {
		c.Assert(phone, check.Equals, sent[0])
	}
}

func (s *ModelsSuite) TestMFACodesUniqueRId(c *check.C) {
	rid := "mfa-unique-rid"
	c.Assert(db.Create(&MFACode{RId: rid, Phone: "+15550001111"}).Error, check.Equals, nil)
	c.Assert(db.Create(&MFACode{RId: rid, Phone: "+15550002222"}).Error, check.NotNil)
}

func (s *ModelsSuite) TestSaveMFACodeKeepsLockAndCount(c *check.C) {
	rid := "mfa-save-rid"
	_, err := ReserveMFASend(rid, "+15550001111")
	c.Assert(err, check.Equals, nil)
	_, err = ReserveMFASend(rid, "+15550001111")
	c.Assert(err, check.Equals, nil)

	_, err = SaveMFACode(rid, "345678", "+15550009999")
	c.Assert(err, check.Equals, nil)

	latest, err := GetLatestMFACode(rid)
	c.Assert(err, check.Equals, nil)
	c.Assert(latest.Code, check.Equals, "345678")
	c.Assert(latest.Phone, check.Equals, "+15550001111")
	c.Assert(latest.SendCount, check.Equals, 2)
}

func (s *ModelsSuite) linkResult(c *check.C, rid string) {
	c.Assert(db.Save(&Result{RId: rid, Status: StatusSending}).Error, check.Equals, nil)
}

func (s *ModelsSuite) linkSent(c *check.C, rid string) int {
	r := Result{}
	c.Assert(db.Where("r_id = ?", rid).First(&r).Error, check.Equals, nil)
	return r.MFALinkSent
}

func (s *ModelsSuite) TestReserveLinkMFASendPerNumberCap(c *check.C) {
	s.linkResult(c, "link1")
	for i := 0; i < MaxMFASMSPerRecipient; i++ {
		c.Assert(ReserveLinkMFASend("link1", "15550000001", 50), check.Equals, nil)
	}
	c.Assert(ReserveLinkMFASend("link1", "15550000001", 50), check.Equals, ErrMFASendLimitReached)
	c.Assert(ReserveLinkMFASend("link1", "15550000002", 50), check.Equals, nil)
}

func (s *ModelsSuite) TestReserveLinkMFASendNormalizesNumber(c *check.C) {
	s.linkResult(c, "link1")
	c.Assert(ReserveLinkMFASend("link1", "+30 690 000 0001", 50), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "306900000001", 50), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "+306900000001", 50), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "306900000001", 50), check.Equals, ErrMFASendLimitReached)
}

func (s *ModelsSuite) TestReserveLinkMFASendBudget(c *check.C) {
	s.linkResult(c, "link1")
	c.Assert(ReserveLinkMFASend("link1", "15550000001", 2), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "15550000002", 2), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "15550000003", 2), check.Equals, ErrMFALinkBudgetReached)
	n := 0
	c.Assert(db.Model(&MFALinkCode{}).Where("r_id = ? AND phone = ?", "link1", "15550000003").Count(&n).Error, check.Equals, nil)
	c.Assert(n, check.Equals, 0)
	c.Assert(s.linkSent(c, "link1"), check.Equals, 2)
}

func (s *ModelsSuite) TestReserveLinkMFASendBudgetConcurrent(c *check.C) {
	s.linkResult(c, "link1")
	phones := []string{"1555000001", "1555000002", "1555000003", "1555000004", "1555000005",
		"1555000006", "1555000007", "1555000008", "1555000009", "1555000010"}
	errs := make([]error, len(phones))
	var wg sync.WaitGroup
	for i, p := range phones {
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			errs[i] = ReserveLinkMFASend("link1", p, 1)
		}(i, p)
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			c.Assert(err, check.Equals, ErrMFALinkBudgetReached)
		}
	}
	c.Assert(ok, check.Equals, 1)
	c.Assert(s.linkSent(c, "link1"), check.Equals, 1)
}

func (s *ModelsSuite) TestVerifyLinkMFACodeAnyVisitor(c *check.C) {
	s.linkResult(c, "link1")
	c.Assert(ReserveLinkMFASend("link1", "15550000001", 50), check.Equals, nil)
	c.Assert(ReserveLinkMFASend("link1", "15550000002", 50), check.Equals, nil)
	c.Assert(SaveLinkMFACode("link1", "15550000001", "111111"), check.Equals, nil)
	c.Assert(SaveLinkMFACode("link1", "+1 555 000 0002", "222222"), check.Equals, nil)
	ok, err := VerifyLinkMFACode("link1", "111111")
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, true)
	ok, err = VerifyLinkMFACode("link1", "222222")
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, true)
	ok, err = VerifyLinkMFACode("link1", "333333")
	c.Assert(err, check.Equals, nil)
	c.Assert(ok, check.Equals, false)

	c.Assert(MarkLinkMFACodeVerified("link1", "222222"), check.Equals, nil)
	a, b := MFALinkCode{}, MFALinkCode{}
	c.Assert(db.Where("r_id = ? AND phone = ?", "link1", "15550000001").First(&a).Error, check.Equals, nil)
	c.Assert(db.Where("r_id = ? AND phone = ?", "link1", "15550000002").First(&b).Error, check.Equals, nil)
	c.Assert(a.Verified, check.Equals, false)
	c.Assert(b.Verified, check.Equals, true)
}
