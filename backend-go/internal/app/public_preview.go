package app

import (
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
)

type previewStat struct {
	Value   string  `json:"value"`
	Caption string  `json:"caption"`
	Delta   float64 `json:"delta"`
}

type previewDay struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

type previewSegment struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type previewStop struct {
	Name string `json:"name"`
	Time string `json:"time"`
	Done bool   `json:"done"`
}

type previewRoute struct {
	Code        string        `json:"code"`
	Origin      string        `json:"origin"`
	Destination string        `json:"destination"`
	ETA         string        `json:"eta"`
	Progress    int           `json:"progress"`
	Stops       []previewStop `json:"stops"`
}

type previewMaint struct {
	Task     string `json:"task"`
	Vehicle  string `json:"vehicle"`
	Issue    string `json:"issue"`
	Assignee string `json:"assignee"`
	Priority string `json:"priority"`
}

type previewVehicle struct {
	Name     string  `json:"name"`
	Plate    string  `json:"plate"`
	Status   string  `json:"status"`
	Speed    float64 `json:"speed"`
	Fuel     int     `json:"fuel"`
	Location string  `json:"location"`
	Driver   string  `json:"driver"`
}

type previewDriver struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Score int    `json:"score"`
	Hours int    `json:"hours"`
	Trips int    `json:"trips"`
}

type previewAlert struct {
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Vehicle  string `json:"vehicle"`
	Time     string `json:"time"`
}

type publicOpsPreview struct {
	Source         string           `json:"source"`
	GeneratedAt    string           `json:"generated_at"`
	ActiveVehicles previewStat      `json:"active_vehicles"`
	OnTimeDelivery previewStat      `json:"on_time_delivery"`
	IdleVehicles   previewStat      `json:"idle_vehicles"`
	Utilization    []previewDay     `json:"utilization"`
	HoursOnRoad    []previewDay     `json:"hours_on_road"`
	CostBreakdown  []previewSegment `json:"cost_breakdown"`
	CostTotal      string           `json:"cost_total"`
	Route          *previewRoute    `json:"route"`
	Maintenance    []previewMaint   `json:"maintenance"`
	Vehicles       []previewVehicle `json:"vehicles"`
	Drivers        []previewDriver  `json:"drivers"`
	Alerts         []previewAlert   `json:"alerts"`
	SafetyIndex    previewStat      `json:"safety_index"`
	CarbonSaved    previewStat      `json:"carbon_saved"`
}

func (a *App) handlePublicOpsPreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := publicOpsPreview{
		Source:      "live",
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Utilization: make([]previewDay, 0, 7),
		HoursOnRoad: make([]previewDay, 0, 7),
		Maintenance: []previewMaint{},
		Vehicles:    []previewVehicle{},
		Drivers:     []previewDriver{},
		Alerts:      []previewAlert{},
	}

	var active, available, inShop, fleet int
	_ = a.db.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*) FILTER (WHERE status = 'On Trip' AND is_active), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'Available' AND is_active), 0),
			COALESCE(COUNT(*) FILTER (WHERE status = 'In Shop' AND is_active), 0),
			COALESCE(COUNT(*) FILTER (WHERE is_active AND status <> 'Retired'), 0)
		FROM vehicles`).Scan(&active, &available, &inShop, &fleet)
	out.ActiveVehicles = previewStat{Value: fmt.Sprintf("%d", active), Caption: fmt.Sprintf("%d available · %d in shop", available, inShop)}
	out.IdleVehicles = previewStat{Value: fmt.Sprintf("%d", available), Caption: "Available vehicles right now", Delta: -float64(inShop)}

	var completed, closed int
	_ = a.db.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*) FILTER (WHERE status = 'Completed'), 0),
			COALESCE(COUNT(*) FILTER (WHERE status IN ('Completed','Cancelled')), 0)
		FROM trips`).Scan(&completed, &closed)
	onTime := 0.0
	if closed > 0 {
		onTime = math.Round((float64(completed)/float64(closed))*1000) / 10
	}
	out.OnTimeDelivery = previewStat{Value: fmt.Sprintf("%.1f%%", onTime), Caption: fmt.Sprintf("%d completed of %d closed trips", completed, closed), Delta: onTime}

	now := time.Now().UTC()
	firstDay := now.AddDate(0, 0, -6)
	for i := 0; i < 7; i++ {
		day := firstDay.AddDate(0, 0, i)
		var trips, hours int
		_ = a.db.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(SUM(GREATEST(EXTRACT(EPOCH FROM (COALESCE(completed_at, updated_at) - created_at)) / 3600, 0)) FILTER (WHERE status = 'Completed' AND COALESCE(completed_at, updated_at)::date = $1::date), 0)::int
			FROM trips
			WHERE created_at::date = $1::date OR (status = 'Completed' AND COALESCE(completed_at, updated_at)::date = $1::date)`, day.Format("2006-01-02")).Scan(&trips, &hours)
		util := 0
		if fleet > 0 {
			util = int(math.Min(100, math.Round(float64(trips)*100/float64(fleet))))
		}
		label := day.Format("Mon")
		out.Utilization = append(out.Utilization, previewDay{Label: label, Value: util})
		out.HoursOnRoad = append(out.HoursOnRoad, previewDay{Label: label, Value: hours})
	}

	var fuel, tolls, other, maintCost float64
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(SUM(cost) FILTER (WHERE type ILIKE 'fuel'),0) FROM expenses`).Scan(&fuel)
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(SUM(cost) FILTER (WHERE type ILIKE 'toll'),0) FROM expenses`).Scan(&tolls)
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(SUM(cost) FILTER (WHERE type NOT ILIKE 'fuel' AND type NOT ILIKE 'toll'),0) FROM expenses`).Scan(&other)
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(SUM(cost),0) FROM maintenance_logs`).Scan(&maintCost)
	total := fuel + tolls + other + maintCost
	out.CostTotal = formatPreviewMoney(total)
	if total <= 0 {
		out.CostBreakdown = []previewSegment{{Label: "No recorded spend", Value: 1}}
	} else {
		out.CostBreakdown = []previewSegment{
			{Label: "Fuel", Value: math.Round(fuel / total * 100)},
			{Label: "Tolls", Value: math.Round(tolls / total * 100)},
			{Label: "Other", Value: math.Round(other / total * 100)},
			{Label: "Maintenance", Value: math.Round(maintCost / total * 100)},
		}
	}

	var tripID int
	var origin, dest, vehicle, driver string
	var progress float64
	err := a.db.QueryRow(ctx, `
		SELECT t.id, t.source_name, t.destination_name, t.vehicle_reg, COALESCE(d.name, t.driver_license),
			COALESCE(t.planned_distance, 0)
		FROM trips t
		LEFT JOIN drivers d ON d.license_number = t.driver_license
		WHERE t.status = 'Dispatched'
		ORDER BY t.updated_at DESC
		LIMIT 1`).Scan(&tripID, &origin, &dest, &vehicle, &driver, &progress)
	if err == nil {
		out.Route = &previewRoute{
			Code:        fmt.Sprintf("TRIP-%d", tripID),
			Origin:      origin,
			Destination: dest,
			ETA:         "Live",
			Progress:    50,
			Stops: []previewStop{
				{Name: origin, Time: "Origin", Done: true},
				{Name: dest, Time: "Destination", Done: false},
			},
		}
		_ = vehicle
		_ = driver
	}

	rows, qerr := a.db.Query(ctx, `
		SELECT description, vehicle_reg, status, COALESCE(cost,0)
		FROM maintenance_logs
		WHERE status = 'Open'
		ORDER BY id DESC
		LIMIT 3`)
	if qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var desc, reg, status string
			var cost float64
			if rows.Scan(&desc, &reg, &status, &cost) == nil {
				priority := "medium"
				if cost >= 1000 {
					priority = "high"
				} else if cost > 0 && cost < 200 {
					priority = "low"
				}
				out.Maintenance = append(out.Maintenance, previewMaint{
					Task: desc, Vehicle: reg, Issue: status, Assignee: "Shop", Priority: priority,
				})
			}
		}
	}

	vrows, verr := a.db.Query(ctx, `
		SELECT v.registration_number, v.model, v.status, COALESCE(v.odometer,0),
			COALESCE((SELECT d.name FROM trips t JOIN drivers d ON d.license_number = t.driver_license WHERE t.vehicle_reg = v.registration_number AND t.status = 'Dispatched' LIMIT 1), 'Unassigned'),
			COALESCE((SELECT p.speed_kmh FROM vehicle_positions p WHERE p.vehicle_reg = v.registration_number ORDER BY p.recorded_at DESC LIMIT 1), 0),
			COALESCE((SELECT p.fuel_pct FROM vehicle_positions p WHERE p.vehicle_reg = v.registration_number ORDER BY p.recorded_at DESC LIMIT 1), 0),
			COALESCE((SELECT ROUND(p.latitude::numeric, 3)::text || ', ' || ROUND(p.longitude::numeric, 3)::text FROM vehicle_positions p WHERE p.vehicle_reg = v.registration_number ORDER BY p.recorded_at DESC LIMIT 1), v.status)
		FROM vehicles v
		WHERE v.is_active
		ORDER BY CASE WHEN v.status = 'On Trip' THEN 0 WHEN v.status = 'Available' THEN 1 ELSE 2 END, v.registration_number
		LIMIT 2`)
	if verr == nil {
		defer vrows.Close()
		for vrows.Next() {
			var plate, model, status, driverName, location string
			var odo, speed, fuel float64
			if vrows.Scan(&plate, &model, &status, &odo, &driverName, &speed, &fuel, &location) == nil {
				cardStatus := "idle"
				if status == "On Trip" {
					cardStatus = "moving"
				} else if status == "In Shop" {
					cardStatus = "service"
				}
				out.Vehicles = append(out.Vehicles, previewVehicle{
					Name: model, Plate: plate, Status: cardStatus, Speed: math.Round(speed), Fuel: int(math.Round(fuel)),
					Location: location, Driver: driverName,
				})
			}
		}
	}

	drows, derr := a.db.Query(ctx, `
		SELECT name, license_category, COALESCE(safety_score,0),
			COALESCE(history.trips, 0), COALESCE(history.hours, 0)
		FROM drivers d
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS trips,
				COALESCE(SUM(GREATEST(EXTRACT(EPOCH FROM (COALESCE(completed_at, updated_at) - created_at)) / 3600, 0)), 0)::int AS hours
			FROM trips WHERE driver_license = d.license_number AND status = 'Completed'
		) history ON true
		WHERE is_active
		ORDER BY (history.trips > 0) DESC, safety_score DESC NULLS LAST, d.license_number
		LIMIT 2`)
	if derr == nil {
		defer drows.Close()
		for drows.Next() {
			var name, category string
			var score float64
			var trips, hours int
			if drows.Scan(&name, &category, &score, &trips, &hours) == nil {
				out.Drivers = append(out.Drivers, previewDriver{
					Name: name, Role: category, Score: int(math.Round(score)), Hours: hours, Trips: trips,
				})
			}
		}
	}

	if out.Route != nil {
		out.Alerts = append(out.Alerts, previewAlert{
			Severity: "info",
			Title:    "Dispatched trip in progress",
			Detail:   fmt.Sprintf("%s is moving from %s to %s.", out.Route.Code, out.Route.Origin, out.Route.Destination),
			Vehicle:  out.VehiclesFirstPlate(),
			Time:     "live",
		})
	}
	if len(out.Maintenance) > 0 {
		item := out.Maintenance[0]
		out.Alerts = append(out.Alerts, previewAlert{
			Severity: "warning",
			Title:    item.Task,
			Detail:   item.Vehicle + " · " + item.Issue,
			Vehicle:  item.Vehicle,
			Time:     "open",
		})
	}

	var avgSafety float64
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(AVG(safety_score),0) FROM drivers WHERE is_active`).Scan(&avgSafety)
	out.SafetyIndex = previewStat{Value: fmt.Sprintf("%.1f", avgSafety), Caption: "Average driver safety score", Delta: avgSafety}

	var distance float64
	_ = a.db.QueryRow(ctx, `SELECT COALESCE(SUM(COALESCE(final_odometer - start_odometer, planned_distance)),0) FROM trips WHERE status = 'Completed'`).Scan(&distance)
	out.CarbonSaved = previewStat{Value: fmt.Sprintf("%.1f km", distance), Caption: "Completed trip distance on record", Delta: distance}

	httpx.WriteJSON(w, http.StatusOK, out)
}

func (p publicOpsPreview) VehiclesFirstPlate() string {
	if len(p.Vehicles) == 0 {
		return "Fleet"
	}
	return p.Vehicles[0].Plate
}

func formatPreviewMoney(total float64) string {
	if total >= 1000 {
		return fmt.Sprintf("$%.1fk", total/1000)
	}
	return fmt.Sprintf("$%.0f", total)
}
