package api

import (
	"log"
	"net/http"

	"alcovia-tools/internal/helper"
	"alcovia-tools/internal/store"
)

// ResetHandler serves POST /reset: it restores the dataset loaded at startup
// and clears the action log.
func ResetHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			helper.RespondWithError(w, http.StatusMethodNotAllowed, CodeInvalidRequest,
				"POST is required for /reset")
			return
		}

		if err := st.Reset(); err != nil {
			log.Printf("reset: %v", err)
			helper.RespondWithError(w, http.StatusInternalServerError, "internal_error",
				"could not reset the dataset")
			return
		}

		helper.RespondWithData(w, http.StatusOK, map[string]any{"reset": true})
	}
}
