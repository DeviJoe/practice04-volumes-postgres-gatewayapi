package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"notes-service/internal/auth"
	"notes-service/internal/storage"
)

//go:embed templates/*.html
var templateFS embed.FS

type contextKey string

const (
	userContextKey contextKey = "user"
	sessionCookie             = "notes_session"
)

type Router struct {
	store     *storage.Store
	templates *template.Template
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type noteRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type authPageData struct {
	Title    string
	Error    string
	Username string
}

type notesPageData struct {
	Title    string
	Error    string
	Username string
	Notes    []storage.Note
	EditNote *storage.Note
}

func NewRouter(store *storage.Store) http.Handler {
	router := &Router{
		store:     store,
		templates: template.Must(template.ParseFS(templateFS, "templates/*.html")),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", router.handleRoot)
	mux.HandleFunc("GET /healthz", router.handleHealth)
	mux.HandleFunc("POST /auth/register", router.handleRegisterAPI)
	mux.HandleFunc("POST /auth/login", router.handleLoginAPI)
	mux.Handle("GET /notes", router.authenticatedAPI(http.HandlerFunc(router.handleListNotesAPI)))
	mux.Handle("POST /notes", router.authenticatedAPI(http.HandlerFunc(router.handleCreateNoteAPI)))
	mux.Handle("GET /notes/{id}", router.authenticatedAPI(http.HandlerFunc(router.handleGetNoteAPI)))
	mux.Handle("PUT /notes/{id}", router.authenticatedAPI(http.HandlerFunc(router.handleUpdateNoteAPI)))
	mux.Handle("DELETE /notes/{id}", router.authenticatedAPI(http.HandlerFunc(router.handleDeleteNoteAPI)))

	mux.HandleFunc("GET /web/register", router.handleRegisterPage)
	mux.HandleFunc("POST /web/register", router.handleRegisterSubmit)
	mux.HandleFunc("GET /web/login", router.handleLoginPage)
	mux.HandleFunc("POST /web/login", router.handleLoginSubmit)
	mux.HandleFunc("POST /web/logout", router.handleLogout)
	mux.Handle("GET /web/notes", router.authenticatedPage(http.HandlerFunc(router.handleNotesPage)))
	mux.Handle("GET /web/notes/{id}/edit", router.authenticatedPage(http.HandlerFunc(router.handleEditNotePage)))
	mux.Handle("POST /web/notes", router.authenticatedPage(http.HandlerFunc(router.handleCreateNotePage)))
	mux.Handle("POST /web/notes/{id}/edit", router.authenticatedPage(http.HandlerFunc(router.handleUpdateNotePage)))
	mux.Handle("POST /web/notes/{id}/delete", router.authenticatedPage(http.HandlerFunc(router.handleDeleteNotePage)))

	return mux
}

func (rt *Router) authenticatedAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := rt.userFromBearerToken(r)
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrInvalidSession):
				writeError(w, http.StatusUnauthorized, "invalid token")
			default:
				writeError(w, http.StatusUnauthorized, "missing bearer token")
			}
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey, user)))
	})
}

func (rt *Router) authenticatedPage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := rt.userFromSessionCookie(r)
		if err != nil {
			http.Redirect(w, r, "/web/login", http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey, user)))
	})
}

func (rt *Router) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (rt *Router) handleRoot(w http.ResponseWriter, r *http.Request) {
	if _, err := rt.userFromSessionCookie(r); err == nil {
		http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/web/login", http.StatusSeeOther)
}

func (rt *Router) handleRegisterAPI(w http.ResponseWriter, r *http.Request) {
	user, err := rt.createUser(r.Context(), r)
	if err != nil {
		rt.writeAPIAuthError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       user.ID,
		"username": user.Username,
	})
}

func (rt *Router) handleLoginAPI(w http.ResponseWriter, r *http.Request) {
	token, err := rt.loginUser(r.Context(), r)
	if err != nil {
		rt.writeAPIAuthError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (rt *Router) handleListNotesAPI(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	notes, err := rt.store.ListNotes(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load notes")
		return
	}

	writeJSON(w, http.StatusOK, notes)
}

func (rt *Router) handleCreateNoteAPI(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)

	var req noteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateNote(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	note, err := rt.store.CreateNote(r.Context(), user.ID, strings.TrimSpace(req.Title), req.Content)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create note")
		return
	}

	writeJSON(w, http.StatusCreated, note)
}

func (rt *Router) handleGetNoteAPI(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		return
	}

	note, err := rt.store.GetNote(r.Context(), user.ID, noteID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "failed to load note")
		return
	}

	writeJSON(w, http.StatusOK, note)
}

func (rt *Router) handleUpdateNoteAPI(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		return
	}

	var req noteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateNote(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	note, err := rt.store.UpdateNote(r.Context(), user.ID, noteID, strings.TrimSpace(req.Title), req.Content)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "failed to update note")
		return
	}

	writeJSON(w, http.StatusOK, note)
}

func (rt *Router) handleDeleteNoteAPI(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		return
	}

	if err := rt.store.DeleteNote(r.Context(), user.ID, noteID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "failed to delete note")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (rt *Router) handleRegisterPage(w http.ResponseWriter, _ *http.Request) {
	rt.renderHTML(w, http.StatusOK, "register.html", authPageData{Title: "Register"})
}

func (rt *Router) handleRegisterSubmit(w http.ResponseWriter, r *http.Request) {
	user, err := rt.createUser(r.Context(), r)
	if err != nil {
		rt.renderHTML(w, http.StatusBadRequest, "register.html", authPageData{
			Title:    "Register",
			Error:    err.Error(),
			Username: strings.TrimSpace(r.FormValue("username")),
		})
		return
	}

	token, err := rt.issueSession(r.Context(), user.ID)
	if err != nil {
		rt.renderHTML(w, http.StatusInternalServerError, "register.html", authPageData{
			Title:    "Register",
			Error:    "failed to create session",
			Username: user.Username,
		})
		return
	}

	setSessionCookie(w, token)
	http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
}

func (rt *Router) handleLoginPage(w http.ResponseWriter, _ *http.Request) {
	rt.renderHTML(w, http.StatusOK, "login.html", authPageData{Title: "Login"})
}

func (rt *Router) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	token, err := rt.loginUser(r.Context(), r)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, storage.ErrInvalidLogin) || strings.Contains(err.Error(), "invalid username or password") {
			status = http.StatusUnauthorized
		}

		rt.renderHTML(w, status, "login.html", authPageData{
			Title:    "Login",
			Error:    err.Error(),
			Username: strings.TrimSpace(r.FormValue("username")),
		})
		return
	}

	setSessionCookie(w, token)
	http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
}

func (rt *Router) handleLogout(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w)
	http.Redirect(w, r, "/web/login", http.StatusSeeOther)
}

func (rt *Router) handleNotesPage(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	rt.renderNotesPage(w, r, http.StatusOK, user, "", nil)
}

func (rt *Router) handleEditNotePage(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
		return
	}

	note, err := rt.store.GetNote(r.Context(), user.ID, noteID)
	if err != nil {
		rt.renderNotesPage(w, r, http.StatusNotFound, user, "note not found", nil)
		return
	}

	rt.renderNotesPage(w, r, http.StatusOK, user, "", &note)
}

func (rt *Router) handleCreateNotePage(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	req := noteRequest{
		Title:   strings.TrimSpace(r.FormValue("title")),
		Content: r.FormValue("content"),
	}

	if err := validateNote(req); err != nil {
		rt.renderNotesPage(w, r, http.StatusBadRequest, user, err.Error(), nil)
		return
	}

	if _, err := rt.store.CreateNote(r.Context(), user.ID, req.Title, req.Content); err != nil {
		rt.renderNotesPage(w, r, http.StatusInternalServerError, user, "failed to create note", nil)
		return
	}

	http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
}

func (rt *Router) handleUpdateNotePage(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
		return
	}

	req := noteRequest{
		Title:   strings.TrimSpace(r.FormValue("title")),
		Content: r.FormValue("content"),
	}

	if err := validateNote(req); err != nil {
		note := storage.Note{ID: noteID, Title: req.Title, Content: req.Content}
		rt.renderNotesPage(w, r, http.StatusBadRequest, user, err.Error(), &note)
		return
	}

	if _, err := rt.store.UpdateNote(r.Context(), user.ID, noteID, req.Title, req.Content); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			rt.renderNotesPage(w, r, http.StatusNotFound, user, "note not found", nil)
			return
		}

		note := storage.Note{ID: noteID, Title: req.Title, Content: req.Content}
		rt.renderNotesPage(w, r, http.StatusInternalServerError, user, "failed to update note", &note)
		return
	}

	http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
}

func (rt *Router) handleDeleteNotePage(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	noteID, ok := noteIDFromPath(w, r)
	if !ok {
		http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
		return
	}

	_ = rt.store.DeleteNote(r.Context(), user.ID, noteID)
	http.Redirect(w, r, "/web/notes", http.StatusSeeOther)
}

func (rt *Router) renderHTML(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := rt.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "template rendering error", http.StatusInternalServerError)
	}
}

func (rt *Router) renderNotesPage(w http.ResponseWriter, r *http.Request, status int, user storage.User, pageError string, editNote *storage.Note) {
	notes, err := rt.store.ListNotes(r.Context(), user.ID)
	if err != nil {
		rt.renderHTML(w, http.StatusInternalServerError, "notes.html", notesPageData{
			Title:    "Your Notes",
			Username: user.Username,
			Error:    "failed to load notes",
			EditNote: editNote,
		})
		return
	}

	rt.renderHTML(w, status, "notes.html", notesPageData{
		Title:    "Your Notes",
		Username: user.Username,
		Notes:    notes,
		Error:    pageError,
		EditNote: editNote,
	})
}

func (rt *Router) createUser(ctx context.Context, r *http.Request) (storage.User, error) {
	req, err := credentialsFromRequest(r)
	if err != nil {
		return storage.User{}, err
	}
	if err := validateCredentials(req); err != nil {
		return storage.User{}, err
	}

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		return storage.User{}, errors.New("failed to hash password")
	}

	user, err := rt.store.CreateUser(ctx, strings.TrimSpace(req.Username), passwordHash)
	if err != nil {
		if errors.Is(err, storage.ErrUsernameTaken) {
			return storage.User{}, errors.New("username is already taken")
		}

		return storage.User{}, errors.New("failed to create user")
	}

	return user, nil
}

func (rt *Router) loginUser(ctx context.Context, r *http.Request) (string, error) {
	req, err := credentialsFromRequest(r)
	if err != nil {
		return "", err
	}
	if err := validateCredentials(req); err != nil {
		return "", err
	}

	user, err := rt.store.FindUserByUsername(ctx, strings.TrimSpace(req.Username))
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return "", storage.ErrInvalidLogin
		}

		return "", errors.New("failed to find user")
	}

	if err := auth.CheckPassword(user.PasswordHash, req.Password); err != nil {
		return "", storage.ErrInvalidLogin
	}

	token, err := rt.issueSession(ctx, user.ID)
	if err != nil {
		return "", err
	}

	return token, nil
}

func (rt *Router) issueSession(ctx context.Context, userID int64) (string, error) {
	token, err := auth.NewToken()
	if err != nil {
		return "", errors.New("failed to generate token")
	}

	if err := rt.store.CreateSession(ctx, userID, token); err != nil {
		return "", errors.New("failed to create session")
	}

	return token, nil
}

func (rt *Router) userFromBearerToken(r *http.Request) (storage.User, error) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		return storage.User{}, errors.New("missing bearer token")
	}

	return rt.store.FindUserByToken(r.Context(), token)
}

func (rt *Router) userFromSessionCookie(r *http.Request) (storage.User, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return storage.User{}, storage.ErrInvalidSession
	}

	return rt.store.FindUserByToken(r.Context(), cookie.Value)
}

func credentialsFromRequest(r *http.Request) (credentialsRequest, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var req credentialsRequest
		if err := decodeJSON(r, &req); err != nil {
			return credentialsRequest{}, err
		}
		return req, nil
	}

	if err := r.ParseForm(); err != nil {
		return credentialsRequest{}, errors.New("failed to parse form")
	}

	return credentialsRequest{
		Username: r.FormValue("username"),
		Password: r.FormValue("password"),
	}, nil
}

func currentUser(r *http.Request) storage.User {
	user, _ := r.Context().Value(userContextKey).(storage.User)
	return user
}

func noteIDFromPath(_ http.ResponseWriter, r *http.Request) (int64, bool) {
	noteID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || noteID < 1 {
		return 0, false
	}

	return noteID, true
}

func bearerToken(header string) string {
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}

	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func validateCredentials(req credentialsRequest) error {
	username := strings.TrimSpace(req.Username)
	switch {
	case len(username) < 3:
		return errors.New("username must be at least 3 characters")
	case len(req.Password) < 6:
		return errors.New("password must be at least 6 characters")
	default:
		return nil
	}
}

func validateNote(req noteRequest) error {
	title := strings.TrimSpace(req.Title)
	switch {
	case title == "":
		return errors.New("title is required")
	case len(title) > 200:
		return errors.New("title must be at most 200 characters")
	default:
		return nil
	}
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}

	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (rt *Router) writeAPIAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrInvalidLogin):
		writeError(w, http.StatusUnauthorized, "invalid username or password")
	case strings.Contains(err.Error(), "at least"), strings.Contains(err.Error(), "taken"), strings.Contains(err.Error(), "parse"):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
