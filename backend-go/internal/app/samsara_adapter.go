package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
)

func samsaraAPIToken() string {
	return strings.TrimSpace(os.Getenv("SAMSARA_API_TOKEN"))
}

func samsaraWebhookSecret() string {
	return strings.TrimSpace(os.Getenv("SAMSARA_WEBHOOK_SECRET"))
}

func samsaraSecretBytes(secret string) []byte {
	if decoded, err := base64.StdEncoding.DecodeString(secret); err == nil && len(decoded) > 0 {
		return decoded
	}
	return []byte(secret)
}

func verifySamsaraSignature(secret, timestamp, signature string, body []byte) bool {
	if secret == "" || timestamp == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, samsaraSecretBytes(secret))
	_, _ = mac.Write([]byte("v1:" + timestamp + ":"))
	_, _ = mac.Write(body)
	expected := "v1=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

type samsaraGPS struct {
	Time              string  `json:"time"`
	Latitude          float64 `json:"latitude"`
	Longitude         float64 `json:"longitude"`
	HeadingDegrees    float64 `json:"headingDegrees"`
	SpeedMilesPerHour float64 `json:"speedMilesPerHour"`
}

type samsaraVehicleGPS struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	GPS  *samsaraGPS `json:"gps"`
}

func parseSamsaraLocation(raw []byte) (eldEventInput, error) {
	var envelope struct {
		EventID   string          `json:"eventId"`
		EventType string          `json:"eventType"`
		EventTime string          `json:"eventTime"`
		Data      json.RawMessage `json:"data"`
		ID        string          `json:"id"`
		GPS       *samsaraGPS     `json:"gps"`
		Vehicle   *struct {
			ID string `json:"id"`
		} `json:"vehicle"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return eldEventInput{}, fmt.Errorf("payload is not valid JSON")
	}

	vehicleID := ""
	var gps *samsaraGPS
	if envelope.GPS != nil && envelope.ID != "" {
		vehicleID = envelope.ID
		gps = envelope.GPS
	}
	if len(envelope.Data) > 0 {
		var data struct {
			Vehicle *struct {
				ID string `json:"id"`
			} `json:"vehicle"`
			GPS *samsaraGPS `json:"gps"`
			ID  string      `json:"id"`
		}
		_ = json.Unmarshal(envelope.Data, &data)
		if data.Vehicle != nil && data.Vehicle.ID != "" {
			vehicleID = data.Vehicle.ID
		}
		if data.ID != "" && vehicleID == "" {
			vehicleID = data.ID
		}
		if data.GPS != nil {
			gps = data.GPS
		}
		if gps == nil {
			var nested samsaraVehicleGPS
			if json.Unmarshal(envelope.Data, &nested) == nil && nested.GPS != nil {
				gps = nested.GPS
				if nested.ID != "" {
					vehicleID = nested.ID
				}
			}
		}
	}
	if envelope.Vehicle != nil && envelope.Vehicle.ID != "" {
		vehicleID = envelope.Vehicle.ID
	}
	if gps == nil {
		return eldEventInput{}, fmt.Errorf("payload does not contain a GPS location")
	}
	if vehicleID == "" {
		return eldEventInput{}, fmt.Errorf("payload is missing the Samsara vehicle id")
	}
	recorded := gps.Time
	if recorded == "" {
		recorded = envelope.EventTime
	}
	ts, err := time.Parse(time.RFC3339, recorded)
	if err != nil {
		ts, err = time.Parse(time.RFC3339Nano, recorded)
	}
	if err != nil {
		return eldEventInput{}, fmt.Errorf("GPS time must be RFC3339")
	}
	eventID := strings.TrimSpace(envelope.EventID)
	if eventID == "" {
		eventID = "samsara:" + vehicleID + ":" + ts.UTC().Format(time.RFC3339)
	}
	speedKmh := gps.SpeedMilesPerHour * 1.609344
	if speedKmh > 200 {
		speedKmh = 200
	}
	heading := gps.HeadingDegrees
	if heading < 0 {
		heading = 0
	}
	if heading > 360 {
		heading = 360
	}
	return eldEventInput{
		Provider: samsaraProvider, ProviderEventID: eventID, ProviderVehicleID: vehicleID,
		Latitude: gps.Latitude, Longitude: gps.Longitude, HeadingDeg: heading, SpeedKmh: speedKmh, RecordedAt: ts.UTC(),
	}, nil
}

func (a *App) handleSamsaraWebhook(w http.ResponseWriter, r *http.Request) {
	secret := samsaraWebhookSecret()
	if secret == "" {
		a.recordEldProviderError(r.Context(), samsaraProvider, "auth", "SAMSARA_WEBHOOK_SECRET is not configured.")
		httpx.WriteError(w, r, 503, "PROVIDER_AUTH_UNAVAILABLE", "Samsara webhook secret is not configured.", nil)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, r, 400, "MALFORMED_INPUT", "Could not read the webhook body.", nil)
		return
	}
	if !verifySamsaraSignature(secret, r.Header.Get("X-Samsara-Timestamp"), r.Header.Get("X-Samsara-Signature"), body) {
		a.recordEldProviderError(r.Context(), samsaraProvider, "auth", "Samsara webhook signature was rejected. Check SAMSARA_WEBHOOK_SECRET.")
		httpx.WriteError(w, r, 401, "UNAUTHORIZED", "Samsara webhook signature was rejected.", nil)
		return
	}
	event, err := parseSamsaraLocation(body)
	if err != nil {
		a.recordEldProviderError(r.Context(), samsaraProvider, "invalid", err.Error())
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", err.Error(), nil)
		return
	}
	result := a.ingestNormalizedEldEvent(r.Context(), event)
	a.writeEldResult(w, r, result)
}

func (a *App) handleSamsaraSync(w http.ResponseWriter, r *http.Request) {
	token := samsaraAPIToken()
	if token == "" {
		a.recordEldProviderError(r.Context(), samsaraProvider, "auth", "SAMSARA_API_TOKEN is not configured.")
		httpx.WriteError(w, r, 503, "PROVIDER_AUTH_UNAVAILABLE", "Samsara API token is not configured.", nil)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://api.samsara.com/fleet/vehicles/stats?types=gps", nil)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to build the Samsara request.", nil)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		a.recordEldProviderError(r.Context(), samsaraProvider, "auth", "Samsara GPS feed could not be reached.")
		httpx.WriteError(w, r, 502, "PROVIDER_UNAVAILABLE", "Samsara GPS feed could not be reached.", nil)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		a.recordEldProviderError(r.Context(), samsaraProvider, "auth", "Samsara rejected the API token.")
		httpx.WriteError(w, r, 401, "UNAUTHORIZED", "Samsara rejected the API token.", nil)
		return
	}
	if resp.StatusCode >= 300 {
		a.recordEldProviderError(r.Context(), samsaraProvider, "invalid", fmt.Sprintf("Samsara GPS feed returned HTTP %d.", resp.StatusCode))
		httpx.WriteError(w, r, 502, "PROVIDER_UNAVAILABLE", "Samsara GPS feed returned an error.", nil)
		return
	}
	accepted, skipped, failures := a.ingestSamsaraStatsBody(r, body)
	_, _ = a.db.Exec(r.Context(), `UPDATE eld_provider_status SET last_sync_at = now() WHERE provider = $1`, samsaraProvider)
	httpx.WriteJSON(w, 200, map[string]any{"accepted": accepted, "skipped": skipped, "failures": failures})
}

func (a *App) ingestSamsaraStatsBody(r *http.Request, body []byte) (int, int, []map[string]any) {
	var payload struct {
		Data []samsaraVehicleGPS `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		a.recordEldProviderError(r.Context(), samsaraProvider, "invalid", "Samsara GPS feed was not valid JSON.")
		return 0, 0, []map[string]any{{"error": "invalid feed"}}
	}
	accepted := 0
	skipped := 0
	failures := []map[string]any{}
	for _, item := range payload.Data {
		raw, _ := json.Marshal(item)
		event, err := parseSamsaraLocation(raw)
		if err != nil {
			skipped++
			continue
		}
		result := a.ingestNormalizedEldEvent(r.Context(), event)
		if result.ErrorStatus != 0 {
			failures = append(failures, map[string]any{"vehicle_id": item.ID, "code": result.ErrorCode, "message": result.ErrorMessage})
			continue
		}
		if result.Accepted {
			accepted++
		} else {
			skipped++
		}
	}
	return accepted, skipped, failures
}
