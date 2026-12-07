# Smart Home Service (Go + SQLite + MQTT + WebSocket)

Backend ringan untuk aplikasi Flutter **Smart Home** dan perangkat IoT rumah (ESP32/ESP8266/Sonoff/Shelly).

## Fitur Utama
- **REST API** selaras dengan 6 ruangan & 11 perangkat (`Ruang Tamu`, `Kamar 1`, `Kamar 2`, `Teras`, `Dapur`, `Kamar Mandi`).
- **SQLite Pure-Go (`modernc.org/sqlite`)** tanpa CGO, auto-migrasi & auto-seed saat pertama kali jalan.
- **MQTT Bridge (`Eclipse Mosquitto`)**: meneruskan perintah `ON/OFF` dan kontrol kipas ke perangkat, sekaligus menerima `/state` dan `/lwt` (status online/offline).
- **WebSocket Real-time (`/ws`)**: broadcast perubahan perangkat, notifikasi, dan jadwal secara instan.
- **Scheduler Otomatis (24/7)**: menjalankan jadwal (`06.00`, `18.00`, `22.30`) berdasarkan zona waktu `Asia/Jakarta`.
- **Docker Compose**: tinggal jalankan di VPS bersama broker Mosquitto.

---

## Menjalankan Secara Lokal

```bash
cd /home/wynnsea/Documents/flutter-project/smart_home_service
go mod tidy
go test ./...
go run ./cmd/server
```

Server berjalan di `http://localhost:8080`. Cek status:
```bash
curl http://localhost:8080/health
curl http://localhost:8080/api/rooms
```

---

## Deploy di VPS dengan Docker Compose

1. Salin `.env.example` menjadi `.env` dan isi `API_TOKEN` untuk mengamankan API:
   ```bash
   cp .env.example .env
   ```
2. Jalankan Mosquitto + backend Go:
   ```bash
   docker compose up -d --build
   ```
3. *(Disarankan di VPS)* pasang reverse proxy **Caddy** atau **Nginx** dengan HTTPS agar Flutter bisa mengakses `https://iot.domainkamu.com` dan `wss://iot.domainkamu.com/ws`.
4. Di Mosquitto VPS produksi, nonaktifkan `allow_anonymous true` pada `mosquitto/config/mosquitto.conf` dan buat username/password dengan `mosquitto_passwd`.

---

## Daftar Endpoint API

| Method | Path | Keterangan |
|---|---|---|
| `GET` | `/health` | Cek kesehatan server & status MQTT |
| `GET` | `/api/profile` | Profil pengguna |
| `GET` | `/api/rooms` | Daftar 6 ruangan beserta semua perangkat |
| `POST` | `/api/devices/{id}/toggle` | Toggle ON/OFF (`{"isOn": true}` opsional) |
| `PATCH` | `/api/devices/{id}/control` | Kontrol kipas (`{"isOn": true, "speed": 3, "mode": "otomatis"}`) |
| `GET` | `/api/energy` | Ringkasan pemakaian energi |
| `GET` | `/api/statistics?period=hari\|minggu\|bulan` | Statistik konsumsi & breakdown 6 ruangan |
| `GET` | `/api/notifications` | Daftar notifikasi |
| `POST` | `/api/notifications/{id}/read` | Tandai 1 notifikasi dibaca |
| `POST` | `/api/notifications/read-all` | Tandai semua notifikasi dibaca |
| `DELETE` | `/api/notifications/{id}` | Hapus notifikasi |
| `GET` | `/api/settings` | Pengaturan, jadwal, dan anggota rumah |
| `PATCH` | `/api/settings` | Ubah toggle preferensi |
| `POST` | `/api/scenes/{scene}` | Terapkan skenario (`santai`, `tidur`, `pergi`, `hemat`) |
| `POST` | `/api/schedules/{id}/toggle` | Aktif/nonaktifkan jadwal |
| `GET` | `/ws` | Stream WebSocket event real-time |

Jika `API_TOKEN` diisi, kirim header `Authorization: Bearer <API_TOKEN>` (untuk WebSocket boleh `?token=<API_TOKEN>`).

---

## Firmware ESP32

Lihat contoh siap pakai untuk **Lampu Tumblr Kamar 1** (`smarthome/kamar-1/tumblr`) di [firmware/esp32_lampu/esp32_lampu.ino](firmware/esp32_lampu/esp32_lampu.ino).
# smart-home-service
