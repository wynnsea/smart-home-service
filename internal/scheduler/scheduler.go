package scheduler

import (
	"context"
	"log"
	"time"

	"smart_home_service/internal/mqtt"
	"smart_home_service/internal/store"
	"smart_home_service/internal/ws"
)

type Scheduler struct {
	store     *store.SQLiteStore
	publisher mqtt.Publisher
	hub       *ws.Hub
	loc       *time.Location
}

func New(st *store.SQLiteStore, pub mqtt.Publisher, hub *ws.Hub, timezone string) *Scheduler {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return &Scheduler{
		store:     st,
		publisher: pub,
		hub:       hub,
		loc:       loc,
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	s.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	now := time.Now().In(s.loc)
	hhmm := now.Format("15.04")
	today := now.Format("2006-01-02")

	due, err := s.store.GetActiveSchedulesDue(ctx, hhmm, today)
	if err != nil {
		log.Printf("scheduler query error: %v", err)
		return
	}
	for _, sc := range due {
		s.executeSchedule(ctx, sc.ID, sc.Title, today)
	}
}

func (s *Scheduler) executeSchedule(ctx context.Context, id, title, today string) {
	log.Printf("[SCHEDULER] menjalankan jadwal %s (%s)", id, title)
	switch id {
	case "sch-1": // 06.00 Matikan Lampu Teras
		s.setDevice(ctx, "tr-lampu-1", false)
		s.setDevice(ctx, "tr-lampu-2", false)
	case "sch-2": // 18.00 Nyalakan Lampu Teras
		s.setDevice(ctx, "tr-lampu-1", true)
		s.setDevice(ctx, "tr-lampu-2", true)
	case "sch-3": // 22.30 Mode Tidur Kamar 1
		updated, err := s.store.ApplyScene(ctx, "tidur")
		if err == nil {
			for _, dev := range updated {
				_ = s.publisher.PublishDeviceCommand(dev)
				s.hub.Broadcast("device.updated", dev)
			}
		}
	}

	if err := s.store.MarkScheduleRan(ctx, id, today); err != nil {
		log.Printf("scheduler mark ran error: %v", err)
	}

	notif, err := s.store.AddNotification(
		ctx,
		"Jadwal: "+title,
		"Otomatisasi '"+title+"' telah dijalankan oleh server.",
		"perangkat",
	)
	if err == nil {
		s.hub.Broadcast("notification.created", notif)
	}
}

func (s *Scheduler) setDevice(ctx context.Context, deviceID string, isOn bool) {
	dev, err := s.store.ToggleDevice(ctx, deviceID, &isOn)
	if err != nil {
		log.Printf("scheduler toggle %s error: %v", deviceID, err)
		return
	}
	if err := s.publisher.PublishDeviceCommand(dev); err != nil {
		log.Printf("scheduler mqtt %s error: %v", deviceID, err)
	}
	s.hub.Broadcast("device.updated", dev)
}
