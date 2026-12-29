Arsitektur & Technical Invariants — SotoPOS

Dokumen ini mendefinisikan aturan teknis (invariants) yang harus selalu benar di seluruh backend Go, database PostgreSQL, aplikasi Android, dan dashboard web. Setiap PR atau perubahan oleh AI agent wajib diverifikasi terhadap poin-poin di bawah ini.

1. Concurrency & Race Condition Safety

Checkout Atomik: Penyimpanan transactions, transaction_items, payments, dan audit_logs dalam 1 transaksi POS wajib dibungkus satu database transaction (pgx.Tx). Jika satu langkah gagal, seluruhnya di-rollback.

Penggunaan Kode Pairing Sekali Pakai: Klaim device_pairing_codes harus memakai atomic conditional update di dalam pgx.Tx:

UPDATE device_pairing_codes
SET used_at = NOW(), used_by_device_id = $2
WHERE id = $1 AND used_at IS NULL AND expires_at > NOW()
RETURNING id;


Jika tidak ada baris yang kembali, kembalikan 409 Conflict / 410 Gone.

Approval / Rejection Void: Perubahan status void_requests wajib atomik:

UPDATE void_requests
SET status = $2, reviewed_by = $3, review_note = $4, reviewed_at = NOW()
WHERE id = $1 AND tenant_id = $5 AND status = 'PENDING'
RETURNING transaction_id;


Lalu update transactions.status menjadi VOID (jika APPROVED) atau kembali ke COMPLETED (jika REJECTED) dalam transaksi DB yang sama.

1 Tablet Aktif per Kasir: Dijaga di level PostgreSQL oleh partial unique index uq_devices_active_cashier. Saat pairing tablet baru untuk kasir yang sama, revoke tablet lama terlebih dahulu dalam satu pgx.Tx sebelum insert tablet baru.

Double-submit UI: Tombol Checkout, Konfirmasi Pembayaran, dan Approve Void harus di-disable selama request berjalan (isProcessing) dan backend tetap aman berkat idempotency key.

Wajib go test -race ./...: Setiap package Go yang menyentuh state bersama (SSE hub, cache, worker) wajib lulus race detector.

2. Idempotency & Offline-First Sync

Client-Generated ID: transactions.id, transaction_items.id, dan payments.id dibuat di sisi Android menggunakan UUIDv7 (berurutan waktu, ramah index B-tree Postgres).

Idempotent Sync Push: POST /api/v1/sync/push wajib aman dijalankan berulang kali:

Gunakan INSERT INTO transactions (...) VALUES (...) ON CONFLICT (id) DO NOTHING.

Jika transaksi dengan id sama sudah ada di server (dan tenant_id cocok), anggap ACK sukses (ALREADY_SYNCED) tanpa menggandakan item/payment atau mengembalikan error 500.

Kembalikan status ACK per item (SYNCED, ALREADY_SYNCED, FLAGGED, FAILED) sehingga satu item gagal tidak memblokir item lain dalam batch.

Snapshot Harga Terkunci: Server tidak boleh menghitung ulang unit_price dari master products saat menerima transaksi offline. Server memvalidasi konsistensi matematis internal payload:

line_total == unit_price * quantity

gross_amount == SUM(line_total)

net_amount == GREATEST(0, gross_amount - discount_amount)

Akun Dinonaktifkan Saat Offline (Accept & Flag):

Jika transaksi offline dibuat (created_at_device) setelah users.deactivated_at, transaksi tetap diterima dan disimpan dengan offline_flag = 'AFTER_DEACTIVATION' agar uang fisik tetap tercatat dan Owner mendapat notifikasi.

Pada response sync yang sama, server mengembalikan instruksi session revoked sehingga tablet berhenti menerima transaksi baru.

Batas Offline 7 Hari: Aplikasi Android menolak pembuatan transaksi baru jika now - last_successful_sync > 7 hari, namun dilarang menghapus antrean Room lokal.

3. Uang, Waktu & Presisi Data

Integer Rupiah: Seluruh perhitungan uang menggunakan int64 di Go, Long di Kotlin, dan BIGINT di PostgreSQL. Dilarang memakai float32, float64, Double, atau NUMERIC tanpa alasan khusus.

Non-negative Checks: Validasi di Go dan CHECK (>= 0) di PostgreSQL.

Timestamp:

Simpan selalu dalam UTC (TIMESTAMPTZ).

Konversi ke zona waktu outlet (Asia/Jakarta / WIB) hanya di layer presentasi (Android / Web).

Pisahkan tegas created_at_device (waktu transaksi terjadi) dan received_at_server (waktu diterima server). Dashboard/SSE tidak boleh menampilkan transaksi offline yang baru sync seolah-olah terjadi saat itu juga.

4. Security & Multi-Tenant Isolation

Server-Side Tenancy: Setiap query SQLC untuk data tenant wajib menyertakan WHERE tenant_id = $1 (dan outlet_id bila berlaku). Dilarang mengakses resource hanya berdasarkan id tanpa filter tenant_id.

Anti Cross-Tenant Leak: Setiap endpoint detail (GET/PATCH/DELETE /:id) yang diakses user tenant lain wajib mengembalikan 404 Not Found atau 403 Forbidden. Wajib ada integration test otomatis untuk skenario Tenant A mengakses data Tenant B.

Pemisahan Platform Admin: Middleware khusus memeriksa role == 'PLATFORM_ADMIN' dan tenant_id IS NULL. Endpoint bisnis tenant tidak otomatis terbuka untuk Platform Admin tanpa alasan/audit support yang eksplisit.

Trusted Proxies & IP Real:

Konfigurasikan r.SetTrustedProxies(...) di Gin hanya dari env TRUSTED_PROXIES (default nil jika tidak ada proxy).

Dilarang mempercayai 0.0.0.0/0.

Pisahkan created_ip_device (IP saat transaksi dibuat) dan sync_request_ip / client_ip (IP request saat sampai ke server).

Secrets & Hashing:

Password, PIN kasir, refresh token, pairing code, dan device token hanya disimpan dalam bentuk hash (bcrypt / SHA-256 + salt kuat untuk token acak berentropi tinggi).

Access token JWT berumur 1 jam, refresh token 7 hari dengan rotasi & revocation di tabel refresh_sessions.

Android menyimpan device token & kunci kriptografi di Android Keystore.

Audit Log Append-Only: Dilarang membuat endpoint PUT, PATCH, atau DELETE untuk tabel audit_logs.

Error Handling Aman: Response API tidak boleh memuat stack trace, SQL query, atau detail internal driver database. Log detail error hanya di server menggunakan log/slog disertai correlation_id.

Static Image Upload (Pasca-Fase 1): Saat fitur upload gambar produk ditambahkan di dashboard Owner, validasi MIME type asli (magic bytes), batasi ukuran file, generate nama file UUID baru (jangan gunakan nama asli dari user), dan cegah path traversal.

5. Escalation & Review Checklist (Untuk Agent Reviewer)

Sebelum perubahan di-merge, periksa:

[ ] Ada query SQL yang lupa WHERE tenant_id = ??

[ ] Ada nominal uang yang memakai float / number desimal atau masih memakai nama lama subtotal_amount/total_amount?

[ ] Ada multi-write ke database tanpa pgx.Tx?

[ ] Ada endpoint sync/push, pairing, atau void yang tidak tahan retry atau concurrent request?

[ ] Ada logic bisnis yang secara tidak sengaja memperkenalkan open bill, table, shift, atau Manager role?

[ ] Apakah go test -race ./... dan sqlc generate berjalan bersih?