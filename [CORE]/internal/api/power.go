package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/PrimeExtremo/JenerOS/core/internal/runtime"
	"github.com/PrimeExtremo/JenerOS/core/internal/update"
)

var errAppsBusy = errors.New("An app is still being changed. Please wait until it finishes.")
var errStorageBusy = errors.New("Storage is still being created. Please wait until it finishes.")

// power is protected by OwnerOnly at the production mux boundary.
func (s *Server) power(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.actionMu.Lock()
		defer s.actionMu.Unlock()
		apps, err := s.rt.Read()
		// A job that stopped reporting must not block the restart that would fix it.
		if err == nil && runtime.Active(apps.Progress.Stage) && time.Since(apps.Updated) < 45*time.Minute {
			writeError(w, http.StatusConflict, errAppsBusy)
			return
		}
		if s.StorageBusy != nil && s.StorageBusy() {
			writeError(w, http.StatusConflict, errStorageBusy)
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
		w.WriteHeader(http.StatusAccepted)
	}
}
