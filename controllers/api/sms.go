package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/gophish/gophish/mailer"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/mux"
)

// SMSProfiles handles requests for the /api/sms/ endpoint
func (as *Server) SMSProfiles(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "GET":
		ss, err := models.GetSMSs(scopeFrom(r))
		if err != nil {
			log.Error(err)
		}
		JSONResponse(w, ss, http.StatusOK)
	//POST: Create a new SMS profile and return it as JSON
	case r.Method == "POST":
		s := models.SMS{}
		// Put the request into a page
		err := json.NewDecoder(r.Body).Decode(&s)
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Invalid request"}, http.StatusBadRequest)
			return
		}
		s.ModifiedDate = time.Now().UTC()
		s.TeamId = scopeFrom(r).TeamId
		s.UserId = scopeFrom(r).UserId
		err = models.PostSMS(&s)
		if err == models.ErrSMSNameInUse {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusConflict)
			return
		}
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, s, http.StatusCreated)
	}
}

// SMSProfile contains functions to handle the GET'ing, DELETE'ing, and PUT'ing
// of a SMS profile object
func (as *Server) SMSProfile(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 0, 64)
	s, err := models.GetSMS(id, scopeFrom(r))
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: "SMS profile not found"}, http.StatusNotFound)
		return
	}
	switch {
	case r.Method == "GET":
		JSONResponse(w, s, http.StatusOK)
	case r.Method == "DELETE":
		err = models.DeleteSMS(id, scopeFrom(r))
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Error deleting SMS profile"}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, models.Response{Success: true, Message: "SMS Profile Deleted Successfully"}, http.StatusOK)
	case r.Method == "PUT":
		s = models.SMS{}
		err = json.NewDecoder(r.Body).Decode(&s)
		if err != nil {
			log.Error(err)
		}
		if s.Id != id {
			JSONResponse(w, models.Response{Success: false, Message: "/:id and /:sms_id mismatch"}, http.StatusBadRequest)
			return
		}
		if err := s.FillStoredSecrets(scopeFrom(r)); err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Error loading SMS profile"}, http.StatusInternalServerError)
			return
		}
		err = s.Validate()
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		s.ModifiedDate = time.Now().UTC()
		s.TeamId = scopeFrom(r).TeamId
		s.UserId = scopeFrom(r).UserId
		err = models.PutSMS(&s)
		if err == models.ErrSMSNameInUse {
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusConflict)
			return
		}
		if err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Error updating SMS profile"}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, s, http.StatusOK)
	}
}

// SMSProfileBalance handles requests for the /api/sms/:id/balance endpoint
// It retrieves the current account balance from the SMS provider
func (as *Server) SMSProfileBalance(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 0, 64)
	s, err := models.GetSMS(id, scopeFrom(r))
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: "SMS profile not found"}, http.StatusNotFound)
		return
	}

	// Get balance from the provider
	balance, err := mailer.GetSMSBalance(s.Provider, s.ProviderConfig)
	if err != nil {
		log.Error(err)
		JSONResponse(w, models.Response{Success: false, Message: "Error fetching balance: " + err.Error()}, http.StatusInternalServerError)
		return
	}

	JSONResponse(w, balance, http.StatusOK)
}
