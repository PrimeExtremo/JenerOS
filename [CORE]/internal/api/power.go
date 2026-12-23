package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/runtime"
	"github.com/PrimeExtremo/JenerOS/core/internal/update"
)

var errAppsBusy = errors.New("An app is still being changed. Please wait until it finishes.")
var errRestarting = errors.New("Your box is already restarting or shutting down.")
var errStorageBusy = errors.New("Storage is still being created. Please wait until it finishes.")

// leaving covers the moment between an accepted request and the box going down.
// It ends by itself, so a restart that fails does not block the box for good.
func (s *Server) leaving() bool { return time.Since(s.powerAt) < 2*time.Minute }

// restartBlocked lists the work a restart would cut off. Power, updates and going
// back to the other version all restart the box, so they share it.
func (s *Server) restartBlocked() error {
	if s.leaving() {
		return errRestarting
	}
	apps, err := s.rt.Read()
	// A job that stopped reporting must not block the restart that would fix it.
	if err == nil && runtime.Active(apps.Progress.Stage) && time.Since(apps.Updated) < 45*time.Minute {
		return errAppsBusy
	}
	if s.StorageBusy != nil && s.StorageBusy() {
		return errStorageBusy
	}
	return nil
}

// Steady runs a change only while no update or restart is on its way. It holds
// the same lock, so neither can slip in between the check and the change.
func (s *Server) Steady(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.actionMu.Lock()
		defer s.actionMu.Unlock()
		err := update.Available(s.updates)
		if s.leaving() {
			err = errRestarting
		}
		if err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, update.ErrBusy) || errors.Is(err, errRestarting) {
				code = http.StatusConflict
			}
			writeError(w, code, err)
			return
		}
		next(w, r)
	}
}

// power is protected by OwnerOnly at the production mux boundary.
func (s *Server) power(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.actionMu.Lock()
		defer s.actionMu.Unlock()
		if err := s.restartBlocked(); err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		if err := update.RequestPower(s.updates, action); err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, update.ErrBusy) {
				code = http.StatusConflict
			}
			writeError(w, code, err)
			return
		}
		s.powerAt = time.Now()
		w.WriteHeader(http.StatusAccepted)
	}
}
