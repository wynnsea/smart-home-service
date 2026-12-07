/*
 * Contoh Firmware ESP32 untuk 1 Saklar Lampu (mis. Lampu Tumblr di Kamar 1)
 * Terhubung ke MQTT Broker di VPS/Lokal dan sinkron dengan smart_home_service.
 *
 * Library Arduino yang diperlukan:
 * - PubSubClient (by Nick O'Leary)
 *
 * Skema kabel sederhana (5V USB Lampu Tumblr + Modul Relay 5V 1-Channel):
 * - ESP32 GPIO 5  -> IN (Relay)
 * - ESP32 VIN/5V  -> VCC (Relay)
 * - ESP32 GND     -> GND (Relay)
 * - Kabel (+) Lampu Tumblr diputus, masuk ke COM dan NO pada Relay.
 */

#include <WiFi.h>
#include <PubSubClient.h>

// 1. Konfigurasi Wi-Fi rumah
const char* WIFI_SSID = "NAMA_WIFI_RUMAH";
const char* WIFI_PASS = "PASSWORD_WIFI";

// 2. Konfigurasi MQTT Broker (IP VPS atau IP lokal komputer)
const char* MQTT_HOST = "IP_VPS_ATAU_LOKAL";
const int   MQTT_PORT = 1883;
const char* MQTT_USER = ""; // isi jika Mosquitto pakai auth
const char* MQTT_PASS = "";

// 3. Topik perangkat (sesuaikan dengan kolom mqttTopic di SQLite / API /api/rooms)
// Contoh Kamar 1 Lampu Tumblr: smarthome/kamar-1/tumblr
// Contoh Ruang Tamu Lampu:    smarthome/ruang-tamu/lampu
const char* TOPIC_BASE  = "smarthome/kamar-1/tumblr";
const char* TOPIC_SET   = "smarthome/kamar-1/tumblr/set";
const char* TOPIC_STATE = "smarthome/kamar-1/tumblr/state";
const char* TOPIC_LWT   = "smarthome/kamar-1/tumblr/lwt";

// Relay aktif-LOW umum dipakai modul relay biru; ubah ke false jika modul aktif-HIGH
const int RELAY_PIN = 5;
const bool RELAY_ACTIVE_LOW = true;

WiFiClient espClient;
PubSubClient mqtt(espClient);
bool currentIsOn = false;

void applyRelay(bool isOn) {
  currentIsOn = isOn;
  int level = isOn ? (RELAY_ACTIVE_LOW ? LOW : HIGH) : (RELAY_ACTIVE_LOW ? HIGH : LOW);
  digitalWrite(RELAY_PIN, level);
}

void publishState() {
  mqtt.publish(TOPIC_STATE, currentIsOn ? "ON" : "OFF", true);
}

void onMqttMessage(char* topic, byte* payload, unsigned int length) {
  String msg;
  for (unsigned int i = 0; i < length; i++) {
    msg += (char)payload[i];
  }
  msg.trim();
  msg.toUpperCase();

  if (String(topic) == TOPIC_SET) {
    if (msg == "ON" || msg == "1" || msg == "TRUE") {
      applyRelay(true);
      publishState();
    } else if (msg == "OFF" || msg == "0" || msg == "FALSE") {
      applyRelay(false);
      publishState();
    }
  }
}

void connectWiFi() {
  if (WiFi.status() == WL_CONNECTED) return;
  WiFi.mode(WIFI_STA);
  WiFi.begin(WIFI_SSID, WIFI_PASS);
  Serial.print("Menghubungkan Wi-Fi");
  while (WiFi.status() != WL_CONNECTED) {
    delay(500);
    Serial.print(".");
  }
  Serial.println("\nWi-Fi terhubung, IP: " + WiFi.localIP().toString());
}

void connectMQTT() {
  while (!mqtt.connected()) {
    String clientId = "esp32-" + String((uint32_t)ESP.getEfuseMac(), HEX);
    bool ok;
    if (strlen(MQTT_USER) > 0) {
      ok = mqtt.connect(clientId.c_str(), MQTT_USER, MQTT_PASS, TOPIC_LWT, 1, true, "offline");
    } else {
      ok = mqtt.connect(clientId.c_str(), TOPIC_LWT, 1, true, "offline");
    }
    if (ok) {
      mqtt.publish(TOPIC_LWT, "online", true);
      mqtt.subscribe(TOPIC_SET, 1);
      publishState();
      Serial.println("MQTT terhubung ke " + String(MQTT_HOST));
    } else {
      Serial.println("Gagal konek MQTT, coba lagi 3 detik...");
      delay(3000);
    }
  }
}

void setup() {
  Serial.begin(115200);
  pinMode(RELAY_PIN, OUTPUT);
  applyRelay(false);

  connectWiFi();
  mqtt.setServer(MQTT_HOST, MQTT_PORT);
  mqtt.setCallback(onMqttMessage);
}

void loop() {
  connectWiFi();
  if (!mqtt.connected()) {
    connectMQTT();
  }
  mqtt.loop();
}
