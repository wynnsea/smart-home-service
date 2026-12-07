package config

import (
	"os"
	"strings"
)

type Config struct {
	Port         string
	DBPath       string
	APIToken     string
	MQTTBroker   string
	MQTTUsername string
	MQTTPassword string
	MQTTClientID string
	Timezone     string
}

func Load() Config {
	return Config{
		Port:         getEnv("PORT", "8080"),
		DBPath:       getEnv("DB_PATH", "./data/smart_home.db"),
		APIToken:     strings.TrimSpace(os.Getenv("API_TOKEN")),
		MQTTBroker:   strings.TrimSpace(os.Getenv("MQTT_BROKER")),
		MQTTUsername: strings.TrimSpace(os.Getenv("MQTT_USERNAME")),
		MQTTPassword: strings.TrimSpace(os.Getenv("MQTT_PASSWORD")),
		MQTTClientID: getEnv("MQTT_CLIENT_ID", "smart-home-service"),
		Timezone:     getEnv("TZ", "Asia/Jakarta"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
