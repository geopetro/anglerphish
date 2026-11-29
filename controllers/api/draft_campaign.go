package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	log "github.com/gophish/gophish/logger"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/mux"
)

// DraftCampaignSets returns all draft campaign sets for the current user
func (as *Server) DraftCampaignSets(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "GET":
		dcs, err := models.GetDraftCampaignSets(scopeFrom(r))
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: "Error getting draft campaign sets"}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, dcs, http.StatusOK)
	case r.Method == "POST":
		dcs := models.DraftCampaignSet{}
		err := json.NewDecoder(r.Body).Decode(&dcs)
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: "Invalid JSON structure"}, http.StatusBadRequest)
			return
		}
		err = models.PostDraftCampaignSet(&dcs, scopeFrom(r))
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		JSONResponse(w, dcs, http.StatusCreated)
	}
}

// DraftCampaignSet returns a single draft campaign set by ID
func (as *Server) DraftCampaignSet(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 0, 64)
	scope := scopeFrom(r)

	switch {
	case r.Method == "GET":
		dcs, err := models.GetDraftCampaignSet(id, scope)
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: "Draft campaign set not found"}, http.StatusNotFound)
			return
		}
		JSONResponse(w, dcs, http.StatusOK)
	case r.Method == "PUT":
		dcs := models.DraftCampaignSet{}
		err := json.NewDecoder(r.Body).Decode(&dcs)
		if err != nil {
			log.Error(err)
			JSONResponse(w, models.Response{Success: false, Message: "Invalid JSON structure"}, http.StatusBadRequest)
			return
		}
		dcs.Id = id
		dcs.ModifiedDate = time.Now().UTC()
		err = models.UpdateDraftCampaignSet(&dcs, scope)
		if err != nil {
			log.Error(err)
			if err == models.ErrDraftCampaignSetNotFound {
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusNotFound)
				return
			}
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
			return
		}
		JSONResponse(w, dcs, http.StatusOK)
	case r.Method == "DELETE":
		err := models.DeleteDraftCampaignSet(id, scope)
		if err != nil {
			log.Error(err)
			if err == models.ErrDraftCampaignSetNotFound {
				JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusNotFound)
				return
			}
			JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
			return
		}
		JSONResponse(w, models.Response{Success: true, Message: "Draft campaign set deleted successfully!"}, http.StatusOK)
	}
}

// LaunchDraftCampaignSet launches a draft campaign set, converting it to a real campaign set
func (as *Server) LaunchDraftCampaignSet(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, _ := strconv.ParseInt(vars["id"], 0, 64)
	scope := scopeFrom(r)

	cs, err := models.LaunchDraftCampaignSet(id, scope)
	if err != nil {
		log.Error(err)
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
		return
	}

	// If any campaign in the set is scheduled to launch immediately, send it to the worker.
	// Otherwise, the worker will pick it up at the scheduled time
	if cs.Status == models.CampaignInProgress {
		for _, campaign := range cs.Campaigns {
			if campaign.Status == models.CampaignInProgress {
				log.Infof("Launching campaign %d immediately", campaign.Id)
				as.launchCampaign(campaign)
			}
		}
	}

	JSONResponse(w, cs, http.StatusOK)
}
