package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"smart_home_service/internal/models"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Keep a single connection for in-memory SQLite and safe serialized writes.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	if dbPath != ":memory:" {
		if _, err := db.Exec(`PRAGMA journal_mode = WAL;`); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("enable WAL: %w", err)
		}
	}

	s := &SQLiteStore{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.seedIfEmpty(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS rooms (
	id TEXT PRIMARY KEY,
	nama TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS devices (
	id TEXT PRIMARY KEY,
	room_id TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	nama TEXT NOT NULL,
	jumlah TEXT NOT NULL,
	type TEXT NOT NULL,
	is_on INTEGER NOT NULL DEFAULT 0,
	favorit INTEGER NOT NULL DEFAULT 0,
	speed INTEGER NOT NULL DEFAULT 3,
	mode TEXT NOT NULL DEFAULT 'otomatis',
	is_online INTEGER NOT NULL DEFAULT 1,
	mqtt_topic TEXT NOT NULL UNIQUE,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notifications (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	message TEXT NOT NULL,
	time_ago TEXT NOT NULL,
	category TEXT NOT NULL,
	is_read INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS schedules (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	time_label TEXT NOT NULL,
	description TEXT NOT NULL,
	is_active INTEGER NOT NULL DEFAULT 0,
	last_ran_date TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	user_name TEXT NOT NULL,
	user_initials TEXT NOT NULL,
	active_scene TEXT NOT NULL,
	smart_notifications INTEGER NOT NULL DEFAULT 1,
	auto_eco_mode INTEGER NOT NULL DEFAULT 1,
	fingerprint_lock INTEGER NOT NULL DEFAULT 1,
	auto_sync INTEGER NOT NULL DEFAULT 1
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}

func (s *SQLiteStore) seedIfEmpty() error {
	var roomCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&roomCount); err != nil {
		return fmt.Errorf("check rooms seed: %w", err)
	}
	if roomCount > 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	nowISO := time.Now().UTC().Format(time.RFC3339)

	rooms := []struct {
		id    string
		nama  string
		order int
	}{
		{"ruang-tamu", "Ruang Tamu", 1},
		{"kamar-1", "Kamar 1", 2},
		{"kamar-2", "Kamar 2", 3},
		{"teras", "Teras", 4},
		{"dapur", "Dapur", 5},
		{"kamar-mandi", "Kamar Mandi", 6},
	}
	for _, r := range rooms {
		if _, err := tx.Exec(
			`INSERT INTO rooms (id, nama, sort_order) VALUES (?, ?, ?)`,
			r.id, r.nama, r.order,
		); err != nil {
			return fmt.Errorf("seed room %s: %w", r.id, err)
		}
	}

	devices := []models.Device{
		{
			ID: "rt-lampu", RoomID: "ruang-tamu", Nama: "Lampu", Jumlah: "1 lampu",
			Type: "lampu", IsOn: true, Favorit: true, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/ruang-tamu/lampu", UpdatedAt: nowISO,
		},
		{
			ID: "rt-kipas", RoomID: "ruang-tamu", Nama: "Kipas Angin", Jumlah: "1 perangkat",
			Type: "kipas", IsOn: false, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/ruang-tamu/kipas", UpdatedAt: nowISO,
		},
		{
			ID: "k1-lampu", RoomID: "kamar-1", Nama: "Lampu", Jumlah: "1 lampu",
			Type: "lampu", IsOn: true, Favorit: true, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-1/lampu", UpdatedAt: nowISO,
		},
		{
			ID: "k1-tumblr", RoomID: "kamar-1", Nama: "Lampu Tumblr", Jumlah: "1 lampu",
			Type: "lampuTumblr", IsOn: true, Favorit: true, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-1/tumblr", UpdatedAt: nowISO,
		},
		{
			ID: "k1-kipas", RoomID: "kamar-1", Nama: "Kipas Angin", Jumlah: "1 perangkat",
			Type: "kipas", IsOn: false, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-1/kipas", UpdatedAt: nowISO,
		},
		{
			ID: "k2-lampu", RoomID: "kamar-2", Nama: "Lampu", Jumlah: "1 lampu",
			Type: "lampu", IsOn: false, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-2/lampu", UpdatedAt: nowISO,
		},
		{
			ID: "k2-kipas", RoomID: "kamar-2", Nama: "Kipas Angin", Jumlah: "1 perangkat",
			Type: "kipas", IsOn: false, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-2/kipas", UpdatedAt: nowISO,
		},
		{
			ID: "tr-lampu-1", RoomID: "teras", Nama: "Lampu Teras 1", Jumlah: "1 lampu",
			Type: "lampu", IsOn: true, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/teras/lampu-1", UpdatedAt: nowISO,
		},
		{
			ID: "tr-lampu-2", RoomID: "teras", Nama: "Lampu Teras 2", Jumlah: "1 lampu",
			Type: "lampu", IsOn: true, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/teras/lampu-2", UpdatedAt: nowISO,
		},
		{
			ID: "dp-lampu", RoomID: "dapur", Nama: "Lampu Dapur", Jumlah: "1 lampu",
			Type: "lampu", IsOn: true, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/dapur/lampu", UpdatedAt: nowISO,
		},
		{
			ID: "km-lampu", RoomID: "kamar-mandi", Nama: "Lampu Kamar Mandi", Jumlah: "1 lampu",
			Type: "lampu", IsOn: false, Favorit: false, Speed: 3, Mode: "otomatis",
			IsOnline: true, MQTTTopic: "smarthome/kamar-mandi/lampu", UpdatedAt: nowISO,
		},
	}

	for _, d := range devices {
		if _, err := tx.Exec(
			`INSERT INTO devices (id, room_id, nama, jumlah, type, is_on, favorit, speed, mode, is_online, mqtt_topic, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.ID, d.RoomID, d.Nama, d.Jumlah, d.Type, boolToInt(d.IsOn), boolToInt(d.Favorit),
			d.Speed, d.Mode, boolToInt(d.IsOnline), d.MQTTTopic, d.UpdatedAt,
		); err != nil {
			return fmt.Errorf("seed device %s: %w", d.ID, err)
		}
	}

	nowUnix := time.Now().Unix()
	notifs := []struct {
		item      models.NotificationItem
		createdAt int64
	}{
		{
			models.NotificationItem{
				ID: "notif-1", Title: "Hemat Energi 15%",
				Message:  "Pemakaian listrik rumah minggu ini lebih efisien (42.6 kWh).",
				TimeAgo:  "5 menit lalu", Category: "energi", IsRead: false,
			},
			nowUnix - 300,
		},
		{
			models.NotificationItem{
				ID: "notif-2", Title: "Lampu Tumblr Menyala",
				Message:  "Lampu Tumblr di Kamar 1 aktif sesuai jadwal malam.",
				TimeAgo:  "24 menit lalu", Category: "perangkat", IsRead: false,
			},
			nowUnix - 1440,
		},
		{
			models.NotificationItem{
				ID: "notif-3", Title: "Lampu Teras 1 & 2 Aktif",
				Message:  "Kedua lampu teras menyala otomatis untuk penerangan keamanan rumah.",
				TimeAgo:  "1 jam lalu", Category: "keamanan", IsRead: false,
			},
			nowUnix - 3600,
		},
		{
			models.NotificationItem{
				ID: "notif-4", Title: "Kipas Angin Ruang Tamu",
				Message:  "Kipas Angin Ruang Tamu dimatikan otomatis setelah ruangan kosong.",
				TimeAgo:  "3 jam lalu", Category: "perangkat", IsRead: true,
			},
			nowUnix - 10800,
		},
		{
			models.NotificationItem{
				ID: "notif-5", Title: "Lampu Dapur Aktif",
				Message:  "Lampu Dapur menyala sejak pukul 17.45 — target harian tetap hemat.",
				TimeAgo:  "Kemarin", Category: "energi", IsRead: true,
			},
			nowUnix - 86400,
		},
	}

	for _, n := range notifs {
		if _, err := tx.Exec(
			`INSERT INTO notifications (id, title, message, time_ago, category, is_read, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			n.item.ID, n.item.Title, n.item.Message, n.item.TimeAgo, n.item.Category, boolToInt(n.item.IsRead), n.createdAt,
		); err != nil {
			return fmt.Errorf("seed notification %s: %w", n.item.ID, err)
		}
	}

	schedules := []models.SmartSchedule{
		{
			ID: "sch-1", Title: "Matikan Lampu Teras", TimeLabel: "06.00",
			Description: "Matikan Lampu Teras 1 & 2 otomatis saat pagi", IsActive: true,
		},
		{
			ID: "sch-2", Title: "Nyalakan Lampu Teras", TimeLabel: "18.00",
			Description: "Nyalakan Lampu Teras 1 & 2 saat matahari terbenam", IsActive: true,
		},
		{
			ID: "sch-3", Title: "Mode Tidur Kamar 1", TimeLabel: "22.30",
			Description: "Nyalakan Lampu Tumblr & Kipas Angin level tenang", IsActive: false,
		},
	}
	for _, sc := range schedules {
		if _, err := tx.Exec(
			`INSERT INTO schedules (id, title, time_label, description, is_active, last_ran_date)
			 VALUES (?, ?, ?, ?, ?, '')`,
			sc.ID, sc.Title, sc.TimeLabel, sc.Description, boolToInt(sc.IsActive),
		); err != nil {
			return fmt.Errorf("seed schedule %s: %w", sc.ID, err)
		}
	}

	if _, err := tx.Exec(
		`INSERT INTO settings (id, user_name, user_initials, active_scene, smart_notifications, auto_eco_mode, fingerprint_lock, auto_sync)
		 VALUES (1, 'wynnsea', 'W', 'santai', 1, 1, 1, 1)`,
	); err != nil {
		return fmt.Errorf("seed settings: %w", err)
	}

	return tx.Commit()
}

func (s *SQLiteStore) GetUserProfile(ctx context.Context) (models.UserProfile, error) {
	var profile models.UserProfile
	err := s.db.QueryRowContext(ctx, `SELECT user_name, user_initials FROM settings WHERE id = 1`).
		Scan(&profile.Name, &profile.Initials)
	if err != nil {
		return models.UserProfile{}, err
	}
	return profile, nil
}

func (s *SQLiteStore) GetRooms(ctx context.Context) ([]models.Room, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, nama FROM rooms ORDER BY sort_order ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	rooms := make([]models.Room, 0, 6)
	roomIndex := make(map[string]int, 6)
	for rows.Next() {
		var r models.Room
		if err := rows.Scan(&r.ID, &r.Nama); err != nil {
			return nil, err
		}
		r.Devices = []models.Device{}
		roomIndex[r.ID] = len(rooms)
		rooms = append(rooms, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	dRows, err := s.db.QueryContext(
		ctx,
		`SELECT id, room_id, nama, jumlah, type, is_on, favorit, speed, mode, is_online, mqtt_topic, updated_at
		 FROM devices ORDER BY rowid ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dRows.Close() }()

	for dRows.Next() {
		d, err := scanDevice(dRows)
		if err != nil {
			return nil, err
		}
		if idx, ok := roomIndex[d.RoomID]; ok {
			rooms[idx].Devices = append(rooms[idx].Devices, d)
		}
	}
	return rooms, dRows.Err()
}

func (s *SQLiteStore) GetDevice(ctx context.Context, id string) (models.Device, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, room_id, nama, jumlah, type, is_on, favorit, speed, mode, is_online, mqtt_topic, updated_at
		 FROM devices WHERE id = ?`,
		id,
	)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Device{}, ErrNotFound
	}
	return d, err
}

func (s *SQLiteStore) GetDeviceByTopic(ctx context.Context, topic string) (models.Device, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, room_id, nama, jumlah, type, is_on, favorit, speed, mode, is_online, mqtt_topic, updated_at
		 FROM devices WHERE mqtt_topic = ?`,
		topic,
	)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Device{}, ErrNotFound
	}
	return d, err
}

func (s *SQLiteStore) ToggleDevice(ctx context.Context, id string, isOn *bool) (models.Device, error) {
	current, err := s.GetDevice(ctx, id)
	if err != nil {
		return models.Device{}, err
	}
	nextOn := !current.IsOn
	if isOn != nil {
		nextOn = *isOn
	}
	nowISO := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE devices SET is_on = ?, is_online = 1, updated_at = ? WHERE id = ?`,
		boolToInt(nextOn), nowISO, id,
	); err != nil {
		return models.Device{}, err
	}
	current.IsOn = nextOn
	current.IsOnline = true
	current.UpdatedAt = nowISO
	return current, nil
}

func (s *SQLiteStore) UpdateDeviceControl(
	ctx context.Context,
	id string,
	isOn *bool,
	speed *int,
	mode *string,
) (models.Device, error) {
	current, err := s.GetDevice(ctx, id)
	if err != nil {
		return models.Device{}, err
	}
	if isOn != nil {
		current.IsOn = *isOn
	}
	if speed != nil {
		clamped := *speed
		if clamped < 1 {
			clamped = 1
		} else if clamped > 5 {
			clamped = 5
		}
		current.Speed = clamped
	}
	if mode != nil {
		if *mode != "otomatis" && *mode != "ayun" {
			return models.Device{}, fmt.Errorf("%w: mode harus otomatis atau ayun", ErrInvalidInput)
		}
		current.Mode = *mode
	}
	current.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE devices SET is_on = ?, speed = ?, mode = ?, updated_at = ? WHERE id = ?`,
		boolToInt(current.IsOn), current.Speed, current.Mode, current.UpdatedAt, id,
	); err != nil {
		return models.Device{}, err
	}
	return current, nil
}

func (s *SQLiteStore) SetDeviceOnline(ctx context.Context, topic string, online bool) (models.Device, error) {
	current, err := s.GetDeviceByTopic(ctx, topic)
	if err != nil {
		return models.Device{}, err
	}
	nowISO := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE devices SET is_online = ?, updated_at = ? WHERE id = ?`,
		boolToInt(online), nowISO, current.ID,
	); err != nil {
		return models.Device{}, err
	}
	current.IsOnline = online
	current.UpdatedAt = nowISO
	return current, nil
}

func (s *SQLiteStore) ApplyScene(ctx context.Context, scene string) ([]models.Device, error) {
	switch scene {
	case "santai", "tidur", "pergi", "hemat":
	default:
		return nil, fmt.Errorf("%w: scene tidak dikenal", ErrInvalidInput)
	}

	rooms, err := s.GetRooms(ctx)
	if err != nil {
		return nil, err
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	updated := make([]models.Device, 0, 11)
	for _, r := range rooms {
		for _, d := range r.Devices {
			nextOn := sceneDeviceState(scene, d.ID)
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE devices SET is_on = ?, updated_at = ? WHERE id = ?`,
				boolToInt(nextOn), nowISO, d.ID,
			); err != nil {
				return nil, err
			}
			d.IsOn = nextOn
			d.UpdatedAt = nowISO
			updated = append(updated, d)
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE settings SET active_scene = ? WHERE id = 1`, scene); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func sceneDeviceState(scene, deviceID string) bool {
	switch scene {
	case "pergi":
		return deviceID == "tr-lampu-1"
	case "tidur":
		return deviceID == "k1-tumblr" || deviceID == "k1-kipas" || deviceID == "tr-lampu-1"
	case "hemat":
		return deviceID == "rt-lampu" || deviceID == "k1-tumblr"
	default: // santai
		return deviceID == "rt-lampu" ||
			deviceID == "rt-kipas" ||
			deviceID == "k1-tumblr" ||
			deviceID == "k1-kipas" ||
			deviceID == "tr-lampu-1"
	}
}

func (s *SQLiteStore) GetEnergyUsage(ctx context.Context) (models.EnergyUsage, error) {
	return models.EnergyUsage{
		Date:           time.Now().UTC().Format(time.RFC3339),
		Kwh:            42.6,
		ComparisonText: "15% lebih rendah dari kemarin",
	}, nil
}

func (s *SQLiteStore) GetStatistics(ctx context.Context, period string) (models.EnergyStats, error) {
	rooms, err := s.GetRooms(ctx)
	if err != nil {
		return models.EnergyStats{}, err
	}
	activeByName := make(map[string]int, len(rooms))
	for _, r := range rooms {
		count := 0
		for _, d := range r.Devices {
			if d.IsOn {
				count++
			}
		}
		activeByName[r.Nama] = count
	}

	var stats models.EnergyStats
	switch period {
	case "hari":
		stats = models.EnergyStats{
			Period: "hari", TotalKwh: 6.4, EstimatedCostRp: 9600, SavingPercent: 15,
			Points: []models.EnergyBarPoint{
				{Label: "04", Kwh: 0.7, CostRp: 1050},
				{Label: "08", Kwh: 0.9, CostRp: 1350},
				{Label: "12", Kwh: 1.4, CostRp: 2100},
				{Label: "16", Kwh: 1.1, CostRp: 1650},
				{Label: "20", Kwh: 1.7, CostRp: 2550},
				{Label: "24", Kwh: 0.6, CostRp: 900},
			},
			RoomBreakdowns: []models.RoomEnergyBreakdown{
				{RoomName: "Ruang Tamu", Kwh: 1.8, Percentage: 0.28},
				{RoomName: "Kamar 1", Kwh: 1.9, Percentage: 0.30},
				{RoomName: "Kamar 2", Kwh: 0.8, Percentage: 0.13},
				{RoomName: "Teras", Kwh: 1.0, Percentage: 0.16},
				{RoomName: "Dapur", Kwh: 0.6, Percentage: 0.09},
				{RoomName: "Kamar Mandi", Kwh: 0.3, Percentage: 0.04},
			},
		}
	case "bulan":
		stats = models.EnergyStats{
			Period: "bulan", TotalKwh: 172.5, EstimatedCostRp: 258750, SavingPercent: 19,
			Points: []models.EnergyBarPoint{
				{Label: "M1", Kwh: 44.8, CostRp: 67200},
				{Label: "M2", Kwh: 41.9, CostRp: 62850},
				{Label: "M3", Kwh: 46.2, CostRp: 69300},
				{Label: "M4", Kwh: 39.6, CostRp: 59400},
			},
			RoomBreakdowns: []models.RoomEnergyBreakdown{
				{RoomName: "Ruang Tamu", Kwh: 48.3, Percentage: 0.28},
				{RoomName: "Kamar 1", Kwh: 51.8, Percentage: 0.30},
				{RoomName: "Kamar 2", Kwh: 22.4, Percentage: 0.13},
				{RoomName: "Teras", Kwh: 27.6, Percentage: 0.16},
				{RoomName: "Dapur", Kwh: 15.5, Percentage: 0.09},
				{RoomName: "Kamar Mandi", Kwh: 6.9, Percentage: 0.04},
			},
		}
	default:
		stats = models.EnergyStats{
			Period: "minggu", TotalKwh: 42.6, EstimatedCostRp: 63900, SavingPercent: 15,
			Points: []models.EnergyBarPoint{
				{Label: "Sen", Kwh: 5.6, CostRp: 8400},
				{Label: "Sel", Kwh: 6.1, CostRp: 9150},
				{Label: "Rab", Kwh: 5.4, CostRp: 8100},
				{Label: "Kam", Kwh: 7.2, CostRp: 10800},
				{Label: "Jum", Kwh: 6.4, CostRp: 9600},
				{Label: "Sab", Kwh: 6.8, CostRp: 10200},
				{Label: "Min", Kwh: 5.1, CostRp: 7650},
			},
			RoomBreakdowns: []models.RoomEnergyBreakdown{
				{RoomName: "Ruang Tamu", Kwh: 11.9, Percentage: 0.28},
				{RoomName: "Kamar 1", Kwh: 12.8, Percentage: 0.30},
				{RoomName: "Kamar 2", Kwh: 5.5, Percentage: 0.13},
				{RoomName: "Teras", Kwh: 6.8, Percentage: 0.16},
				{RoomName: "Dapur", Kwh: 3.8, Percentage: 0.09},
				{RoomName: "Kamar Mandi", Kwh: 1.8, Percentage: 0.04},
			},
		}
	}

	for i := range stats.RoomBreakdowns {
		stats.RoomBreakdowns[i].ActiveDevices = activeByName[stats.RoomBreakdowns[i].RoomName]
	}
	return stats, nil
}

func (s *SQLiteStore) GetNotifications(ctx context.Context) ([]models.NotificationItem, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, title, message, time_ago, category, is_read FROM notifications ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]models.NotificationItem, 0)
	for rows.Next() {
		var item models.NotificationItem
		var isRead int
		if err := rows.Scan(&item.ID, &item.Title, &item.Message, &item.TimeAgo, &item.Category, &isRead); err != nil {
			return nil, err
		}
		item.IsRead = isRead == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) AddNotification(ctx context.Context, title, message, category string) (models.NotificationItem, error) {
	now := time.Now()
	item := models.NotificationItem{
		ID:       fmt.Sprintf("notif-%d", now.UnixNano()),
		Title:    title,
		Message:  message,
		TimeAgo:  "Baru saja",
		Category: category,
		IsRead:   false,
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO notifications (id, title, message, time_ago, category, is_read, created_at) VALUES (?, ?, ?, ?, ?, 0, ?)`,
		item.ID, item.Title, item.Message, item.TimeAgo, item.Category, now.UnixNano(),
	)
	if err != nil {
		return models.NotificationItem{}, err
	}
	return item, nil
}

func (s *SQLiteStore) MarkNotificationRead(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notifications SET is_read = 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (s *SQLiteStore) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET is_read = 1`)
	return err
}

func (s *SQLiteStore) DeleteNotification(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notifications WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (s *SQLiteStore) GetSettings(ctx context.Context) (models.SmartSettings, error) {
	var out models.SmartSettings
	var smartNotif, autoEco, fpLock, autoSync int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT active_scene, smart_notifications, auto_eco_mode, fingerprint_lock, auto_sync FROM settings WHERE id = 1`,
	).Scan(&out.ActiveScene, &smartNotif, &autoEco, &fpLock, &autoSync)
	if err != nil {
		return models.SmartSettings{}, err
	}
	out.SmartNotifications = smartNotif == 1
	out.AutoEcoMode = autoEco == 1
	out.FingerprintLock = fpLock == 1
	out.AutoSync = autoSync == 1

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, title, time_label, description, is_active FROM schedules ORDER BY time_label ASC`,
	)
	if err != nil {
		return models.SmartSettings{}, err
	}
	defer func() { _ = rows.Close() }()

	out.Schedules = []models.SmartSchedule{}
	for rows.Next() {
		var sc models.SmartSchedule
		var active int
		if err := rows.Scan(&sc.ID, &sc.Title, &sc.TimeLabel, &sc.Description, &active); err != nil {
			return models.SmartSettings{}, err
		}
		sc.IsActive = active == 1
		out.Schedules = append(out.Schedules, sc)
	}
	if err := rows.Err(); err != nil {
		return models.SmartSettings{}, err
	}

	out.Members = []models.HomeMember{
		{Name: "wynnsea", Role: "Pemilik Rumah", Initials: "W"},
		{Name: "Nadia", Role: "Anggota Keluarga", Initials: "N"},
		{Name: "Raka", Role: "Akses Tamu", Initials: "R"},
	}
	return out, nil
}

func (s *SQLiteStore) UpdateSettings(
	ctx context.Context,
	smartNotifications, autoEcoMode, fingerprintLock, autoSync *bool,
) (models.SmartSettings, error) {
	current, err := s.GetSettings(ctx)
	if err != nil {
		return models.SmartSettings{}, err
	}
	if smartNotifications != nil {
		current.SmartNotifications = *smartNotifications
	}
	if autoEcoMode != nil {
		current.AutoEcoMode = *autoEcoMode
	}
	if fingerprintLock != nil {
		current.FingerprintLock = *fingerprintLock
	}
	if autoSync != nil {
		current.AutoSync = *autoSync
	}

	_, err = s.db.ExecContext(
		ctx,
		`UPDATE settings SET smart_notifications = ?, auto_eco_mode = ?, fingerprint_lock = ?, auto_sync = ? WHERE id = 1`,
		boolToInt(current.SmartNotifications),
		boolToInt(current.AutoEcoMode),
		boolToInt(current.FingerprintLock),
		boolToInt(current.AutoSync),
	)
	if err != nil {
		return models.SmartSettings{}, err
	}
	return s.GetSettings(ctx)
}

func (s *SQLiteStore) ToggleSchedule(ctx context.Context, id string, active *bool) (models.SmartSchedule, error) {
	var sc models.SmartSchedule
	var currentActive int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, title, time_label, description, is_active FROM schedules WHERE id = ?`,
		id,
	).Scan(&sc.ID, &sc.Title, &sc.TimeLabel, &sc.Description, &currentActive)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SmartSchedule{}, ErrNotFound
	}
	if err != nil {
		return models.SmartSchedule{}, err
	}

	nextActive := currentActive == 0
	if active != nil {
		nextActive = *active
	}
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE schedules SET is_active = ? WHERE id = ?`,
		boolToInt(nextActive), id,
	); err != nil {
		return models.SmartSchedule{}, err
	}
	sc.IsActive = nextActive
	return sc, nil
}

func (s *SQLiteStore) GetActiveSchedulesDue(ctx context.Context, hhmm, todayDate string) ([]models.SmartSchedule, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, title, time_label, description, is_active
		 FROM schedules
		 WHERE is_active = 1 AND time_label = ? AND last_ran_date != ?`,
		hhmm, todayDate,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []models.SmartSchedule
	for rows.Next() {
		var sc models.SmartSchedule
		var active int
		if err := rows.Scan(&sc.ID, &sc.Title, &sc.TimeLabel, &sc.Description, &active); err != nil {
			return nil, err
		}
		sc.IsActive = active == 1
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) MarkScheduleRan(ctx context.Context, id, todayDate string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE schedules SET last_ran_date = ? WHERE id = ?`, todayDate, id)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDevice(rs rowScanner) (models.Device, error) {
	var d models.Device
	var isOn, favorit, isOnline int
	err := rs.Scan(
		&d.ID, &d.RoomID, &d.Nama, &d.Jumlah, &d.Type,
		&isOn, &favorit, &d.Speed, &d.Mode, &isOnline, &d.MQTTTopic, &d.UpdatedAt,
	)
	if err != nil {
		return models.Device{}, err
	}
	d.IsOn = isOn == 1
	d.Favorit = favorit == 1
	d.IsOnline = isOnline == 1
	return d, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
