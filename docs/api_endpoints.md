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

> **Status implementasi backend (29 Des 2026):** 18 endpoint sudah aktif — 3 endpoint system/static + 15 endpoint auth, catalog, dan transactions. Endpoint lain dalam dokumen ini masih berupa kontrak rencana dan belum diimplementasikan. Kontrak lengkap versi aktif ada di Bagian 11.

> **Dokumentasi OpenAPI:** buka [docs/api-docs.html](api-docs.html) (Redoc, standalone) untuk tampilan interaktif. Sumber kontrak ada di [`contracts/openapi.yaml`](../contracts/openapi.yaml). Regenerate dengan:
> ```bash
> npx --yes @redocly/cli@latest lint contracts/openapi.yaml
> npx --yes @redocly/cli@latest build-docs contracts/openapi.yaml -o docs/api-docs.html
> ```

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

Catatan status: `login`, `pair`, `refresh`, `logout`, `me`, `pin/verify`, dan `POST /devices/pairing-codes` sudah diimplementasikan. `PATCH /auth/password` belum.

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

Catatan status: seluruh endpoint `GET` pada modul catalog sudah diimplementasikan. Endpoint mutasi (`POST`/`PATCH`/`DELETE`) belum.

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

Catatan status: `POST /transactions`, `GET /transactions`, dan `GET /transactions/:id` sudah diimplementasikan. Endpoint void belum.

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

Catatan status: `POST /devices/pairing-codes` sudah diimplementasikan di modul `auth` (role `OWNER` dan `PLATFORM_ADMIN`). Endpoint manajemen outlet/staff/device lainnya belum.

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

## 11. Kontrak Implementasi Backend (29 Des 2026)

### Konvensi Umum
- Semua endpoint `/api/v1/*` kecuali `login`, `pair`, `refresh` memerlukan header `Authorization: Bearer <access_token>`.
- Error body selalu JSON `{"error":"pesan"}`. Status: `400` validasi/body JSON, `401` auth/token tidak valid, `403` role/device tidak diizinkan, `404` resource tidak ditemukan atau bukan milik tenant, `409` konflik idempotency/target pairing, `410` kode pairing tidak valid/kedaluwarsa/sudah dipakai, `429` rate limit (`Retry-After: 1`), `500` tanpa detail internal.
- `access_token` JWT HS256 berlaku 1 jam (default) dan bersifat stateless; `refresh_token` opaque berlaku 7 hari (default), dirotasi sekali pakai, dan disimpan sebagai hash SHA-256. Logout/revoke mencabut refresh session; access token lama tetap valid sampai `exp` karena verifikasi JWT tidak membaca DB.
- Profil `user` berisi `id`, `role`, `full_name`, `email`, `tenant_id`, `outlet_id`, `device_id`. `AuthResponse` berisi `access_token`, `refresh_token`, `token_type` (`Bearer`), `expires_in`, `refresh_expires_in`, `user`.
- Rate limit in-memory per instance: login (`IP + email ternormalisasi`) 10/menit, pair (`IP`) 10/menit, refresh (`IP + fingerprint token`) 30/menit, PIN (`device + user`) 10/menit, buat kode pairing (`user + IP`) 10/menit, checkout (`device`) 120/menit.

### Auth & Pairing
- `POST /api/v1/auth/login` — body `{email, password}`; sukses `200` → `AuthResponse` untuk `OWNER` atau `PLATFORM_ADMIN` aktif. Email dinormalisasi lowercase+trim. Kredensial salah/role lain/tenant nonaktif → `401 {"error":"Invalid email or password"}`.
- `POST /api/v1/auth/pair` — body `{code, device_name, device_model?, android_version?}`; `device_name` wajib (maks 150), `device_model` maks 150, `android_version` maks 32. Kode 12 karakter Crockford Base32, tahan tanda hubung/spasi dan normalisasi `I/L→1`, `O→0`. Sukses `201` → field `AuthResponse` + `device:{id, device_code, device_name, device_model?, android_version?, device_token}`. Klaim atomik dalam satu `pgx.Tx`; device/session lama kasir yang sama di-revoke. Kode salah/kedaluwarsa/terpakai → `410`; target kasir/outlet tidak eligible → `409`.
- `POST /api/v1/auth/refresh` — body `{refresh_token}`; sukses `200` → `AuthResponse` dengan refresh token baru (rotasi di baris session yang sama). Token kosong → `400`; token tidak valid/kedaluwarsa/dicabut → `401`.
- `POST /api/v1/auth/logout` — perlu auth; mencabut refresh session milik `sid` dan mencatat audit; sukses `204` tanpa body.
- `GET /api/v1/auth/me` — perlu auth; sukses `200` → profil `user` + `device` (objek device atau `null`). User nonaktif, role/tenant tidak cocok, atau device nonaktif → `401`.
- `POST /api/v1/auth/pin/verify` — role `CASHIER` + device; body `{pin}` 4–8 digit; sukses `200 {"valid":true}`; PIN salah → `401 {"error":"Invalid PIN"}`; PIN belum diatur → `409`; format salah → `400`.
- `POST /api/v1/devices/pairing-codes` — role `OWNER` atau `PLATFORM_ADMIN`; body `{cashier_user_id, outlet_id, expires_in_minutes?}`; default TTL 15 menit, maksimum 60 menit, maksimum 5 kode aktif per kasir. Sukses `201` → `{id, tenant_id, outlet_id, cashier_user_id, code, expires_at}`; `code` plaintext hanya dikembalikan sekali dan disimpan sebagai HMAC-SHA-256 dengan `PAIRING_CODE_PEPPER`. Target tidak ditemukan/bukan tenant Owner → `404`; kode aktif berlebih → `409`.

### Catalog
- Role yang diizinkan: `CASHIER`, `OWNER`; `PLATFORM_ADMIN` → `403`.
- `GET /api/v1/catalog` → `200 {categories:[...], products:[...], discount_presets:[...]}` hanya yang aktif; kategori urut `sort_order, name`, produk urut `sort_order kategori, name`.
- `GET /api/v1/categories` → `200 {categories:[...]}`.
- `GET /api/v1/products?category_id=&q=&is_active=` → `200 {products:[...]}`. Default hanya produk aktif. `is_active=false` hanya untuk `OWNER`; `CASHIER` → `403`. `q` maks 100 karakter; UUID/bool tidak valid → `400`. Produk berisi `id`, `category_id`, `category_name`, `sku`, `name`, `price`, `image_url`, `is_active`, `version`.
- `GET /api/v1/products/:id` → `200` detail produk; `CASHIER` meminta produk nonaktif atau produk tenant lain → `404`; `OWNER` dapat melihat produk nonaktif tenantnya.
- `GET /api/v1/discount-presets` → `200 {discount_presets:[...]}` hanya aktif; field `id`, `name`, `discount_type` (`PERCENT`/`FIXED`), `value`, `is_active`.

### Transactions
- `POST /api/v1/transactions` — khusus `CASHIER` dengan device aktif.
  - Body: `id` (UUIDv7), `order_type` (`DINE_IN`/`TAKEAWAY`), `items:[{product_id, quantity}]` (1–100 item unik, quantity 1–1000), `discount_preset_id?` (UUID aktif milik tenant), `payment:{method:"CASH", received_amount}` (`received_amount` wajib ≥ 0), `context?` `{wifi_ssid? (maks 128), latitude?, longitude?, location_status?}`.
  - Server mengabaikan harga dari client: mengambil harga/kategori/nama produk aktif, menghitung `line_total`, `gross_amount`, `discount_amount` (`PERCENT` floored atau `FIXED` capped pada gross), `net_amount = gross - discount`, `change_amount = received - net`, dan snapshot item. `context.location_status` default `UNAVAILABLE`; koordinat harus berpasangan, finite, dalam rentang, dan berstatus `AVAILABLE`; status valid `AVAILABLE`/`DENIED`/`UNAVAILABLE`.
  - Sukses transaksi baru → `201 {transaction, replayed:false}`. Replay identik (cashier, outlet, device, order_type, discount_preset_id, himpunan product_id+quantity, method, received_amount) → `200 {transaction, replayed:true}` dengan snapshot lama. ID sama tapi isi berbeda → `409`. Underpayment, produk/diskon tidak valid, validasi lain → `400`.
  - Objek `transaction` berisi `id`, `outlet_id`, `cashier_id`, `device_id`, `receipt_number` (`TRX-` + 32 hex), `order_type`, `status`, `gross_amount`, `discount_preset_id`, `discount_name`, `discount_amount`, `net_amount`, `origin` (`ONLINE`), `offline_flag` (`NONE`), `created_at_device`, `received_at_server`, `device_name`, `created_ip_device`, `sync_request_ip`, `wifi_ssid`, `latitude`, `longitude`, `location_status`, `created_at`, `updated_at`, `items:[...]`, `payments:[...]`, `void_requests:[...]`. Item berisi snapshot `product_id`, `product_name`, `category_name`, `unit_price`, `quantity`, `line_total`; payment berisi `method`, `amount`, `received_amount`, `change_amount`, `status`.
  - Belum ada di Fase 1: field harga dari client, QRIS, void, dan sync push.
- `GET /api/v1/transactions` — `CASHIER` hanya transaksi miliknya; `OWNER` seluruh transaksi tenant. Filter query: `outlet_id` (UUID), `cashier_id` (UUID; diabaikan untuk `CASHIER`), `status` (`COMPLETED`/`VOID_PENDING`/`VOID`), `method` (`CASH`/`QRIS`), `offline_flag` (`NONE`/`AFTER_DEACTIVATION`), `q` (maks 100, pencarian `receipt_number`), `from`/`to` (RFC3339, dibandingkan ke `created_at_device`), `limit` (default 20, 1–100), `cursor`. Cursor opaque base64url berisi `unix_microseconds:uuid` untuk keyset pagination `(created_at_device DESC, id DESC)`. Respons `200 {items:[{id, outlet_id, cashier_id, device_id, receipt_number, order_type, status, gross_amount, discount_amount, net_amount, origin, offline_flag, created_at_device, received_at_server}], next_cursor?}`. Nilai filter invalid → `400`.
- `GET /api/v1/transactions/:id` — `CASHIER` hanya transaksi miliknya (jika bukan miliknya → `404`); `OWNER` hanya dalam tenantnya; detail memuat objek lengkap di atas termasuk item snapshot, payment, konteks perangkat/lokasi, dan void request. UUID invalid → `400`.

---

## Ringkasan Jumlah Endpoint
- **Sudah diimplementasikan (29 Des 2026):** 18 endpoint = 3 system/static + 7 auth/pairing + 5 catalog GET + 3 transactions.
- **Fase 1 (Kasir Jalan End-to-End):** 11 endpoint.
- **Fase 2 (Auth, Pairing, Void & Audit):** 16 endpoint.
- **Fase 3 (Offline-First Sync Engine):** 3 endpoint.
- **Fase 4 (Owner Dashboard, CRUD, Reports, SSE):** 36 endpoint.
- **Fase 5 (Platform Admin):** 10 endpoint.
- **Total MVP (Fase 1–5):** **76 endpoint** (9 modul).
- **Ditunda (Fase 7 QRIS):** 4 endpoint.
