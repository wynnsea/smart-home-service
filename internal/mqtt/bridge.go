package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"smart_home_service/internal/config"
	"smart_home_service/internal/models"
	"smart_home_service/internal/store"
	"smart_home_service/internal/ws"
)

type Publisher interface {
	PublishDeviceCommand(device models.Device) error
	IsConnected() bool
	Close()
}

type NoOpPublisher struct{}

func (NoOpPublisher) PublishDeviceCommand(models.Device) error { return nil }
func (NoOpPublisher) IsConnected() bool                        { return false }
func (NoOpPublisher) Close()                                   {}

type Bridge struct {
	client paho.Client
	store  *store.SQLiteStore
	hub    *ws.Hub
}

func NewBridge(cfg config.Config, st *store.SQLiteStore, hub *ws.Hub) Publisher {
	if cfg.MQTTBroker == "" {
		log.Println("MQTT_BROKER kosong: berjalan dalam mode lokal tanpa broker MQTT")
		return NoOpPublisher{}
	}

	b := &Bridge{store: st, hub: hub}

	opts := paho.NewClientOptions().
		AddBroker(cfg.MQTTBroker).
		SetClientID(cfg.MQTTClientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5 * time.Second).
		SetKeepAlive(30 * time.Second)

	if cfg.MQTTUsername != "" {
		opts.SetUsername(cfg.MQTTUsername)
		opts.SetPassword(cfg.MQTTPassword)
	}

	opts.OnConnect = func(c paho.Client) {
		log.Printf("MQTT terhubung ke %s", cfg.MQTTBroker)
		if tok := c.Subscribe("smarthome/+/+/state", 1, b.handleMessage); tok.Wait() && tok.Error() != nil {
			log.Printf("MQTT subscribe state error: %v", tok.Error())
		}
		if tok := c.Subscribe("smarthome/+/+/lwt", 1, b.handleMessage); tok.Wait() && tok.Error() != nil {
			log.Printf("MQTT subscribe lwt error: %v", tok.Error())
		}
	}
	opts.OnConnectionLost = func(_ paho.Client, err error) {
		log.Printf("MQTT koneksi terputus: %v", err)
	}

	b.client = paho.NewClient(opts)
	tok := b.client.Connect()
	if !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		log.Printf("MQTT koneksi awal belum berhasil (akan retry di background): %v", tok.Error())
	}

	return b
}

func (b *Bridge) IsConnected() bool {
	return b.client != nil && b.client.IsConnectionOpen()
}

func (b *Bridge) Close() {
	if b.client != nil && b.client.IsConnected() {
		b.client.Disconnect(250)
	}
}

func (b *Bridge) PublishDeviceCommand(device models.Device) error {
	if b.client == nil || !b.client.IsConnectionOpen() {
		return nil
	}

	payload := "OFF"
	if device.IsOn {
		payload = "ON"
	}
	tok := b.client.Publish(device.MQTTTopic+"/set", 1, false, payload)
	if !tok.WaitTimeout(3 * time.Second) {
		return fmt.Errorf("mqtt publish timeout for %s", device.ID)
	}
	if err := tok.Error(); err != nil {
		return err
	}
	log.Printf("[MQTT PUB] %s/set -> %s", device.MQTTTopic, payload)

	if device.Type == "kipas" || device.Type == "ac" {
		ctrlPayload, _ := json.Marshal(map[string]any{
			"isOn":  device.IsOn,
			"speed": device.Speed,
			"mode":  device.Mode,
		})
		ctrlTok := b.client.Publish(device.MQTTTopic+"/control", 1, false, ctrlPayload)
		ctrlTok.WaitTimeout(3 * time.Second)
	}
	return nil
}

func (b *Bridge) handleMessage(_ paho.Client, msg paho.Message) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	topic := msg.Topic()
	raw := strings.TrimSpace(string(msg.Payload()))
	log.Printf("[MQTT SUB] %s <- %s", topic, raw)

	switch {
	case strings.HasSuffix(topic, "/state"):
		baseTopic := strings.TrimSuffix(topic, "/state")
		nextOn := parseOnOff(raw)
		if nextOn == nil {
			return
		}
		dev, err := b.store.GetDeviceByTopic(ctx, baseTopic)
		if err != nil {
			return
		}
		if dev.IsOn == *nextOn && dev.IsOnline {
			return
		}
		updated, err := b.store.ToggleDevice(ctx, dev.ID, nextOn)
		if err != nil {
			return
		}
		b.hub.Broadcast("device.updated", updated)

	case strings.HasSuffix(topic, "/lwt"):
		baseTopic := strings.TrimSuffix(topic, "/lwt")
		online := strings.EqualFold(raw, "online") || raw == "1" || strings.EqualFold(raw, "true")
		updated, err := b.store.SetDeviceOnline(ctx, baseTopic, online)
		if err != nil {
			return
		}
		b.hub.Broadcast("device.updated", updated)
		if !online {
			notif, err := b.store.AddNotification(
				ctx,
				updated.Nama+" Offline",
				updated.Nama+" terputus dari jaringan rumah.",
				"perangkat",
			)
			if err == nil {
				b.hub.Broadcast("notification.created", notif)
			}
		}
	}
}

func parseOnOff(raw string) *bool {
	upper := strings.ToUpper(raw)
	switch upper {
	case "ON", "1", "TRUE":
		v := true
		return &v
	case "OFF", "0", "FALSE":
		v := false
		return &v
	default:
		var body struct {
			IsOn *bool `json:"isOn"`
		}
		if err := json.Unmarshal([]byte(raw), &body); err == nil {
			return body.IsOn
		}
		return nil
	}
}
