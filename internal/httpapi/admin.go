package httpapi

import (
	"net/http"

	"github.com/kalfian/cinderseal/internal/app"
)

func (s *Server) adminUsers(w http.ResponseWriter, r *http.Request, _ app.User) error {
	users, err := s.app.Users(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"users": users})
}

func (s *Server) adminCreateUser(w http.ResponseWriter, r *http.Request, admin app.User) error {
	var in struct{ Username, Role string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	u, password, err := s.app.CreateUser(r.Context(), admin, in.Username, in.Role)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, obj{"user": u, "temporaryPassword": password})
}

func (s *Server) adminReroll(w http.ResponseWriter, r *http.Request, admin app.User) error {
	u, password, err := s.app.Reroll(r.Context(), admin, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"user": u, "temporaryPassword": password})
}

func (s *Server) adminUpdateUser(w http.ResponseWriter, r *http.Request, admin app.User) error {
	var in struct {
		Role     *string
		Disabled *bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	u, err := s.app.UpdateUser(r.Context(), admin, r.PathValue("id"), in.Role, in.Disabled)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"user": u})
}

func (s *Server) adminDeleteUser(w http.ResponseWriter, r *http.Request, admin app.User) error {
	burned, err := s.app.DeleteUser(r.Context(), admin, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"burnedSeals": burned})
}

func (s *Server) adminSeals(w http.ResponseWriter, r *http.Request, _ app.User) error {
	list, err := s.app.AllSeals(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) adminUpdateSeal(w http.ResponseWriter, r *http.Request, admin app.User) error {
	var in struct{ Access string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	seal, err := s.app.SetSealAccess(r.Context(), admin, r.PathValue("id"), in.Access)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"seal": seal})
}

func (s *Server) adminBurnSeal(w http.ResponseWriter, r *http.Request, admin app.User) error {
	seal, err := s.app.AdminBurnSeal(r.Context(), admin, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"seal": seal})
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request, _ app.User) error {
	set, err := s.app.Settings(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, set)
}

func (s *Server) adminUpdateSettings(w http.ResponseWriter, r *http.Request, admin app.User) error {
	var in app.SettingsPatch
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	set, err := s.app.UpdateSettings(r.Context(), admin, in)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, set)
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request, _ app.User) error {
	entries, err := s.app.Audit(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, obj{"entries": entries})
}
