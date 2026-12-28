package app

import (
	"encoding/json"
	"net/http"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
)

// The public demo reads only the synthetic fixture table. It never creates
// an authenticated account or queries live fleet records.
func (a *App) handlePublicDemo(w http.ResponseWriter, r *http.Request) {
	var scenarios json.RawMessage
	err := a.db.QueryRow(r.Context(), `
		SELECT COALESCE(jsonb_agg(scenario ORDER BY display_order), '[]'::jsonb)
		FROM public_demo_scenarios`).Scan(&scenarios)
	if err != nil {
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "DEMO_UNAVAILABLE", "Demo records are temporarily unavailable.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]json.RawMessage{"scenarios": scenarios})
}
