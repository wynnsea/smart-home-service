package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"smart_home_service/internal/httpapi"
	"smart_home_service/internal/models"
	"smart_home_service/internal/mqtt"
	"smart_home_service/internal/store"
	"smart_home_service/internal/ws"
)

func setupTestServer(t *testing.T, token string) http.Handler {
	t.Helper()
	st, err := store.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	hub := ws.NewHub()
	return httpapi.NewServer(st, mqtt.NoOpPublisher{}, hub, token)
}

func TestHealthAndRoomsSeed(t *testing.T) {
	srv := setupTestServer(t, "")

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body struct {
		Rooms []models.Room `json:"rooms"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode rooms: %v", err)
	}
	if len(body.Rooms) != 6 {
		t.Fatalf("expected 6 rooms, got %d", len(body.Rooms))
	}
	if body.Rooms[1].Nama != "Kamar 1" {
		t.Fatalf("expected second room Kamar 1, got %q", body.Rooms[1].Nama)
	}
}

func TestToggleControlSceneAndNotifications(t *testing.T) {
	srv := setupTestServer(t, "secret-token")

	// Unauthorized without bearer token
	req := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Toggle Kipas Angin Ruang Tamu -> ON
	payload := bytes.NewBufferString(`{"isOn":true}`)
	req = httptest.NewRequest(http.MethodPost, "/api/devices/rt-kipas/toggle", payload)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("toggle expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var dev models.Device
	if err := json.NewDecoder(rec.Body).Decode(&dev); err != nil {
		t.Fatalf("decode device: %v", err)
	}
	if !dev.IsOn {
		t.Fatal("expected rt-kipas to be ON")
	}

	// Control Kipas speed & mode
	ctrl := bytes.NewBufferString(`{"speed":5,"mode":"ayun"}`)
	req = httptest.NewRequest(http.MethodPatch, "/api/devices/rt-kipas/control", ctrl)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("control expected 200, got %d", rec.Code)
	}
	if err := json.NewDecoder(rec.Body).Decode(&dev); err != nil {
		t.Fatalf("decode controlled device: %v", err)
	}
	if dev.Speed != 5 || dev.Mode != "ayun" {
		t.Fatalf("unexpected speed/mode: %d %s", dev.Speed, dev.Mode)
	}

	// Verify automatic notification created
	req = httptest.NewRequest(http.MethodGet, "/api/notifications", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("notifications expected 200, got %d", rec.Code)
	}
	var notifBody struct {
		Notifications []models.NotificationItem `json:"notifications"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&notifBody); err != nil {
		t.Fatalf("decode notifications: %v", err)
	}
	if len(notifBody.Notifications) == 0 || notifBody.Notifications[0].Title != "Kipas Angin Dinyalakan" {
		t.Fatalf("expected automatic notification first, got %+v", notifBody.Notifications)
	}

	// Apply scene pergi
	req = httptest.NewRequest(http.MethodPost, "/api/scenes/pergi", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("scene expected 200, got %d", rec.Code)
	}

	// Statistics bulan
	req = httptest.NewRequest(http.MethodGet, "/api/statistics?period=bulan", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats expected 200, got %d", rec.Code)
	}
	var stats models.EnergyStats
	if err := json.NewDecoder(rec.Body).Decode(&stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if stats.TotalKwh != 172.5 || len(stats.RoomBreakdowns) != 6 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
