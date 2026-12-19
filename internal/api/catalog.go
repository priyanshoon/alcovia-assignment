package api

import (
	"net/http"

	"alcovia-tools/internal/helper"
	"alcovia-tools/internal/tools"
)

type catalogResponse struct {
	Tools []tools.Definition `json:"tools"`
}

// CatalogHandler serves GET /tools with the tool catalogue for a model to read.
func CatalogHandler(registry *tools.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			helper.RespondWithError(w, http.StatusMethodNotAllowed, CodeInvalidRequest,
				"GET is required for /tools")
			return
		}

		helper.RespondWithJSON(w, http.StatusOK, catalogResponse{
			Tools: registry.List(),
		})
	}
}
