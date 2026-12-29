# SmartPass API (Go + Gin + MySQL 8)

Backend SmartPass E-Ticketing QR. Proyek ini adalah **rewrite** dari backend
CodeIgniter 4 + MySQL ke Go, dengan kontrak REST API yang dipertahankan 100%
agar tetap kompatibel dengan modul praktikum dan aplikasi Flutter
`smartpass_mobile`.

## Ringkasan

- 7 endpoint mobile di prefix `/api/v1` dengan bearer token database
  (bukan JWT), plus 4 endpoint admin di `/api/v1/admin`.
- Multi-sesi: setiap login menerbitkan token baru; logout hanya mencabut token
  pada request tersebut.
- Token punya masa berlaku (`TOKEN_TTL_HOURS`) dan rate limit per IP untuk
  login dan validasi tiket.
- Anti-replay tiket: transaksi MySQL dengan row lock + conditional update.
- Upload bukti bayar `multipart/form-data` dengan field `payment_proof`.
- Seeder akun demo, 8 event, 9 order, dan 16 tiket siap uji.
- Migrasi SQL versioned, contract test, smoke test, OpenAPI, dan koleksi
  Postman.

## Stack

| Bagian | Teknologi |
|---|---|
| Bahasa | Go 1.27 |
| HTTP | Gin |
| Database | MySQL 8 (Docker) |
| ORM/query | GORM + SQL eksplisit untuk transaksi kritis |
| Migrasi | golang-migrate (file SQL di `migrations/`) |
| Auth | Bearer token acak 256-bit, disimpan sebagai SHA-256 hash, punya masa berlaku |
| Password | bcrypt cost 12 |
| Logging | `log/slog` terstruktur |

## Menjalankan

```bash
cd smartpass_api
cp .env.example .env
docker compose up -d          # MySQL 8 di 127.0.0.1:3306
go run ./cmd/api               # migrasi + seeder + server :8000
```

Untuk binary release (stripped, tanpa path/simbol):

```bash
make build                     # menghasilkan bin/api
```

Jika port 8000 sudah dipakai proses lain:

```bash
PORT=8001 go run ./cmd/api
```

Cek kesehatan:

```bash
curl http://127.0.0.1:8000/healthz
```

Migrasi dan seeder juga bisa dijalankan terpisah:

```bash
go run ./cmd/seed
```

## Konfigurasi environment

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_ENV` | `development` | `production` mengaktifkan JSON log + Gin release |
| `PORT` | `8000` | Port HTTP, bind ke `0.0.0.0` |
| `APP_TIMEZONE` | `Asia/Jakarta` | Zona waktu tanggal API |
| `DB_HOST` / `DB_PORT` | `127.0.0.1` / `3306` | Alamat MySQL |
| `DB_USER` / `DB_PASS` | `smartpass` / `smartpass` | Kredensial aplikasi |
| `DB_NAME` | `smartpass` | Nama database |
| `UPLOAD_DIR` | `uploads/proofs` | Direktori bukti bayar |
| `MAX_UPLOAD_MB` | `5` | Batas ukuran gambar |
| `CORS_ORIGINS` | `*` | Pisahkan koma untuk origin eksplisit |
| `TRUSTED_PROXIES` | kosong | IP/CIDR reverse proxy yang boleh mengisi `X-Forwarded-For` |
| `LOG_LEVEL` | `debug` | `debug`, `info`, `warn`, `error` |
| `TOKEN_TTL_HOURS` | `168` | Masa berlaku token login (jam) |
| `ORDER_HOLD_MINUTES` | `15` | Lama order `pending` menahan kuota sebelum kedaluwarsa |
| `RATE_LIMIT_LOGIN_PER_MINUTE` | `10` | Batas request login per IP (0 = nonaktif) |
| `RATE_LIMIT_VALIDATE_PER_MINUTE` | `60` | Batas validasi tiket per IP (0 = nonaktif) |
| `RUN_MIGRATIONS` | `true` | Jalankan migrasi saat boot |
| `SEED_DEMO` | `true` | Isi data demo saat boot |

## Akun demo

| Role | Email | Password |
|---|---|---|
| Customer | `customer@smartpass.id` | `password123` |
| Officer | `officer@smartpass.id` | `password123` |
| Admin | `admin@smartpass.id` | `admin123` |

Admin hanya disediakan untuk paritas data; endpoint admin panel tidak termasuk
dalam lingkup API mobile.

## Endpoint

| Method | Path | Role | Sukses |
|---|---|---|---|
| POST | `/api/v1/login` | publik | 200 |
| POST | `/api/v1/logout` | customer/officer/admin | 200 |
| GET | `/api/v1/events?search=` | customer/officer | 200 |
| POST | `/api/v1/orders` | customer | 201 |
| POST | `/api/v1/orders/:id/pay` | customer | 200 |
| GET | `/api/v1/my-tickets` | customer | 200 |
| POST | `/api/v1/tickets/validate` | officer | 200 / 422 |
| GET | `/api/v1/admin/events` | admin | 200 |
| POST | `/api/v1/admin/events` | admin | 201 |
| PATCH | `/api/v1/admin/events/:id` | admin | 200 |
| DELETE | `/api/v1/admin/events/:id` | admin | 200 / 409 |

Kontrak lengkap beserta contoh JSON ada di [`openapi.yaml`](openapi.yaml).
Koleksi Postman ada di
[`SmartPass_API.postman_collection.json`](SmartPass_API.postman_collection.json).
Jalankan request secara berurutan; test script mengisi variabel `token`,
`order_id`, dan `ticket_code` otomatis.

### Reservasi kuota & kedaluwarsa order

- `POST /orders` mengurangi `quota_remaining` secara atomik di dalam transaksi
  yang sama dengan pembuatan order (`UPDATE ... WHERE quota_remaining >= qty`).
  Kuota habis → 422, tidak ada order yang dibuat. Ini mencegah oversell sejak
  checkout.
- Order `pending` menahan kuota selama `ORDER_HOLD_MINUTES` (default 15 menit,
  disimpan di `orders.expires_at`).
- `POST /orders/:id/pay` tidak menyentuh kuota lagi. Jika `expires_at` sudah
  lewat, order ditandai `expired`, kuotanya dikembalikan, dan server membalas
  422 `Order sudah kedaluwarsa, silakan buat pesanan baru`.
- `ReleaseExpired` dijalankan worker di `cmd/api` tiap 30 detik dan sekali saat
  startup. Query memakai `FOR UPDATE SKIP LOCKED` per batch, sehingga aman
  dijalankan berulang atau dari beberapa instance.
- Admin dapat memfilter order berstatus `expired`; `expires_at` ikut dikirim di
  respons admin. Reject order `paid` tetap mengembalikan kuota.
- Order `pending` dari versi lama (sebelum migrasi `000006`) ditutup menjadi
  `cancelled` saat migrasi karena tidak pernah menahan kuota.

### Catatan upload

- Nama field wajib **`payment_proof`**.
- Format yang diterima: jpg, jpeg, png, webp, gif.
- Maksimal 5 MB (`MAX_UPLOAD_MB`).
- File disimpan di `uploads/proofs/` dengan nama UUID; ekstensi ditentukan dari
  isi file, bukan nama dari klien.
- Bukti dapat diakses melalui `GET /uploads/proofs/:filename` (nama file
  divalidasi terhadap pola UUID + ekstensi gambar). Endpoint ini khusus admin;
  panel admin mengambilnya lewat proxy server agar token tidak bocor ke browser.

## Pengujian

```bash
# unit/contract test yang tidak membutuhkan database
go test ./...

# integration test MySQL (butuh database smartpass_test)
docker exec smartpass_mysql mysql -uroot -proot -e \
  "CREATE DATABASE IF NOT EXISTS smartpass_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci; \
   GRANT ALL PRIVILEGES ON smartpass_test.* TO 'smartpass'@'%'; FLUSH PRIVILEGES;"
RUN_INTEGRATION=1 go test ./internal/routes -run TestAPIContract -count=1 -v
```

Integration test mencakup:

- login sukses/gagal dan validasi field;
- 401 tanpa token, 403 untuk role yang salah;
- format tanggal `YYYY-MM-DD HH:mm:ss`, `used_at: null`, nested event;
- upload field salah dan file bukan gambar;
- pembayaran ganda;
- kuota turun saat order dibuat dan tidak berkurang lagi saat dibayar;
- 10 order paralel untuk 3 kursi → tepat 3 sukses, sisanya 422;
- order kedaluwarsa ditolak 422 dan kuotanya kembali;
- `ReleaseExpired` idempoten;
- multi-sesi (logout token A tidak mematikan token B);
- 10 scan paralel → tepat satu `200`, sembilan `422`.

Smoke test end-to-end memakai curl:

```bash
BASE_URL=http://127.0.0.1:8000 ./scripts/smoke_test.sh
```

## Struktur

```text
smartpass_api/
├── cmd/api/main.go              # entry point + graceful shutdown
├── cmd/seed/main.go             # migrasi + seeder manual
├── internal/
│   ├── config/                  # env loading + validasi + DSN
│   ├── database/                # koneksi, pool, health, migrasi
│   ├── models/                  # users, api_tokens, events, orders, tickets
│   ├── dto/{request,response}/  # kontrak JSON
│   ├── middleware/              # auth, role, request id, logger, CORS, limit
│   ├── repository/              # query + transaksi kritis
│   ├── service/                 # aturan bisnis + validasi upload
│   ├── handler/                 # HTTP controller + mapping error
│   ├── routes/                  # wiring router + integration test
│   ├── seeder/                  # data demo idempotent
│   ├── httpx/                   # envelope JSON
│   ├── apperr/                  # sentinel error domain
│   └── security/                # token acak + hash SHA-256
├── migrations/                  # SQL versioned (embedded)
├── scripts/                     # smoke test + contoh bukti bayar
├── uploads/proofs/              # file bukti pembayaran
├── openapi.yaml
├── SmartPass_API.postman_collection.json
├── docker-compose.yml
└── Makefile
```

## Keputusan desain

1. **Token disimpan sebagai hash.** Token mentah hanya dikembalikan sekali saat
   login. Ini tidak mengubah API, tetapi kolom database bernama `token_hash`,
   bukan `token` plaintext.
2. **Migrasi SQL versioned** menjadi sumber kebenaran skema; `AutoMigrate`
   tidak dipakai. Lima tabel inti ditambah `admin_audit_logs` untuk jejak aksi
   admin, serta kolom `users.is_active` dan status verifikasi pembayaran di
   `orders`.
3. **Transaksi kritis eksplisit.**
   - Create order: conditional `UPDATE events SET quota_remaining = quota_remaining - qty WHERE quota_remaining >= qty` → insert order `pending` dengan `expires_at`.
   - Pay: lock order → cek `pending` dan belum kedaluwarsa → paid → buat tiket
     (tanpa menyentuh kuota; order kedaluwarsa dilepas di transaksi yang sama).
   - ReleaseExpired: lock batch order kedaluwarsa (`SKIP LOCKED`) → status
     `expired` → kembalikan kuota per order yang benar-benar berubah.
   - Validate: lock ticket → conditional update `WHERE status='paid'` → used.
4. **Format tanggal** dikonversi ke string `YYYY-MM-DD HH:mm:ss` di DTO, karena
   default JSON Go adalah RFC3339 dan tidak sesuai kontrak.
5. **`used_at` adalah pointer** agar tetap tampil sebagai `null`.
6. **Upload divalidasi isinya** dengan `http.DetectContentType` dan
   `image.DecodeConfig`, bukan hanya ekstensi.
7. **Token kedaluwarsa** setelah `TOKEN_TTL_HOURS`; token kedaluwarsa dihapus
   saat pertama kali dipakai dan tidak pernah memperbarui `last_used_at`.
8. **Rate limit in-process** (fixed window per IP + route). Untuk lebih dari
   satu instance API, gunakan shared store seperti Redis. Jika API berada di
   belakang reverse proxy, isi `TRUSTED_PROXIES` agar `ClientIP` memakai
   `X-Forwarded-For` dari proxy tepercaya saja.

## Troubleshooting

- **Port 8000 dipakai proses lain** → jalankan `PORT=8001 go run ./cmd/api`,
  lalu sesuaikan `BASE_URL` mobile.
- **MySQL belum siap** → aplikasi melakukan retry 15×; pastikan
  `docker compose ps` menunjukkan `healthy`.
- **`Access denied`** → cek `DB_USER`, `DB_PASS`, dan `DB_NAME` di `.env`.
- **Upload 422** → pastikan nama field `payment_proof` dan file benar-benar
  gambar.
- **Token 401 setelah restart** → token tersimpan di database, jadi tetap valid
  sampai masa berlakunya habis (`TOKEN_TTL_HOURS`) atau dihapus saat logout.
- **429 Too Many Requests** → rate limit per IP tercapai; tunggu satu menit
  atau sesuaikan `RATE_LIMIT_*_PER_MINUTE`.
