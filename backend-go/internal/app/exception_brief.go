package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
)

type exceptionEvidence struct {
	Kind  string `json:"kind"`
	Field string `json:"field"`
	Value any    `json:"value"`
	Claim string `json:"claim"`
}

type gatedAction struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	RequiresApproval bool   `json:"requires_approval"`
	Executed         bool   `json:"executed"`
}

type exceptionBrief struct {
	VehicleReg         string              `json:"vehicle_reg"`
	TripID             int64               `json:"trip_id"`
	Source             string              `json:"source"`
	Summary            string              `json:"summary"`
	ProposedNextAction string              `json:"proposed_next_action"`
	Uncertainty        string              `json:"uncertainty"`
	StaleData          bool                `json:"stale_data"`
	Freshness          string              `json:"freshness"`
	RecordedAt         *string             `json:"recorded_at"`
	Route              string              `json:"route"`
	Evidence           []exceptionEvidence `json:"evidence"`
	DraftMessage       string              `json:"draft_message"`
	RulesFallback      []string            `json:"rules_fallback"`
	GatedActions       []gatedAction       `json:"gated_actions"`
	DraftIssues        []string            `json:"draft_issues"`
}

type exceptionActionRequest struct {
	Action   string `json:"action"`
	Approved bool   `json:"approved"`
}

var ruleActions = map[string]string{
	"late_arrival":             "Confirm the next stop window and prepare a revised arrival update.",
	"speeding":                 "Review the recorded speed against the posted limit.",
	"low_fuel":                 "Confirm the next fuel stop with the driver.",
	"reefer_temp_out_of_range": "Ask the driver to verify the trailer temperature and setpoint.",
	"hos_near_limit":           "Check the driver's available hours before changing the plan.",
}

func buildExceptionBrief(lv liveVehicle) exceptionBrief {
	route := fmt.Sprintf("Trip %d · %s · %s → %s", lv.TripID, lv.VehicleReg, lv.Origin.Name, lv.Destination.Name)
	stale := lv.Freshness != "fresh"
	brief := exceptionBrief{
		VehicleReg:    lv.VehicleReg,
		TripID:        lv.TripID,
		Source:        "rules_fallback",
		Freshness:     lv.Freshness,
		RecordedAt:    lv.RecordedAt,
		Route:         route,
		StaleData:     stale,
		RulesFallback: rulesFallbackNotes(lv),
		GatedActions: []gatedAction{
			{ID: "send_message", Label: "Send broker or driver message", RequiresApproval: true},
			{ID: "reroute", Label: "Reroute the assigned trip", RequiresApproval: true},
			{ID: "reassign", Label: "Reassign vehicle or driver", RequiresApproval: true},
		},
		Evidence: []exceptionEvidence{
			{
				Kind:  "trip",
				Field: "trip_id",
				Value: lv.TripID,
				Claim: fmt.Sprintf("Assigned trip %d on %s from %s to %s.", lv.TripID, lv.VehicleReg, lv.Origin.Name, lv.Destination.Name),
			},
			{
				Kind:  "route",
				Field: "route",
				Value: map[string]any{"origin": lv.Origin.Name, "destination": lv.Destination.Name, "provider": lv.RouteProvider, "reason": lv.Reason},
				Claim: routeClaim(lv),
			},
			{
				Kind:  "position_timestamp",
				Field: "recorded_at",
				Value: lv.RecordedAt,
				Claim: timestampClaim(lv),
			},
		},
	}

	for _, alert := range lv.Alerts {
		brief.Evidence = append(brief.Evidence, exceptionEvidence{
			Kind:  "rule",
			Field: "alerts",
			Value: alert,
			Claim: ruleClaim(alert, lv),
		})
	}
	if lv.Status != "" {
		brief.Evidence = append(brief.Evidence, exceptionEvidence{
			Kind:  "operating_status",
			Field: "status",
			Value: lv.Status,
			Claim: fmt.Sprintf("Operating status is %s. GPS freshness is %s.", lv.Status, lv.Freshness),
		})
	}

	if stale {
		brief.Uncertainty = "high"
		brief.ProposedNextAction = "Confirm the telemetry feed before relying on ETA, reroute, or reassignment."
		brief.Summary = fmt.Sprintf("%s has %s GPS. Exception rules are held until a fresh position is confirmed.", lv.VehicleReg, freshnessLabel(lv.Freshness))
		brief.DraftMessage = fmt.Sprintf("Trip %d on %s needs a GPS check. Last recorded position: %s.", lv.TripID, lv.VehicleReg, recordedOrMissing(lv.RecordedAt))
	} else if len(lv.Alerts) == 0 && lv.Status != "off_route" && lv.Status != "breakdown" {
		brief.Uncertainty = "low"
		brief.ProposedNextAction = "No exception rule is active on the latest report. Continue monitoring."
		brief.Summary = fmt.Sprintf("%s is reporting fresh telemetry with no exception rules triggered.", lv.VehicleReg)
		brief.DraftMessage = fmt.Sprintf("Trip %d on %s is on the latest report with no named exception.", lv.TripID, lv.VehicleReg)
	} else {
		brief.Uncertainty = "medium"
		brief.ProposedNextAction = firstAction(lv)
		brief.Summary = fmt.Sprintf("%s triggered %s on a fresh position recorded at %s.", lv.VehicleReg, strings.Join(exceptionLabels(lv), ", "), recordedOrMissing(lv.RecordedAt))
		brief.DraftMessage = fmt.Sprintf("Trip %d on %s needs review: %s. Proposed next step: %s", lv.TripID, lv.VehicleReg, strings.Join(exceptionLabels(lv), ", "), brief.ProposedNextAction)
	}

	brief.DraftIssues = validateExceptionDraft(brief, brief.DraftMessage)
	return brief
}

func rulesFallbackNotes(lv liveVehicle) []string {
	route := fmt.Sprintf("Trip %d · %s · %s → %s", lv.TripID, lv.VehicleReg, lv.Origin.Name, lv.Destination.Name)
	if lv.Freshness != "fresh" {
		return []string{route, "Current position needs confirmation. Check the telemetry feed before relying on the ETA."}
	}
	notes := []string{route}
	if lv.Status == "off_route" {
		notes = append(notes, "Verify the location and any planned detour.")
	}
	if lv.Status == "breakdown" {
		notes = append(notes, "Confirm whether the driver needs roadside assistance.")
	}
	for _, alert := range lv.Alerts {
		if action := ruleActions[alert]; action != "" {
			notes = append(notes, action)
		}
	}
	if len(notes) == 1 {
		notes = append(notes, "No exception rules triggered on the latest report.")
	}
	return notes
}

func validateExceptionDraft(brief exceptionBrief, draft string) []string {
	issues := []string{}
	lower := strings.ToLower(draft)
	if brief.StaleData && (strings.Contains(lower, "eta") && !strings.Contains(lower, "confirm") && !strings.Contains(lower, "gps")) {
		issues = append(issues, "Draft relies on an ETA while the position is stale or missing.")
	}
	if brief.StaleData && strings.Contains(lower, "on time") {
		issues = append(issues, "Draft claims an on-time arrival without a fresh position.")
	}
	if !hasEvidenceValue(brief, "low_fuel") && strings.Contains(lower, "low fuel") {
		issues = append(issues, "Draft mentions low fuel without a matching rule in the evidence.")
	}
	if brief.RecordedAt == nil && strings.Contains(lower, "recorded at") && !strings.Contains(lower, "missing") {
		issues = append(issues, "Draft cites a position timestamp that is not present.")
	}
	return issues
}

func hasEvidenceValue(brief exceptionBrief, value string) bool {
	for _, item := range brief.Evidence {
		if fmt.Sprint(item.Value) == value {
			return true
		}
	}
	return false
}

func timestampClaim(lv liveVehicle) string {
	if lv.RecordedAt == nil {
		return "No position timestamp is available for this dispatched trip."
	}
	age := "unknown age"
	if lv.AgeSeconds != nil {
		age = fmt.Sprintf("%d seconds old", *lv.AgeSeconds)
	}
	return fmt.Sprintf("Latest position recorded at %s (%s, freshness %s).", *lv.RecordedAt, age, lv.Freshness)
}

func routeClaim(lv liveVehicle) string {
	provider := "none"
	if lv.RouteProvider != nil && *lv.RouteProvider != "" {
		provider = *lv.RouteProvider
	}
	if provider == "approximate" {
		return fmt.Sprintf("Route %s → %s uses approximate geometry.", lv.Origin.Name, lv.Destination.Name)
	}
	return fmt.Sprintf("Route %s → %s uses %s geometry.", lv.Origin.Name, lv.Destination.Name, provider)
}

func ruleClaim(alert string, lv liveVehicle) string {
	switch alert {
	case "low_fuel":
		if lv.FuelPct != nil {
			return fmt.Sprintf("Rule low_fuel fired because fuel is %.1f%%, below 15%%.", *lv.FuelPct)
		}
	case "speeding":
		if lv.SpeedKmh != nil {
			return fmt.Sprintf("Rule speeding fired because speed is %.1f km/h.", *lv.SpeedKmh)
		}
	case "late_arrival":
		return fmt.Sprintf("Rule late_arrival fired because delay is %d minutes.", lv.DelayMinutes)
	case "reefer_temp_out_of_range":
		if lv.ReeferTempC != nil {
			return fmt.Sprintf("Rule reefer_temp_out_of_range fired because trailer temperature is %.1f C.", *lv.ReeferTempC)
		}
	case "hos_near_limit":
		if lv.DrivingMinutes != nil {
			return fmt.Sprintf("Rule hos_near_limit fired because driving minutes are %d.", *lv.DrivingMinutes)
		}
	}
	return fmt.Sprintf("Rule %s is present on the latest live vehicle report.", alert)
}

func firstAction(lv liveVehicle) string {
	if lv.Status == "breakdown" {
		return "Confirm whether the driver needs roadside assistance."
	}
	if lv.Status == "off_route" {
		return "Verify the location and any planned detour."
	}
	for _, alert := range lv.Alerts {
		if action := ruleActions[alert]; action != "" {
			return action
		}
	}
	return "Review the latest telemetry with the driver before changing the plan."
}

func exceptionLabels(lv liveVehicle) []string {
	labels := append([]string{}, lv.Alerts...)
	if lv.Status == "off_route" || lv.Status == "breakdown" || lv.Status == "delayed" {
		labels = append(labels, lv.Status)
	}
	if len(labels) == 0 {
		return []string{"review"}
	}
	return labels
}

func freshnessLabel(freshness string) string {
	if freshness == "no_position" {
		return "missing"
	}
	return freshness
}

func recordedOrMissing(ts *string) string {
	if ts == nil || *ts == "" {
		return "missing"
	}
	return *ts
}

func (a *App) lookupLiveVehicle(r *http.Request, vehicleReg string) (*liveVehicle, int, string, string) {
	user := middleware.GetUser(r)
	if user == nil {
		return nil, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."
	}
	items, err := a.collectLiveVehicles(r.Context(), user, vehicleReg)
	if err != nil {
		a.log.Error("could not load live vehicle for exception brief", "error", err)
		return nil, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load live vehicle."
	}
	if len(items) == 0 {
		return nil, http.StatusNotFound, "NOT_FOUND", "No dispatched trip is visible for this vehicle."
	}
	return &items[0], 0, "", ""
}

func (a *App) handleExceptionBrief(w http.ResponseWriter, r *http.Request) {
	reg := strings.TrimSpace(r.PathValue("vehicle_reg"))
	if reg == "" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "vehicle_reg is required", map[string]any{"field": "vehicle_reg"})
		return
	}
	lv, status, code, msg := a.lookupLiveVehicle(r, reg)
	if lv == nil {
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, buildExceptionBrief(*lv))
}

func (a *App) handleExceptionAction(w http.ResponseWriter, r *http.Request) {
	reg := strings.TrimSpace(r.PathValue("vehicle_reg"))
	if reg == "" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "vehicle_reg is required", map[string]any{"field": "vehicle_reg"})
		return
	}
	var req exceptionActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "Request body must be JSON.", nil)
		return
	}
	switch req.Action {
	case "send_message", "reroute", "reassign":
	default:
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Unknown gated action.", map[string]any{"field": "action"})
		return
	}
	if !req.Approved {
		httpx.WriteError(w, r, http.StatusConflict, "APPROVAL_REQUIRED", "Operator approval is required before any external message, reroute, or reassignment.", nil)
		return
	}
	lv, status, code, msg := a.lookupLiveVehicle(r, reg)
	if lv == nil {
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	brief := buildExceptionBrief(*lv)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"vehicle_reg":          lv.VehicleReg,
		"trip_id":              lv.TripID,
		"action":               req.Action,
		"approved":             true,
		"executed":             false,
		"stale_data":           brief.StaleData,
		"reason":               "Prototype records approval only. No message, reroute, or reassignment is sent.",
		"draft_message":        brief.DraftMessage,
		"proposed_next_action": brief.ProposedNextAction,
	})
}
