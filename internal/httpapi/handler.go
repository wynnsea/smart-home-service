package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"smart_home_service/internal/mqtt"
	"smart_home_service/internal/store"
	"smart_home_service/internal/ws"
)

type Server struct {
	store     *store.SQLiteStore
	publisher mqtt.Publisher
	hub       *ws.Hub
	apiToken  string
}

func NewServer(st *store.SQLiteStore, pub mqtt.Publisher, hub *ws.Hub, apiToken string) http.Handler {
	s := &Server{
		store:     st,
		publisher: pub,
		hub:       hub,
		apiToken:  apiToken,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /api/profile", s.handleGetProfile)
	mux.HandleFunc("GET /api/rooms", s.handleGetRooms)
	mux.HandleFunc("POST /api/devices/{id}/toggle", s.handleToggleDevice)
	mux.HandleFunc("PATCH /api/devices/{id}/control", s.handleControlDevice)
	mux.HandleFunc("GET /api/energy", s.handleGetEnergy)
	mux.HandleFunc("GET /api/statistics", s.handleGetStatistics)
	mux.HandleFunc("GET /api/notifications", s.handleGetNotifications)
	mux.HandleFunc("POST /api/notifications/{id}/read", s.handleMarkNotificationRead)
	mux.HandleFunc("POST /api/notifications/read-all", s.handleMarkAllNotificationsRead)
	mux.HandleFunc("DELETE /api/notifications/{id}", s.handleDeleteNotification)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PATCH /api/settings", s.handleUpdateSettings)
	mux.HandleFunc("POST /api/scenes/{scene}", s.handleApplyScene)
	mux.HandleFunc("POST /api/schedules/{id}/toggle", s.handleToggleSchedule)
	mux.HandleFunc("GET /ws", s.hub.ServeWS)

	return s.loggingMiddleware(s.corsMiddleware(s.authMiddleware(mux)))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"service":       "smart_home_service",
		"mqttConnected": s.publisher.IsConnected(),
	})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	profile, err := s.store.GetUserProfile(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) handleGetRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := s.store.GetRooms(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": rooms})
}

func (s *Server) handleToggleDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		IsOn *bool `json:"isOn"`
	}
	if err := decodeOptionalJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	device, err := s.store.ToggleDevice(r.Context(), id, body.IsOn)
	if err != nil {
		writeStoreError(w, err)
		return
	}

	if err := s.publisher.PublishDeviceCommand(device); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	stateText := "OFF"
	if device.IsOn {
		stateText = "ON"
	}
	log.Printf("[DEVICE] %s (%s) -> %s (topic: %s)", device.ID, device.Nama, stateText, device.MQTTTopic)
	s.hub.Broadcast("device.updated", device)

	settings, err := s.store.GetSettings(r.Context())
	if err == nil && settings.SmartNotifications {
		statusWord := "Dimatikan"
		stateWord := "mati"
		if device.IsOn {
			statusWord = "Dinyalakan"
			stateWord = "menyala"
		}
		if notif, err := s.store.AddNotification(
			r.Context(),
			device.Nama+" "+statusWord,
			device.Nama+" sekarang "+stateWord+".",
			"perangkat",
		); err == nil {
			s.hub.Broadcast("notification.created", notif)
		}
	}

	writeJSON(w, http.StatusOK, device)
}

func (s *Server) handleControlDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		IsOn  *bool   `json:"isOn"`
		Speed *int    `json:"speed"`
		Mode  *string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	device, err := s.store.UpdateDeviceControl(r.Context(), id, body.IsOn, body.Speed, body.Mode)
	if err != nil {
		writeStoreError(w, err)
		return
	}

	if err := s.publisher.PublishDeviceCommand(device); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	log.Printf("[CONTROL] %s (%s) -> isOn=%v speed=%d mode=%s", device.ID, device.Nama, device.IsOn, device.Speed, device.Mode)
	s.hub.Broadcast("device.updated", device)
	writeJSON(w, http.StatusOK, device)
}

func (s *Server) handleGetEnergy(w http.ResponseWriter, r *http.Request) {
	energy, err := s.store.GetEnergyUsage(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, energy)
}

func (s *Server) handleGetStatistics(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "minggu"
	}
	stats, err := s.store.GetStatistics(r.Context(), period)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleGetNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GetNotifications(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": items})
}

func (s *Server) handleMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.MarkNotificationRead(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkAllNotificationsRead(r.Context()); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteNotification(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteNotification(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SmartNotifications *bool `json:"smartNotifications"`
		AutoEcoMode        *bool `json:"autoEcoMode"`
		FingerprintLock    *bool `json:"fingerprintLock"`
		AutoSync           *bool `json:"autoSync"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	settings, err := s.store.UpdateSettings(
		r.Context(),
		body.SmartNotifications,
		body.AutoEcoMode,
		body.FingerprintLock,
		body.AutoSync,
	)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.hub.Broadcast("settings.updated", settings)
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleApplyScene(w http.ResponseWriter, r *http.Request) {
	scene := r.PathValue("scene")
	devices, err := s.store.ApplyScene(r.Context(), scene)
	if err != nil {
		writeStoreError(w, err)
		return
	}

	for _, dev := range devices {
		_ = s.publisher.PublishDeviceCommand(dev)
		s.hub.Broadcast("device.updated", dev)
	}
	log.Printf("[SCENE] %s diaktifkan (%d perangkat)", scene, len(devices))

	settings, err := s.store.GetSettings(r.Context())
	if err == nil && settings.SmartNotifications {
		if notif, err := s.store.AddNotification(
			r.Context(),
			"Skenario "+strings.ToUpper(scene[:1])+scene[1:]+" Aktif",
			"Seluruh perangkat disesuaikan ke mode "+scene+".",
			"perangkat",
		); err == nil {
			s.hub.Broadcast("notification.created", notif)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"scene":   scene,
		"devices": devices,
	})
}

func (s *Server) handleToggleSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		IsActive *bool `json:"isActive"`
	}
	if err := decodeOptionalJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	schedule, err := s.store.ToggleSchedule(r.Context(), id, body.IsActive)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	log.Printf("[SCHEDULE] %s (%s) -> isActive=%v", schedule.ID, schedule.Title, schedule.IsActive)
	s.hub.Broadcast("schedule.updated", schedule)
	writeJSON(w, http.StatusOK, schedule)
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			log.Printf("[WS] %s %s", r.Method, r.URL.Path)
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("[HTTP] %s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.apiToken == "" || r.URL.Path == "/health" || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		token := ""
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		} else if r.URL.Path == "/ws" {
			token = r.URL.Query().Get("token")
		}

		if subtle.ConstantTimeCompare([]byte(token), []byte(s.apiToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeOptionalJSON(body io.ReadCloser, dst any) error {
	if body == nil {
		return nil
	}
	err := json.NewDecoder(body).Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
