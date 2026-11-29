package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	ctx "github.com/gophish/gophish/context"
	mid "github.com/gophish/gophish/middleware"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
)

// scopeFrom returns the team and user a request acts on behalf of.
func scopeFrom(r *http.Request) models.Scope {
	tid, _ := ctx.Get(r, "team_id").(int64)
	uid, _ := ctx.Get(r, "user_id").(int64)
	return models.Scope{TeamId: tid, UserId: uid}
}

// TeamsMine lists the teams the user can access and the active one.
func (as *Server) TeamsMine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
		return
	}
	u := ctx.Get(r, "user").(models.User)
	teams, err := models.AccessibleTeams(u)
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	activeId, _ := ctx.Get(r, "team_id").(int64)
	role, _ := ctx.Get(r, "team_role").(string)
	JSONResponse(w, map[string]interface{}{"teams": teams, "active_id": activeId, "role": role}, http.StatusOK)
}

// TeamActive stores the team the web UI session works in.
func (as *Server) TeamActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
		return
	}
	u := ctx.Get(r, "user").(models.User)
	req := struct {
		TeamId int64 `json:"team_id"`
	}{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusBadRequest)
		return
	}
	ok, err := models.CanAccessTeam(u, req.TeamId)
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	if !ok {
		JSONResponse(w, models.Response{Success: false, Message: mid.ErrTeamForbidden.Error()}, http.StatusForbidden)
		return
	}
	t, err := models.GetTeam(req.TeamId)
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	s, ok := ctx.Get(r, "session").(*sessions.Session)
	if !ok || s.Values["id"] != u.Id {
		JSONResponse(w, models.Response{Success: false, Message: "Switch teams from the web interface or send the X-Team-Id header"}, http.StatusBadRequest)
		return
	}
	s.Values["team_id"] = t.Id
	if err := s.Save(r, w); err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	JSONResponse(w, t, http.StatusOK)
}

// TeamActiveUsers maps user ids to usernames for the active team.
func (as *Server) TeamActiveUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
		return
	}
	activeId, _ := ctx.Get(r, "team_id").(int64)
	names, err := models.TeamUserNames(activeId)
	if err != nil {
		JSONResponse(w, models.Response{Success: false, Message: err.Error()}, http.StatusInternalServerError)
		return
	}
	JSONResponse(w, names, http.StatusOK)
}

func teamErrStatus(err error) int {
	switch err {
	case models.ErrTeamNotFound:
		return http.StatusNotFound
	case models.ErrTeamNameNotSpecified, models.ErrTeamNameTaken, models.ErrInvalidTeamRole,
		models.ErrTeamNotEmpty, models.ErrDefaultTeamDelete:
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func teamError(w http.ResponseWriter, err error) {
	JSONResponse(w, models.Response{Success: false, Message: err.Error()}, teamErrStatus(err))
}

// Teams lists teams and creates new ones.
func (as *Server) Teams(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		teams, err := models.GetTeams()
		if err != nil {
			teamError(w, err)
			return
		}
		JSONResponse(w, teams, http.StatusOK)
	case http.MethodPost:
		t := models.Team{}
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Invalid request"}, http.StatusBadRequest)
			return
		}
		if err := models.PostTeam(&t); err != nil {
			teamError(w, err)
			return
		}
		JSONResponse(w, t, http.StatusCreated)
	default:
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
	}
}

// TeamById reads, renames or deletes a team.
func (as *Server) TeamById(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(mux.Vars(r)["id"], 0, 64)
	switch r.Method {
	case http.MethodGet:
		t, err := models.GetTeam(id)
		if err != nil {
			teamError(w, err)
			return
		}
		ms, err := models.GetTeamMembers(id)
		if err != nil {
			teamError(w, err)
			return
		}
		JSONResponse(w, map[string]interface{}{"team": t, "members": ms}, http.StatusOK)
	case http.MethodPut:
		t := models.Team{}
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			JSONResponse(w, models.Response{Success: false, Message: "Invalid request"}, http.StatusBadRequest)
			return
		}
		t.Id = id
		if err := models.PutTeam(&t); err != nil {
			teamError(w, err)
			return
		}
		JSONResponse(w, t, http.StatusOK)
	case http.MethodDelete:
		if err := models.DeleteTeam(id); err != nil {
			teamError(w, err)
			return
		}
		JSONResponse(w, models.Response{Success: true, Message: "Team deleted successfully"}, http.StatusOK)
	default:
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
	}
}

// TeamMembers adds a member to a team or changes their role.
func (as *Server) TeamMembers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
		return
	}
	m := models.TeamMember{}
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		JSONResponse(w, models.Response{Success: false, Message: "Invalid request"}, http.StatusBadRequest)
		return
	}
	m.TeamId, _ = strconv.ParseInt(mux.Vars(r)["id"], 0, 64)
	if _, err := models.GetTeam(m.TeamId); err != nil {
		teamError(w, err)
		return
	}
	if _, err := models.GetUser(m.UserId); err != nil {
		JSONResponse(w, models.Response{Success: false, Message: "User not found"}, http.StatusNotFound)
		return
	}
	if err := models.PutTeamMember(&m); err != nil {
		teamError(w, err)
		return
	}
	JSONResponse(w, m, http.StatusOK)
}

// TeamMember removes a member from a team.
func (as *Server) TeamMember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		JSONResponse(w, models.Response{Success: false, Message: "Method not allowed"}, http.StatusMethodNotAllowed)
		return
	}
	vars := mux.Vars(r)
	tid, _ := strconv.ParseInt(vars["id"], 0, 64)
	uid, _ := strconv.ParseInt(vars["uid"], 0, 64)
	if _, err := models.GetTeam(tid); err != nil {
		teamError(w, err)
		return
	}
	if err := models.DeleteTeamMember(tid, uid); err != nil {
		teamError(w, err)
		return
	}
	JSONResponse(w, models.Response{Success: true, Message: "Member removed successfully"}, http.StatusOK)
}
