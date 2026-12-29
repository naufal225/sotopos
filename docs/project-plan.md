# SotoPOS — Project Plan (Single Source of Truth)

> **Status dokumen:** Finalized baseline; backend Fase 1 + auth/pairing/catalog/transactions sudah diimplementasikan dan diverifikasi per 29 Desember 2026.
> **Diperbarui:** 29 Desember 2026  
> **Nama produk:** **SotoPOS** (nama kerja sementara; branding final masih terbuka).  
> **Konteks awal:** Aplikasi Point of Sale (POS) *offline-first* untuk warung makan keluarga Indonesia, dirancang *multi-tenant* dan *multi-outlet ready*.

Dokumen ini menyatukan seluruh keputusan produk, arsitektur, keamanan, skema database, struktur monorepo, roadmap pengerjaan, serta panduan *agentic development*. Jika ada perbedaan dengan catatan lama, dokumen ini (bersama `AGENTS.md` dan `docs/architecture/invariants.md`) menjadi acuan utama.

### Status Implementasi Backend (29 Desember 2026)
- **Selesai:** server Go modular monolith, health/readiness/static, migrasi + seed development, `internal/config`, `internal/middleware` (JWT auth, role guard, rate limiter), `internal/platform` (TokenManager + audit), dan modul `auth`, `catalog`, `transactions` dengan 18 endpoint aktif (3 system + 15 auth/catalog/transactions).
- **Kontrak aktif:** lihat `docs/api_endpoints.md` Bagian 11. Ringkasan: login/pair/refresh/logout/me/PIN verify, buat kode pairing, catalog GET, checkout online idempotent, list keyset-pagination, dan detail transaksi.
- **Seed development:** `backend/api/db/seeds/seed_dev.sql` (tenant/outlet, admin/owner/kasir, kategori, 11 produk termasuk 1 nonaktif, 3 diskon). Kredensial dev: `admin@sotopos.local / Admin123!`, `ibu@warungsoto.local / Owner123!`, kasir Andi perlu pairing (PIN `123456`). Tidak ada device atau kode pairing yang di-seed.
- **Belum diimplementasikan:** Android app, Web dashboard, sync push/pull, void approval, reports, SSE, notifikasi, settings, manajemen staff/device/outlet, endpoint Platform Admin, dan ganti password. Fase 1 backend siap dipakai client; E2E API + pengujian konkurensi sudah dijalankan terhadap PostgreSQL lokal.
- **Verification gate backend terakhir:** `sqlc generate` OK; `go vet ./...` OK; `go test ./...` OK; `go test -race ./...` OK (di Windows perlu `C:\msys64\ucrt64\bin` di `PATH` agar `gcc` ditemukan); `govulncheck ./...` → tidak ada vulnerability; `go build ./...` OK. Migrasi sudah diverifikasi `up → down → up`; seed idempotent.

---

## 1. Ringkasan Proyek & Ruang Lingkup

### Tujuan Utama
1. Mempercepat alur transaksi kasir dari pilih menu sampai pembayaran tunai dalam satu halaman POS.
2. Memastikan transaksi tetap berjalan saat koneksi internet terputus (*offline-first*, maksimal 7 hari).
3. Menjamin akuntabilitas penuh per transaksi sampai level akun kasir, perangkat, IP real, Wi-Fi (SSID), dan lokasi (*best-effort*).
4. Memberi Owner visibilitas penjualan, status perangkat/sync, approval void, dan audit log melalui dashboard web.
5. Menjaga fondasi *multi-tenant* yang rapi tanpa kerumitan *microservices*.

### Di Luar Ruang Lingkup MVP (Dihapus / Ditunda)
- **Open bill** & **manajemen/data meja** (dihapus; alur murni *direct checkout*).
- **Shift kasir / input modal awal / petty cash** (dihapus dari kebutuhan MVP).
- **Role Manager / Supervisor** (tidak diperlukan).
- **Integrasi provider QRIS dinamis** (ditunda; skema tabel `payments` tetap disiapkan).
- **Microservices** & message broker berat.
- **Analitik prediktif kompleks**, *kitchen display*, dan integrasi hardware kasir lanjutan.
- **AI kamera/mikrofon monitoring pembayaran** (ditunda eksplisit, bukan MVP).

---

## 2. Alur Operasional Inti

1. Pelanggan memesan makanan/minuman.
2. Kasir mengetuk menu di tablet Android (satu tap `+1`, atau kontrol `−` / ketik angka langsung / `+`).
3. Item masuk ke keranjang; kasir menyesuaikan kuantitas atau menghapus item (dengan *undo* agar aman dari salah tekan).
4. Kasir menekan **Checkout** (modal/bottom sheet, tidak pindah halaman).
5. Kasir memilih metode pembayaran (**Cash** untuk MVP; **QRIS** ditunda).
6. Sistem menghitung kembalian otomatis dan memvalidasi nominal diterima ≥ `net_amount`.
7. Transaksi disimpan sebagai **`COMPLETED`** di **Room** lokal dengan snapshot harga lokal dan UUIDv7.
8. Saat online, **WorkManager** menjalankan Sync Engine untuk mengirim antrean transaksi ke backend Go secara *idempotent*.
9. Jika terjadi salah input, kasir mengajukan **void** dengan alasan wajib → status berubah menjadi `VOID_PENDING` → transaksi baru berubah menjadi `VOID` setelah **disetujui Owner** di dashboard web.

---

## 3. Target Perangkat & Prinsip UI/UX

- **Android tablet landscape (utama):** split layout **~60% katalog produk / ~40% keranjang & ringkasan**.
- **Android smartphone portrait (sekunder):** grid katalog **2 kolom**, *floating cart button* (jumlah item + total), keranjang via *bottom sheet*, checkout dialog layar penuh.
- **Web responsive (Owner & Platform Admin):** 1 repo React + TypeScript.

### Palet Warna & Tipografi
| Token | Nilai | Penggunaan |
|---|---|---|
| Primary | `#14532D` (Deep Forest Green) | Tombol utama, header aktif, harga & total |
| Secondary | `#FFF8EB` (Warm Cream) | Highlight pilihan, badge lembut, header panel |
| Accent | `#F59E0B` (Orange) | Feedback interaksi, peringatan ringan, aksen |
| Background | `#F8FAFC` (Soft Neutral) | Latar belakang utama |
| Text | `#1F2937` (Dark Charcoal) | Teks utama |

- Font: **Inter** / sans-serif modern dengan `tabular-nums` pada seluruh nominal uang dan jam.
- Minimal ukuran tombol sentuh: **`48dp`**.
- **Tanpa dashboard analytics** di layar kasir.
- **UI diskon preset disembunyikan** di Android pada tahap awal (*feature flag*).
- **Status koneksi jujur:** Online (hijau), Offline (oranye), Sync pending (kuning). Transaksi lokal tidak boleh ditampilkan seolah-olah sudah diterima server.

---

## 4. Keputusan Teknis Terkunci

| Area | Keputusan Final |
|---|---|
| Backend Architecture | Modular monolith (**Go**) |
| HTTP Router | **Gin** |
| Database Driver & Query | **pgx/v5** + **SQLC** |
| Migration Tool | **golang-migrate** (`000001_init_schema.{up,down}.sql`) |
| Central Database | **PostgreSQL** (timestamps UTC `TIMESTAMPTZ`) |
| Platform Admin Backend | **Satu backend yang sama**, dipisahkan via **middleware** |
| Web Frontend | **1 repo React + TypeScript** (Owner + Platform Admin) |
| Cashier App (Produksi) | Android native (**Kotlin + Jetpack Compose**) |
| Local DB & Sync Android | **Room** + **WorkManager** + custom Sync Engine |
| Real-Time Dashboard | **Server-Sent Events (SSE)** |
| Alur Transaksi | **Direct checkout** saja (tanpa open bill, meja, shift) |
| Model Akun & Perangkat | **1 tablet = 1 akun kasir** |
| Auth Owner & Admin | **Email + password** |
| Auth Cashier | **Kode pairing sekali pakai** + device token (Keystore) + **PIN opsional** |
| Token TTL | **Access token 1 jam**, **Refresh token 7 hari** |
| Batas Offline | **7 hari** (lewat 7 hari → *read-only* / *Sync Required*, data lokal tetap aman) |
| Offline Deactivation | **Accept & Flag** (`AFTER_DEACTIVATION`) + revoke sesi saat sync |
| Model Uang | Integer **Rupiah** (`BIGINT` / `int64` / `Long`), **tanpa float** |
| Nama Kolom Uang | `gross_amount`, `discount_amount`, `net_amount`, `line_total` |
| Snapshot Harga | **Dikunci** di `transaction_items` dari harga lokal saat transaksi |
| Aturan Void | **Wajib persetujuan Owner**; tidak pernah *hard-delete* |
| Aturan Diskon | **Preset only**; UI Android di-*hide* dulu |
| Abstraksi Printer | Interface minimal `ReceiptPrinter` (`connect`, `printReceipt`, `testPrint`) |
| Kebijakan Izin Audit | **Best-effort** (SSID Wi-Fi & lokasi; transaksi tetap jalan jika izin/GPS mati) |
| Real IP di Gin | `SetTrustedProxies` dari env `TRUSTED_PROXIES` (dilarang `0.0.0.0/0`) |
| Penyimpanan Gambar (Fase 1) | Folder lokal backend `backend/api/storage/products/` (`/static/products/*`) |

---

## 5. Role, Hak Akses & Pemetaan Halaman

Hanya **3 role** (tanpa Manager/Supervisor): `PLATFORM_ADMIN`, `OWNER`, `CASHIER`.

| Halaman / Modul | Cashier (Android) | Owner (Web) | Platform Admin (Web) | Catatan / Fase |
|---|---|---|---|---|
| Login / Autentikasi | Pairing code + PIN opsional | Email + password | Email + password | Wajib (Fase 2) |
| POS Kasir (Direct Checkout) | Ya (utama) | Tidak | Tidak | Fase 1 (prioritas #1) |
| Riwayat Transaksi | Milik sendiri | Semua transaksi tenant | Tidak default* | Filter tanggal, kasir, status |
| Pengajuan / Approval Void | Ajukan (alasan wajib) | Approve / Reject | Tidak | Status `VOID_PENDING` → `VOID` |
| Status Sync & Koneksi | Detail & retry | Ringkasan monitoring | Monitoring sistem | Online/Offline/Pending/Failed |
| Notifikasi | Sync & koneksi | Void, flag offline, device | Alert sistem | Sesuai role |
| Profil & Logout | Logout lokal jika offline | Ya | Ya | Kelola sesi |
| Dashboard Overview | Tidak | Omzet, transaksi, top menu | Kesehatan platform | Konteks berbeda |
| Live Monitoring (SSE) | Tidak | Transaksi & status device | Status layanan | Pisahkan waktu device vs server |
| Laporan & Export | Tidak | Penjualan, produk, kasir | Tidak | Data milik tenant |
| Menu & Produk | Tidak (baca lokal) | CRUD + upload gambar | Tidak | Fase 1 manual via SQL seed |
| Outlet & Perangkat | Tidak | Outlet, kode pairing, printer | Provisioning tenant | Abstraksi `ReceiptPrinter` |
| Staff & Akun Kasir | Tidak | Kelola akun & nonaktifkan | Kelola platform admin | Tanpa role Manager |
| Audit Log | Tidak | Audit tenant | Audit platform | Append-only + IP/Wi-Fi/lokasi |
| Pengaturan (Settings) | Tidak | Bisnis, struk, printer, offline | Konfigurasi platform | Diskon preset hidden di Android |
| Manajemen Tenant | Tidak | Tidak | Buat/aktif/nonaktifkan | Middleware khusus |
| Subscription / Billing | Tidak | Tidak | Opsional | Pasca-MVP |
| Rekonsiliasi QRIS | Tidak | Ditunda | Tidak | Menunggu pilihan provider |

*\*Platform Admin tidak otomatis memiliki akses ke detail transaksi bisnis tenant kecuali melalui alur support terbatas yang dicatat di audit log.*

---

## 6. Arsitektur Sistem

```mermaid
flowchart LR
    subgraph Android["Android Cashier App (Kotlin + Compose)"]
        UI["Compose UI (Tablet 60/40 | Phone 2-col)"]
        Local["Room Local DB"]
        Sync["Sync Engine + WorkManager"]
        Printer["ReceiptPrinter (No-op / Future BT)"]
        UI --> Local
        Local <--> Sync
        UI --> Printer
    end

    subgraph Server["Go Modular Monolith (Gin + SQLC)"]
        MW["Middleware (Auth, Tenant, PlatformAdmin, TrustedProxies)"]
        API["REST API (/api/v1/*)"]
        Static["Static Files (/static/products/*)"]
        SSE["SSE Event Hub"]
        MW --> API
        API --> SSE
    end

    DB[("PostgreSQL (golang-migrate)")]
    Web["Web App (1 Repo React + TS)\nOwner (/owner/*) | Admin (/admin/*)"]

    Sync <-->|"Push / Pull (UUIDv7, Idempotent)"| MW
    UI -->|"Load Images"| Static
    API <--> DB
    Web <--> MW
    Web <-->|"SSE"| SSE
```

### Offline-First & Idempotency
- Semua ID transaksi, item, dan payment dibuat di Android menggunakan **UUIDv7**.
- `POST /api/v1/sync/push` bersifat **idempotent** (`ON CONFLICT (id) DO NOTHING`) dan mengembalikan ACK **per item** (`SYNCED`, `ALREADY_SYNCED`, `FLAGGED`, `FAILED`).
- Status lokal: `LOCAL_ONLY` → `PENDING_SYNC` → `SYNCING` → `SYNCED` / `SYNC_FAILED`.
- **Akun dinonaktifkan saat offline (*Accept & Flag*):** transaksi yang dibuat sebelum tablet online tetap diterima dengan `offline_flag = 'AFTER_DEACTIVATION'`, Owner mendapat notifikasi, dan sesi tablet langsung dicabut pada response sync.
- **Offline > 7 hari:** aplikasi masuk mode *read-only* (*Sync Required*), tidak menghapus data Room, dan meminta verifikasi/pairing ulang saat internet kembali.

### Autentikasi & Keamanan
- **Owner & Platform Admin:** `email` + `password` (hash `bcrypt`); login pengguna tidak dikenal tetap menjalankan bcrypt terhadap dummy hash untuk mengurangi timing difference.
- **Cashier:** kode pairing sekali pakai (`device_pairing_codes`, 12 karakter Crockford Base32, disimpan HMAC-SHA-256 dengan `PAIRING_CODE_PEPPER`) → aktivasi dalam satu `pgx.Tx`: klaim kode, lock kasir, revoke device/session lama, buat device + device token (hash SHA-256 disimpan, plaintext hanya di respons untuk Android Keystore), ikat kode ke device, invalidasi kode kasir lain, buat refresh session, audit. `PIN` opsional disimpan bcrypt.
- **Token:** JWT HS256 stateless untuk access token (1 jam) dengan claim `sub`, `sid`, `role`, `tenant_id`, `outlet_id`, `device_id`, `iat`, `exp`, `iss`, `aud`; refresh token opaque acak 256-bit (7 hari) disimpan SHA-256 di `refresh_sessions` dan dirotasi di baris yang sama. Logout/revoke mencabut refresh session; access token tetap valid sampai `exp` (trade-off stateless JWT yang disengaja).
- **Rate limit:** limiter in-memory per instance untuk login, pair, refresh, PIN verify, buat kode pairing, dan checkout; konfigurasi melalui env `RATE_LIMIT_*`. Batas terlampaui → `429` + `Retry-After: 1`.
- **Trusted Proxies:** `r.SetTrustedProxies(...)` diisi dari env `TRUSTED_PROXIES`:
  - Tanpa proxy (lokal): kosong (`nil`).
  - Nginx di VPS yang sama: `127.0.0.1,::1`.
  - Docker Compose proxy: subnet bridge network (`docker network inspect <net>`).
  - Cloudflare: daftar IP resmi Cloudflare + `gin.PlatformCloudflare`.
- **Audit context:** pisahkan `created_ip_device` (saat checkout di warung) dan `sync_request_ip` (saat sync ke server).

---

## 7. Skema Database PostgreSQL (Ringkasan `000001_init_schema`)

17 tabel inti dalam migrasi `golang-migrate`:

- **Tenancy & Akses:** `tenants`, `outlets`, `users`, `user_outlets`, `devices` (partial unique index `uq_devices_active_cashier`), `device_pairing_codes`, `refresh_sessions`.
- **Katalog & Diskon:** `categories`, `products` (harga `BIGINT`, `image_url`, `version`), `discount_presets` (`PERCENT` / `FIXED`).
- **Transaksi Direct Checkout:**
  - `transactions`: `id` (UUIDv7), `receipt_number`, `order_type`, `status` (`COMPLETED`/`VOID_PENDING`/`VOID`), **`gross_amount`**, `discount_preset_id`, `discount_name`, `discount_amount`, **`net_amount`**, `origin`, `offline_flag`, `created_at_device`, `received_at_server`, `device_name`, `created_ip_device`, `sync_request_ip`, `wifi_ssid`, `latitude`, `longitude`, `location_status`.
  - `transaction_items`: snapshot `product_name`, `category_name`, `unit_price`, `quantity`, **`line_total`** (`CHECK (line_total = unit_price * quantity)`).
  - `payments`: `method` (`CASH`/`QRIS`), `amount`, `received_amount`, `change_amount`, `status`, serta kolom opsional provider QRIS.
  - `void_requests`: `transaction_id`, `requested_by`, `reason`, `status`, `reviewed_by`, `review_note`, `requested_at`, `reviewed_at`.
- **Observability & Audit:** `sync_batches`, `audit_logs` (*append-only*), `notifications`.

---

## 8. Library Go & Struktur Monorepo

### Library Backend Go (`backend/api/`)
- `github.com/gin-gonic/gin` (HTTP router & `SetTrustedProxies`)
- `github.com/gin-contrib/cors` (CORS dashboard web)
- `github.com/jackc/pgx/v5` (driver PostgreSQL)
- `github.com/joho/godotenv` (load `.env`)
- `github.com/golang-jwt/jwt/v5` (access token 1 jam)
- `golang.org/x/crypto` (`bcrypt`)
- `github.com/google/uuid` (`uuid.NewV7()`)
- `github.com/go-playground/validator/v10` (validasi request)
- `github.com/stretchr/testify` (testing)
- CLI: `sqlc`, `golang-migrate`, `govulncheck`
- Standard library: `log/slog`, `net/http`, `context`, dan `c.Stream` (SSE)

### Struktur Monorepo
```text
sotopos/
├── AGENTS.md                           # Aturan wajib AI coding agent
├── docker-compose.yml                  # PostgreSQL lokal (dev)
├── .env.example                        # DB_URL, JWT_SECRET, TRUSTED_PROXIES
├── backend/api/
│   ├── cmd/server/main.go
│   ├── internal/{config,middleware,auth,catalog,transactions,sync,audit,realtime,platform}/
│   ├── db/{migrations,seeds,queries,generated}/
│   ├── storage/products/               # Gambar menu lokal (/static/products/*.jpg)
│   ├── go.mod
│   └── sqlc.yaml
├── apps/
│   ├── cashier-android/                # Kotlin + Compose + Room + WorkManager + ReceiptPrinter
│   └── web/                            # 1 repo React + TS (/owner/* & /admin/*)
└── docs/
    ├── project-plan.md                 # Dokumen ini
    └── architecture/invariants.md      # Aturan concurrency, idempotency, security
```

---

## 9. Roadmap Pengerjaan (Mulai 29 Des 2026)

| Fase | Estimasi | Fokus | Output Utama (DoD) |
|---|---|---|---|
| **Fase 1** | Mgg 1–2 (29 Des – 11 Jan) | **Kasir Jalan End-to-End (Prioritas #1)** | Backend selesai: Postgres + migrasi + `seed_dev.sql`, `GET /catalog`, `POST /transactions`, `GET /transactions` + detail; tersisa UI Android kasir tunai |
| **Fase 2** | Mgg 3–4 (12 Jan – 25 Jan) | **Auth, Pairing, Void & Audit** | Backend auth/pairing/PIN/token/rate-limit sudah selesai; tersisa login web, UI pairing Android, void approval, dan audit viewer |
| **Fase 3** | Mgg 5–6 (26 Jan – 8 Feb) | **Offline-First & Sync Engine** | Room lokal, WorkManager push/pull idempotent (UUIDv7), batas offline 7 hari, *Accept & Flag*, layar Status Sync |
| **Fase 4** | Mgg 7–8 (9 Feb – 22 Feb) | **Owner Web Dashboard (React + TS)** | Overview, transaksi & snapshot, approval void, CRUD menu + upload gambar, kelola kasir/tablet, audit log, SSE live monitoring |
| **Fase 5** | Mgg 9 (23 Feb – 1 Mar) | **Platform Admin & Hardening** | Route `/admin/*` di repo web & middleware backend sama, manajemen tenant, audit platform, backup DB otomatis |
| **Fase 6** | Mgg 10 (2 Mar – 8 Mar) | **Uji Lapangan & Rilis v1.0** | Uji di tablet Android asli, simulasi putus internet/retry, deploy VPS + Nginx + `TRUSTED_PROXIES` |
| **Fase 7** | Pasca-MVP | **Ekspansi Opsional** | Integrasi QRIS dinamis resmi, driver Bluetooth/ESC-POS untuk `ReceiptPrinter`, aktifkan *feature flag* UI diskon preset |

---

## 10. Strategi Agentic Development & Testing Gate

Agar AI agent menghasilkan kode *robust*, aman dari *race condition*, dan sesuai UI/UX:
1. Gunakan **`AGENTS.md`** di root repo dan **`docs/architecture/invariants.md`** sebagai aturan wajib.
2. Kontrak API aktif didokumentasikan di `docs/api_endpoints.md`, `contracts/openapi.yaml` (OpenAPI 3.0.3), dan `docs/api-docs.html` (Redoc standalone). Selaraskan ketiganya sebelum implementasi Kotlin/React.
3. **Golden module** yang sudah diterapkan: `internal/catalog/` sebagai cetakan handler → service → SQLC → test (6 file: `dto.go`, `errors.go`, `handler.go`, `routes.go`, `service.go`, `service_test.go`).
4. Simpan referensi visual prototype `SotoPOS.tsx` / screenshot untuk acuan UI Android & Web.
5. Wajibkan **verification gate** sebelum setiap task dinyatakan selesai:
   - Backend: `sqlc generate`, `go vet ./...`, `go test -race ./...`, `govulncheck ./...`, dan tes migrasi `up → down → up`.
   - Web: `npx tsc --noEmit`, `npm run build`.
   - Android: `./gradlew testDebugUnitTest`.
6. Pisahkan peran **Agent Implementer** dan **Agent Reviewer** (fokus audit: isolasi `tenant_id`, *atomic transaction* `pgx.Tx`, *idempotency*, zero `float` uang, dan deviasi dari spesifikasi).

---

## 11. Masih Terbuka (Tidak Menghambat Fase 1)
- Branding final pengganti **SotoPOS** (kandidat belum terpakai POS di pencarian awal: *Lakira*, *Sajivo*, *Talaro*, *Trelka*, *Ovikas* — perlu cek PDKI, Play Store, dan domain).
- Detail pemilihan provider **QRIS dinamis** & kebijakan *refund* / *split payment* (Fase 7).
- Spesifikasi model printer thermal Bluetooth/ESC-POS saat warung membutuhkannya.
- Kebijakan retensi jangka panjang untuk `audit_logs` dan backup database VPS.
