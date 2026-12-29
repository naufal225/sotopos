# Daftar Lengkap API Endpoints — SotoPOS

> **Base URL:** `/api/v1`  
> **Format:** JSON (`application/json`), kecuali SSE (`text/event-stream`) dan upload gambar (`multipart/form-data`).  
> **Konvensi keamanan:** `tenant_id`, `outlet_id`, dan `cashier_id` **selalu** diambil dari auth context/middleware, tidak pernah dipercaya dari request body client.  
> **Ruang lingkup:** Sesuai keputusan final — *direct checkout* saja (tanpa open bill, meja, shift/modal awal, dan role Manager).

Keterangan Role:
- `Public` — tanpa auth
- `CASHIER` — tablet Android ter-*pair* (`device_id` + token)
- `OWNER` — web dashboard tenant miliknya
- `ADMIN` — Platform Admin (middleware khusus di backend yang sama)

---

## 1. System & Static Assets

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/healthz` | `Public` | Cek status hidup server Go | Fase 1 |
| `GET` | `/readyz` | `Public` | Cek koneksi database PostgreSQL | Fase 1 |
| `GET` | `/static/products/:filename` | `Public` | Menyajikan file foto menu lokal dari `storage/products/` | Fase 1 |

---

## 2. Authentication & Session (`auth`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `POST` | `/api/v1/auth/login` | `Public` | Login **email + password** untuk `OWNER` dan `PLATFORM_ADMIN` (terbitkan access 1 jam + refresh 7 hari) | Fase 2 |
| `POST` | `/api/v1/auth/pair` | `Public` | Aktivasi tablet Android menggunakan **kode pairing sekali pakai** (mengikat 1 tablet = 1 akun kasir, terbitkan device token + access/refresh token) | Fase 2 |
| `POST` | `/api/v1/auth/refresh` | `Public` | Rotasi *refresh token* (7 hari) menjadi *access token* baru (1 jam) | Fase 2 |
| `POST` | `/api/v1/auth/logout` | `CASHIER`, `OWNER`, `ADMIN` | Revoke *refresh session* aktif di server (mencatat event audit logout) | Fase 2 |
| `GET` | `/api/v1/auth/me` | `CASHIER`, `OWNER`, `ADMIN` | Ambil profil user aktif, role, tenant/outlet, dan status device | Fase 2 |
| `POST` | `/api/v1/auth/pin/verify` | `CASHIER` | Verifikasi PIN opsional kasir secara online (validasi lokal tetap ada untuk offline) | Fase 2 |
| `PATCH` | `/api/v1/auth/password` | `OWNER`, `ADMIN` | Ganti password akun sendiri | Fase 4 |

---

## 3. Catalog, Categories, Products & Discount Presets (`catalog`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/api/v1/catalog` | `CASHIER`, `OWNER` | Ambil seluruh kategori aktif, produk aktif, dan diskon preset dalam 1 request (efisien untuk load/pull Android) | Fase 1 |
| `GET` | `/api/v1/categories` | `CASHIER`, `OWNER` | List kategori milik tenant | Fase 1 |
| `POST` | `/api/v1/categories` | `OWNER` | Tambah kategori baru | Fase 4 |
| `PATCH` | `/api/v1/categories/:id` | `OWNER` | Ubah nama, `sort_order`, atau status aktif kategori | Fase 4 |
| `DELETE` | `/api/v1/categories/:id` | `OWNER` | Nonaktifkan kategori (*soft delete*) jika tidak dipakai produk aktif | Fase 4 |
| `GET` | `/api/v1/products` | `CASHIER`, `OWNER` | List produk (support `?category_id=`, `?q=`, `?is_active=`) | Fase 1 |
| `GET` | `/api/v1/products/:id` | `CASHIER`, `OWNER` | Detail satu produk | Fase 1 |
| `POST` | `/api/v1/products` | `OWNER` | Tambah produk baru (harga `BIGINT` Rupiah) | Fase 4 |
| `PATCH` | `/api/v1/products/:id` | `OWNER` | Ubah nama, harga, kategori, SKU, atau status aktif (`version + 1`) | Fase 4 |
| `POST` | `/api/v1/products/:id/image` | `OWNER` | Upload/ganti foto produk (`multipart/form-data`, validasi MIME & rename UUID) | Fase 4 |
| `DELETE` | `/api/v1/products/:id` | `OWNER` | Nonaktifkan produk (*soft delete* agar histori transaksi aman) | Fase 4 |
| `GET` | `/api/v1/discount-presets` | `CASHIER`, `OWNER` | List preset diskon aktif (UI Android disembunyikan dulu via *feature flag*) | Fase 1 |
| `POST` | `/api/v1/discount-presets` | `OWNER` | Tambah preset diskon (`PERCENT` / `FIXED`) | Fase 4 |
| `PATCH` | `/api/v1/discount-presets/:id` | `OWNER` | Ubah nama, nilai, atau status aktif preset diskon | Fase 4 |
| `DELETE` | `/api/v1/discount-presets/:id` | `OWNER` | Nonaktifkan preset diskon | Fase 4 |

---

## 4. Transactions & Void Approval (`transactions`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `POST` | `/api/v1/transactions` | `CASHIER` | Direct checkout online (idempotent via UUIDv7 client, atomik `pgx.Tx` menyimpan transaksi, item snapshot, payment, & audit) | Fase 1 |
| `GET` | `/api/v1/transactions` | `CASHIER`, `OWNER` | List transaksi (`CASHIER`: milik sendiri; `OWNER`: semua transaksi tenant; filter `?outlet_id=`, `?cashier_id=`, `?status=`, `?method=`, `?from=`, `?to=`, `?offline_flag=`, `?q=`) | Fase 1 |
| `GET` | `/api/v1/transactions/:id` | `CASHIER`, `OWNER` | Detail lengkap transaksi: item snapshot (`unit_price`, `line_total`), `gross_amount`, `discount_amount`, `net_amount`, payment, konteks perangkat/IP/Wi-Fi/lokasi, & riwayat void | Fase 1 |
| `POST` | `/api/v1/transactions/:id/void-request` | `CASHIER` | Ajukan pembatalan transaksi (alasan wajib) → status transaksi menjadi `VOID_PENDING` | Fase 2 |
| `GET` | `/api/v1/void-requests` | `OWNER` | List pengajuan void (filter `?status=PENDING/APPROVED/REJECTED`) | Fase 2 |
| `GET` | `/api/v1/void-requests/:id` | `OWNER` | Detail pengajuan void beserta snapshot transaksi terkait | Fase 2 |
| `POST` | `/api/v1/void-requests/:id/approve` | `OWNER` | Setujui void secara atomik → transaksi menjadi `VOID` + catat audit log | Fase 2 |
| `POST` | `/api/v1/void-requests/:id/reject` | `OWNER` | Tolak void secara atomik → transaksi kembali `COMPLETED` + catat audit log | Fase 2 |

---

## 5. Offline-First Sync Engine (`sync`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `POST` | `/api/v1/sync/push` | `CASHIER` | Kirim batch transaksi, void request, & audit log lokal secara *idempotent* (`ON CONFLICT DO NOTHING`, *Accept & Flag* `AFTER_DEACTIVATION`, ACK per item) | Fase 3 |
| `POST` | `/api/v1/sync/pull` | `CASHIER` | Tarik pembaruan katalog, kategori, produk, diskon preset, dan status pengajuan void sejak cursor/waktu terakhir | Fase 3 |
| `GET` | `/api/v1/sync/status` | `CASHIER`, `OWNER` | Ringkasan waktu sync terakhir, status perangkat, dan jumlah batch/record | Fase 3 |
| `GET` | `/api/v1/sync/batches` | `OWNER` | Riwayat batch sinkronisasi semua tablet milik tenant | Fase 4 |

---

## 6. Outlets, Devices & Cashier Staff Management (`owner`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/api/v1/outlets` | `OWNER` | List outlet milik tenant | Fase 4 |
| `POST` | `/api/v1/outlets` | `OWNER` | Tambah outlet baru | Fase 4 |
| `GET` | `/api/v1/outlets/:id` | `OWNER` | Detail outlet | Fase 4 |
| `PATCH` | `/api/v1/outlets/:id` | `OWNER` | Ubah nama, alamat, timezone, atau status aktif outlet | Fase 4 |
| `GET` | `/api/v1/staff` | `OWNER` | List akun kasir milik tenant beserta tablet yang terikat | Fase 4 |
| `POST` | `/api/v1/staff` | `OWNER` | Daftarkan akun kasir baru + penugasan outlet | Fase 4 |
| `GET` | `/api/v1/staff/:id` | `OWNER` | Detail akun kasir | Fase 4 |
| `PATCH` | `/api/v1/staff/:id` | `OWNER` | Ubah nama, outlet, atau reset PIN kasir | Fase 4 |
| `POST` | `/api/v1/staff/:id/deactivate` | `OWNER` | Nonaktifkan akun kasir (`deactivated_at = NOW()`), revoke sesi aktif; transaksi offline berikutnya memicu `AFTER_DEACTIVATION` | Fase 2 |
| `POST` | `/api/v1/staff/:id/reactivate` | `OWNER` | Aktifkan kembali akun kasir | Fase 4 |
| `POST` | `/api/v1/devices/pairing-codes` | `OWNER`, `ADMIN` | Buat kode pairing sekali pakai untuk mengikat 1 tablet = 1 akun kasir (disimpan hash, ada `expires_at`) | Fase 2 |
| `GET` | `/api/v1/devices/pairing-codes` | `OWNER` | Lihat daftar kode pairing aktif/terpakai/kedaluwarsa | Fase 4 |
| `DELETE` | `/api/v1/devices/pairing-codes/:id` | `OWNER` | Batalkan kode pairing yang belum dipakai | Fase 4 |
| `GET` | `/api/v1/devices` | `OWNER` | List tablet terdaftar beserta `last_seen_at`, `last_synced_at`, `last_ip`, `last_wifi_ssid` | Fase 4 |
| `PATCH` | `/api/v1/devices/:id` | `OWNER` | Ubah nama/label tablet (`device_name`) | Fase 4 |
| `POST` | `/api/v1/devices/:id/revoke` | `OWNER` | Cabut akses tablet (hilang/diganti), revoke semua *refresh session* tablet tersebut | Fase 2 |

---

## 7. Dashboard Reports, Audit Log, Notifications & SSE (`reports`, `audit`, `realtime`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/api/v1/dashboard/overview` | `OWNER` | KPI ringkas: omzet bersih (`net_amount`), omzet kotor (`gross_amount`), total diskon, jumlah transaksi, jumlah void, top menu, status device | Fase 4 |
| `GET` | `/api/v1/reports/sales` | `OWNER` | Laporan penjualan per rentang waktu (`?group_by=hour/day/month`, `?outlet_id=`, `?from=`, `?to=`) | Fase 4 |
| `GET` | `/api/v1/reports/products` | `OWNER` | Laporan penjualan per produk & kategori | Fase 4 |
| `GET` | `/api/v1/reports/cashiers` | `OWNER` | Laporan performa penjualan & void per kasir | Fase 4 |
| `GET` | `/api/v1/reports/export` | `OWNER` | Export laporan transaksi/penjualan ke CSV | Fase 4 |
| `GET` | `/api/v1/audit-logs` | `OWNER` | List audit log **tenant** (*read-only, append-only*; filter `?action=`, `?actor_id=`, `?device_id=`, `?entity_type=`, `?origin=`, `?from=`, `?to=`) | Fase 2 |
| `GET` | `/api/v1/audit-logs/:id` | `OWNER` | Detail event audit termasuk `before_data`, `after_data`, `client_ip`, `device_ip`, `wifi_ssid`, koordinat, & `location_status` | Fase 2 |
| `GET` | `/api/v1/notifications` | `CASHIER`, `OWNER`, `ADMIN` | List notifikasi milik user aktif (support `?unread_only=true`) | Fase 4 |
| `PATCH` | `/api/v1/notifications/:id/read` | `CASHIER`, `OWNER`, `ADMIN` | Tandai satu notifikasi sudah dibaca | Fase 4 |
| `POST` | `/api/v1/notifications/read-all` | `CASHIER`, `OWNER`, `ADMIN` | Tandai semua notifikasi sudah dibaca | Fase 4 |
| `GET` | `/api/v1/realtime/stream` | `OWNER`, `ADMIN` | **SSE stream** update transaksi masuk, approval void, device offline/online, dan alert sync (bedakan `created_at_device` vs `received_at_server`) | Fase 4 |

---

## 8. Tenant Settings (`settings`)

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/api/v1/settings` | `OWNER` | Ambil profil bisnis, konfigurasi struk, batas offline, dan flag UI Android (mis. `discount_ui_enabled`) | Fase 4 |
| `PATCH` | `/api/v1/settings` | `OWNER` | Perbarui pengaturan tenant | Fase 4 |

---

## 9. Platform Admin (`admin` — Backend Sama, Middleware Khusus)

Semua endpoint di bawah ini diproteksi middleware `RequirePlatformAdmin()` (`role == 'PLATFORM_ADMIN'` dan `tenant_id IS NULL`).

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `GET` | `/api/v1/admin/overview` | `ADMIN` | Statistik kesehatan platform (total tenant aktif, total device, status sync global, error rate) | Fase 5 |
| `GET` | `/api/v1/admin/tenants` | `ADMIN` | List semua tenant di platform | Fase 5 |
| `POST` | `/api/v1/admin/tenants` | `ADMIN` | Buat tenant baru + outlet pertama + akun Owner awal (atomik `pgx.Tx`) | Fase 5 |
| `GET` | `/api/v1/admin/tenants/:id` | `ADMIN` | Detail tenant & ringkasan jumlah outlet/device (tanpa membuka detail transaksi bisnis) | Fase 5 |
| `PATCH` | `/api/v1/admin/tenants/:id` | `ADMIN` | Ubah profil atau status aktif/nonaktif tenant | Fase 5 |
| `GET` | `/api/v1/admin/users` | `ADMIN` | List akun `PLATFORM_ADMIN` | Fase 5 |
| `POST` | `/api/v1/admin/users` | `ADMIN` | Tambah akun `PLATFORM_ADMIN` baru | Fase 5 |
| `PATCH` | `/api/v1/admin/users/:id` | `ADMIN` | Nonaktifkan/perbarui akun `PLATFORM_ADMIN` | Fase 5 |
| `GET` | `/api/v1/admin/audit-logs` | `ADMIN` | Audit log **tingkat platform & keamanan** (append-only) | Fase 5 |
| `GET` | `/api/v1/admin/monitoring/devices` | `ADMIN` | Ringkasan kesehatan sync perangkat lintas tenant (hanya metadata teknis, bukan nominal/item transaksi) | Fase 5 |

---

## 10. Placeholder Fase 7 — QRIS Dinamis (Ditunda)

*Belum diimplementasikan di MVP. Dicatat di sini agar kontrak arsitektur sudah siap saat provider QRIS dipilih.*

| Method | Endpoint | Role | Fungsi | Fase |
|---|---|---|---|---|
| `POST` | `/api/v1/payments/qris` | `CASHIER` | Minta invoice/QR dinamis dari backend (wajib online) | Fase 7 |
| `GET` | `/api/v1/payments/:id/status` | `CASHIER`, `OWNER` | Cek status pembayaran QRIS (fallback polling) | Fase 7 |
| `POST` | `/api/v1/webhooks/qris/:provider` | `Public` (Signature Verified) | Terima callback pembayaran resmi dari provider (idempotent) | Fase 7 |
| `GET` | `/api/v1/payments/reconciliation` | `OWNER` | Laporan pencocokan pembayaran QRIS (`MATCHED` / `UNMATCHED`) | Fase 7 |

---

## Ringkasan Jumlah Endpoint
- **Fase 1 (Kasir Jalan End-to-End):** 11 endpoint.
- **Fase 2 (Auth, Pairing, Void & Audit):** 16 endpoint.
- **Fase 3 (Offline-First Sync Engine):** 3 endpoint.
- **Fase 4 (Owner Dashboard, CRUD, Reports, SSE):** 36 endpoint.
- **Fase 5 (Platform Admin):** 10 endpoint.
- **Total MVP (Fase 1–5):** **76 endpoint** (9 modul).
- **Ditunda (Fase 7 QRIS):** 4 endpoint.
