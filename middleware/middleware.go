package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	ctx "github.com/gophish/gophish/context"
	"github.com/gophish/gophish/models"
	"github.com/gorilla/csrf"
	"github.com/gorilla/sessions"
)

// CSRFExemptPrefixes are a list of routes that are exempt from CSRF protection
var CSRFExemptPrefixes = []string{
	"/api",
}

// CSRFExceptions is a middleware that prevents CSRF checks on routes listed in
// CSRFExemptPrefixes.
func CSRFExceptions(handler http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, prefix := range CSRFExemptPrefixes {
			if strings.HasPrefix(r.URL.Path, prefix) {
				r = csrf.UnsafeSkipCheck(r)
				break
			}
		}
		handler.ServeHTTP(w, r)
	}
}

// CSRFScheme marks non-HTTPS requests as plaintext, since gorilla/csrf otherwise assumes HTTPS.
func CSRFScheme(handler http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil && r.URL.Scheme != "https" {
			r = csrf.PlaintextHTTPRequest(r)
		}
		handler.ServeHTTP(w, r)
	}
}

// Use allows us to stack middleware to process the request
// Example taken from https://github.com/gorilla/mux/pull/36#issuecomment-25849172
func Use(handler http.HandlerFunc, mid ...func(http.Handler) http.HandlerFunc) http.HandlerFunc {
	for _, m := range mid {
		handler = m(handler)
	}
	return handler
}

// GetContext wraps each request in a function which fills in the context for a given request.
// This includes setting the User and Session keys and values as necessary for use in later functions.
func GetContext(handler http.Handler) http.HandlerFunc {
	// Set the context here
	return func(w http.ResponseWriter, r *http.Request) {
		// Parse the request form
		err := r.ParseForm()
		if err != nil {
			http.Error(w, "Error parsing request", http.StatusInternalServerError)
		}
		// Set the context appropriately here.
		// Set the session
		session, _ := Store.Get(r, "gophish")
		// Put the session in the context so that we can
		// reuse the values in different handlers
		r = ctx.Set(r, "session", session)
		if id, ok := session.Values["id"]; ok {
			u, err := models.GetUser(id.(int64))
			if err != nil {
				r = ctx.Set(r, "user", nil)
			} else {
				r = ctx.Set(r, "user", u)
			}
		} else {
			r = ctx.Set(r, "user", nil)
		}
		handler.ServeHTTP(w, r)
		// Remove context contents
		ctx.Clear(r)
	}
}

// RequireAPIKey ensures that a valid API key is set as a Bearer token
// in the Authorization header. Query parameter authentication has been
// disabled for security reasons (prevents API keys from appearing in logs).
func RequireAPIKey(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == "OPTIONS" {
			w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
			w.Header().Set("Access-Control-Max-Age", "1000")
			w.Header().Set("Access-Control-Allow-Headers", "Origin, X-Requested-With, Content-Type, Accept")
			return
		}
		// Only accept API key via Authorization header for security
		ak := ""
		tokens, ok := r.Header["Authorization"]
		if ok && len(tokens) >= 1 {
			ak = tokens[0]
			ak = strings.TrimPrefix(ak, "Bearer ")
		}
		if ak == "" {
			JSONError(w, http.StatusUnauthorized, "API Key must be provided in Authorization header (e.g., 'Authorization: Bearer YOUR_API_KEY')")
			return
		}
		u, err := models.GetUserByAPIKey(ak)
		if err != nil {
			JSONError(w, http.StatusUnauthorized, "Invalid API Key")
			return
		}
		r = ctx.Set(r, "user", u)
		r = ctx.Set(r, "user_id", u.Id)
		r = ctx.Set(r, "api_key", ak)
		handler.ServeHTTP(w, r)
	})
}

// RequireLogin checks to see if the user is currently logged in.
// If not, the function returns a 302 redirect to the login page.
func RequireLogin(handler http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := ctx.Get(r, "user"); u != nil {
			session := ctx.Get(r, "session")
			authMethod := ""
			if session != nil {
				if s, ok := session.(*sessions.Session); ok {
					if method, ok := s.Values["auth_method"].(string); ok {
						authMethod = method
					}
				}
			}
			// If a password change is required for the user, then redirect them
			// to the login page
			currentUser := u.(models.User)
			if currentUser.PasswordChangeRequired && authMethod != "oidc" && r.URL.Path != "/reset_password" {
				q := r.URL.Query()
				q.Set("next", r.URL.Path)
				http.Redirect(w, r, fmt.Sprintf("/reset_password?%s", q.Encode()), http.StatusTemporaryRedirect)
				return
			}
			if r.URL.Path != "/logout" && r.URL.Path != "/reset_password" {
				if _, _, err := ResolveTeam(r, currentUser); err == models.ErrNoTeam {
					renderNoTeam(w)
					return
				}
			}
			handler.ServeHTTP(w, r)
			return
		}
		q := r.URL.Query()
		q.Set("next", r.URL.Path)
		http.Redirect(w, r, fmt.Sprintf("/login?%s", q.Encode()), http.StatusTemporaryRedirect)
	}
}

// EnforceViewOnly is a global middleware that limits the ability to edit
// objects to accounts with the PermissionModifyObjects permission.
func EnforceViewOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// If the request is for any non-GET HTTP method, e.g. POST, PUT,
		// or DELETE, we need to ensure the user has the appropriate
		// permission.
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			user := ctx.Get(r, "user").(models.User)
			access, err := user.HasPermission(models.PermissionModifyObjects)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			if !access {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RequirePermission checks to see if the user has the requested permission
// before executing the handler. If the request is unauthorized, a JSONError
// is returned.
func RequirePermission(perm string) func(http.Handler) http.HandlerFunc {
	return func(next http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			user := ctx.Get(r, "user").(models.User)
			access, err := user.HasPermission(perm)
			if err != nil {
				JSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if !access {
				JSONError(w, http.StatusForbidden, http.StatusText(http.StatusForbidden))
				return
			}
			next.ServeHTTP(w, r)
		}
	}
}

// RequireSender blocks builders from the given methods, or all when none are given.
func RequireSender(methods ...string) func(http.Handler) http.HandlerFunc {
	return requireCanSend(models.ErrBuilderCannotSend, methods...)
}

// RequireProfileManager blocks builders from changing sending profiles.
func RequireProfileManager(methods ...string) func(http.Handler) http.HandlerFunc {
	return requireCanSend(models.ErrBuilderCannotManageProfiles, methods...)
}

func requireCanSend(refusal error, methods ...string) func(http.Handler) http.HandlerFunc {
	return func(next http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			role, _ := ctx.Get(r, "team_role").(string)
			if !models.CanSend(role) && (len(methods) == 0 || containsMethod(methods, r.Method)) {
				JSONError(w, http.StatusForbidden, refusal.Error())
				return
			}
			next.ServeHTTP(w, r)
		}
	}
}

func containsMethod(methods []string, m string) bool {
	for _, x := range methods {
		if x == m {
			return true
		}
	}
	return false
}

// ApplySecurityHeaders applies various security headers according to best-
// practices.
func ApplySecurityHeaders(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		csp := "frame-ancestors 'none';"
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	}
}

// JSONError returns an error in JSON format with the given
// status code and message
func JSONError(w http.ResponseWriter, c int, m string) {
	cj, _ := json.MarshalIndent(models.Response{Success: false, Message: m}, "", "  ")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	fmt.Fprintf(w, "%s", cj)
}

// TeamHeader lets API clients pick the team a request acts in.
const TeamHeader = "X-Team-Id"

// ErrTeamForbidden is returned when the requested team is not accessible.
var ErrTeamForbidden = errors.New("You do not have access to this team")

// ResolveTeam returns the active team and the user's role in it. The header
// wins and never falls back, then the session, then the first team.
func ResolveTeam(r *http.Request, u models.User) (models.Team, string, error) {
	var tid int64
	if h := r.Header.Get(TeamHeader); h != "" {
		id, err := strconv.ParseInt(h, 10, 64)
		if err != nil {
			return models.Team{}, "", ErrTeamForbidden
		}
		ok, err := models.CanAccessTeam(u, id)
		if err != nil {
			return models.Team{}, "", err
		}
		if !ok {
			return models.Team{}, "", ErrTeamForbidden
		}
		tid = id
	} else if s, ok := ctx.Get(r, "session").(*sessions.Session); ok && s != nil {
		sid, _ := s.Values["id"].(int64)
		id, _ := s.Values["team_id"].(int64)
		if sid == u.Id && id != 0 {
			if ok, err := models.CanAccessTeam(u, id); err == nil && ok {
				tid = id
			}
		}
	}
	var t models.Team
	var err error
	if tid != 0 {
		t, err = models.GetTeam(tid)
	} else {
		t, err = models.FirstTeam(u)
	}
	if err != nil {
		return models.Team{}, "", err
	}
	role, err := models.TeamRole(u, t.Id)
	if err != nil {
		return models.Team{}, "", err
	}
	return t, role, nil
}

// RequireTeam resolves the active team and stores it in the request context.
func RequireTeam(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := ctx.Get(r, "user").(models.User)
		t, role, err := ResolveTeam(r, u)
		switch err {
		case nil:
		case models.ErrNoTeam, ErrTeamForbidden:
			JSONError(w, http.StatusForbidden, err.Error())
			return
		default:
			JSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		r = ctx.Set(r, "team_id", t.Id)
		r = ctx.Set(r, "team_role", role)
		next.ServeHTTP(w, r)
	})
}

// renderNoTeam shows the page for users who belong to no team.
func renderNoTeam(w http.ResponseWriter) {
	tmpl, err := template.ParseFiles("templates/no_team.html")
	if err != nil {
		http.Error(w, models.ErrNoTeam.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	tmpl.Execute(w, nil)
}
