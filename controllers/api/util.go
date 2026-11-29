package api

import (
	"encoding/json"
	"net/http"
	"net/mail"

	log "github.com/gophish/gophish/logger"
	"github.com/gophish/gophish/models"
	"github.com/jinzhu/gorm"
	"github.com/sirupsen/logrus"
)

// SendTestEmail sends a test email using the template name
// and Target given.
func (as *Server) SendTestEmail(w http.ResponseWriter, r *http.Request) {
	scope := scopeFrom(r)
	s := &models.EmailRequest{
		ErrorChan: make(chan error),
		UserId:    scope.UserId,
		TeamId:    scope.TeamId,
	}
	if r.Method != "POST" {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusBadRequest)
		return
	}
	err := json.NewDecoder(r.Body).Decode(s)
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: "Error decoding JSON Request"}, http.StatusBadRequest)
		return
	}

	storeRequest := false

	if s.Template.Id == 0 && s.Template.Name != "" {
		id, err := models.ResolveRefID("templates", 0, s.Template.Name, scope, models.ErrTemplateNotFound)
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.Template.Id = id
	}
	// If a Template is not specified use a default
	if s.Template.Id == 0 {
		//default message body
		text := "It works!\n\nThis is an email letting you know that your gophish\nconfiguration was successful.\n" +
			"Here are the details:\n\nWho you sent from: {{.From}}\n\nWho you sent to: \n" +
			"{{if .FirstName}} First Name: {{.FirstName}}\n{{end}}" +
			"{{if .LastName}} Last Name: {{.LastName}}\n{{end}}" +
			"{{if .Position}} Position: {{.Position}}\n{{end}}" +
			"{{if .Custom}} Custom: {{.Custom}}\n{{end}}" +
			"\nNow go send some phish!"
		t := models.Template{
			Subject: "Default Email from Gophish",
			Text:    text,
		}
		s.Template = t
	} else {
		s.Template, err = models.GetTemplate(s.Template.Id, scope)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"template": s.Template.Id,
			}).Error("Template does not exist")
			JSONResponse(w, models.Response{Success: false, Message: models.ErrTemplateNotFound.Error()}, http.StatusBadRequest)
			return
		} else if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.TemplateId = s.Template.Id
		// We'll only save the test request to the database if there is a
		// user-specified template to use.
		storeRequest = true
	}

	if s.Page.Id == 0 && s.Page.Name != "" {
		id, err := models.ResolveRefID("pages", 0, s.Page.Name, scope, models.ErrPageNotFound)
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.Page.Id = id
	}
	if s.Page.Id != 0 {
		s.Page, err = models.GetPage(s.Page.Id, scope)
		if err == gorm.ErrRecordNotFound {
			log.WithFields(logrus.Fields{
				"page": s.Page.Id,
			}).Error("Page does not exist")
			JSONResponse(w, models.Response{Success: false, Message: models.ErrPageNotFound.Error()}, http.StatusBadRequest)
			return
		} else if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.PageId = s.Page.Id
	}

	// If a complete sending profile is provided use it
	if s.SMTP.IsDMI() {
		// Stored DMI credentials are never sent to the browser, so load them here.
		if err := s.SMTP.PrepareDMITest(scope); err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
	} else if err := s.SMTP.FillStoredPassword(scope); err != nil {
		log.Error(err)
		JSONResponse(w, models.Response{Success: false, Message: "Error loading sending profile"}, http.StatusInternalServerError)
		return
	} else if err := s.SMTP.Validate(); err != nil {
		// Otherwise get the SMTP requested by id, or by a unique name
		if s.SMTP.Id == 0 {
			id, rerr := models.ResolveRefID("smtp", 0, s.SMTP.Name, scope, models.ErrSMTPNotFound)
			if rerr == models.ErrAmbiguousName {
				JSONResponse(w, models.Response{Success: false, Message: rerr.Error()}, http.StatusBadRequest)
				return
			}
			if rerr != nil {
				log.Error(err)
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
				return
			}
			s.SMTP.Id = id
		}
		smtp, lookupErr := models.GetSMTP(s.SMTP.Id, scope)
		// If the Sending Profile doesn't exist, let's err on the side
		// of caution and assume that the validation failure was more important.
		if lookupErr != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.SMTP = smtp
	}

	_, err = mail.ParseAddress(s.Template.EnvelopeSender)
	if err != nil {
		_, err = mail.ParseAddress(s.SMTP.FromAddress)
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
			return
		} else {
			s.FromAddress = s.SMTP.FromAddress
		}
	} else {
		s.FromAddress = s.Template.EnvelopeSender
	}

	// Validate the given request
	if err = s.Validate(); err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
		return
	}

	// Store the request if this wasn't the default template
	if storeRequest {
		err = models.PostEmailRequest(s)
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
			return
		}
	}
	if as.worker == nil {
		JSONResponse(w, models.Response{Success: false, Message: errMailerDisabled.Error()}, http.StatusServiceUnavailable)
		return
	}
	// Send the test email
	err = as.worker.SendTestEmail(s)
	if err != nil {
		log.Error(err)
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	JSONResponse(w, models.Response{Success: true, Message: "Email Sent"}, http.StatusOK)
}

// SendTestSMS sends a test SMS using the template text
// and Target given.
func (as *Server) SendTestSMS(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "POST":
		scope := scopeFrom(r)
		s := &models.SMSRequest{
			ErrorChan: make(chan error),
			UserId:    scope.UserId,
			TeamId:    scope.TeamId,
		}
		err := json.NewDecoder(r.Body).Decode(s)
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Invalid request"}, http.StatusBadRequest)
			return
		}

		storeRequest := false

		if s.SMSTemplate.Id == 0 && s.SMSTemplate.Name != "" {
			id, err := models.ResolveRefID("sms_templates", 0, s.SMSTemplate.Name, scope, models.ErrSMSTemplateNotFound)
			if err != nil {
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
				return
			}
			s.SMSTemplate.Id = id
		}
		// If a SMS Template is not specified use a default
		if s.SMSTemplate.Id == 0 {
			// Default message text
			text := "This is a test SMS from {{.From}}.\n\n" +
				"Sent to: {{.Email}}\n" +
				"{{if .FirstName}}First Name: {{.FirstName}}\n{{end}}" +
				"{{if .LastName}}Last Name: {{.LastName}}\n{{end}}" +
				"{{if .Position}}Position: {{.Position}}\n{{end}}" +
				"{{if .Custom}}Custom: {{.Custom}}{{end}}"
			t := models.SMSTemplate{
				Name: "Default SMS Template",
				Text: text,
			}
			s.SMSTemplate = t
		} else {
			s.SMSTemplate, err = models.GetSMSTemplate(s.SMSTemplate.Id, scope)
			if err == gorm.ErrRecordNotFound {
				log.WithFields(logrus.Fields{
					"template": s.SMSTemplate.Id,
				}).Error("SMS Template does not exist")
				JSONResponse(w, models.Response{Success: false, Message: "SMS Template not found"}, http.StatusBadRequest)
				return
			} else if err != nil {
				log.Error(err)
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
				return
			}
			s.SMSTemplateId = s.SMSTemplate.Id
			// We'll only save the test request to the database if there is a
			// user-specified template to use.
			storeRequest = true
		}

		if err := s.SMS.FillStoredSecrets(scope); err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: "Error loading SMS profile"}, http.StatusInternalServerError)
			return
		}
		// If a complete SMS profile is provided use it
		if err := s.SMS.Validate(); err != nil {
			// Otherwise get the SMS profile requested by id, or by a unique name
			if s.SMS.Id == 0 {
				id, rerr := models.ResolveRefID("sms_profiles", 0, s.SMS.Name, scope, models.ErrSMSNotFound)
				if rerr == models.ErrAmbiguousName {
					JSONResponse(w, models.Response{Success: false, Message: rerr.Error()}, http.StatusBadRequest)
					return
				}
				if rerr != nil {
					log.Error(err)
					JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
					return
				}
				s.SMS.Id = id
			}
			sms, lookupErr := models.GetSMS(s.SMS.Id, scope)
			// If the SMS Profile doesn't exist, let's err on the side
			// of caution and assume that the validation failure was more important.
			if lookupErr != nil {
				log.Error(err)
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
				return
			}
			s.SMS = sms
			s.SMSId = sms.Id
		}

		// Validate the given request
		if err = s.Validate(); err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}

		// Store the request if this wasn't the default template
		if storeRequest {
			err = models.PostSMSRequest(s)
			if err != nil {
				log.Error(err)
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
				return
			}
		}

		if as.worker == nil {
			JSONResponse(w, models.Response{Success: false, Message: errMailerDisabled.Error()}, http.StatusServiceUnavailable)
			return
		}
		// Process the request
		err = as.worker.SendTestSMS(s)
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, models.Response{Success: true, Message: "SMS sent successfully!"}, http.StatusOK)
	}
}
