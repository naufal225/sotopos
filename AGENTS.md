AGENTS.md — SotoPOS Monorepo

Aturan kerja wajib untuk semua AI coding agent dan kontributor di monorepo SotoPOS (nama kerja; dapat diubah saat branding final). Baca seluruh dokumen ini dan docs/architecture/invariants.md sebelum menulis atau memodifikasi kode.

1. Gambaran Produk & Ruang Lingkup

Produk: Aplikasi Point of Sale (POS) offline-first untuk warung makan Indonesia, dirancang multi-tenant dan multi-outlet ready.

Alur utama: Direct checkout saja (Katalog → Keranjang → Checkout → Sukses Transaksi).

Fitur yang DILARANG ditambahkan pada MVP (kecuali diminta eksplisit):

Open bill / tagihan terbuka.

Manajemen meja / nomor meja.

Shift kasir / input modal awal / petty cash.

Role Manager / Supervisor.

Microservices atau message broker berat.

Integrasi provider QRIS spesifik (ditunda).

Fitur AI kamera/mikrofon.

2. Tech Stack Terkunci

Backend (backend/api/): Go modular monolith, Gin, pgx/v5, SQLC, golang-migrate, PostgreSQL, golang-jwt/jwt/v5, golang.org/x/crypto (bcrypt), google/uuid (UUIDv7), log/slog, testify.

Cashier App (apps/cashier-android/): Android native Kotlin + Jetpack Compose, Room (local DB), WorkManager + custom Sync Engine, Android Keystore.

Web Dashboard (apps/web/): 1 repo React + TypeScript untuk Owner dan Platform Admin (dipisah lewat route & guard middleware).

Real-time: Server-Sent Events (SSE) dari backend Go.

Fase 1 storage gambar: Folder lokal backend backend/api/storage/products/ disajikan lewat /static/products/*.

3. Aturan Domain & Keamanan Wajib (Non-Negotiable)

3 Role saja: PLATFORM_ADMIN, OWNER, CASHIER.

Isolasi Multi-Tenant: tenant_id, outlet_id, dan cashier_id wajib diambil dari auth context/middleware, tidak pernah dipercaya dari JSON body/query parameter client.

Platform Admin: Satu backend Go yang sama, dipisahkan lewat middleware otorisasi. Platform Admin tidak otomatis punya akses bebas ke detail transaksi bisnis tenant.

1 Tablet = 1 Akun Kasir:

Owner & Platform Admin login via email + password.

Cashier di Android menggunakan kode pairing sekali pakai + token perangkat (Android Keystore), dengan PIN opsional untuk membuka aplikasi harian.

Token & Offline Limit: Access token 1 jam, refresh token 7 hari. Batas maksimal offline 7 hari; lewat 7 hari aplikasi menahan transaksi baru (read-only / Sync Required) tanpa menghapus antrean Room.

Uang & Nama Kolom Baku:

Semua nominal uang wajib int64 / BIGINT satuan Rupiah (dilarang float32/float64/DOUBLE).

Gunakan nama kolom baku: gross_amount (total kotor sebelum diskon), discount_amount, net_amount (total bersih dibayar), dan line_total (per baris transaction_items).

transaction_items wajib menyimpan snapshot harga & nama produk lokal saat transaksi terjadi (tidak boleh tertimpa perubahan harga server).

Void Wajib Approval Owner: Kasir hanya bisa mengajukan void (VOID_PENDING) dengan alasan wajib. Hanya Owner yang bisa APPROVED / REJECTED. Transaksi tidak pernah di-hard-delete.

Diskon Preset (UI Hidden): Hanya mendukung diskon preset di database/backend. Di Android, UI section diskon disembunyikan dulu lewat feature flag.

Abstraksi Printer: Pertahankan interface minimal ReceiptPrinter (connect, printReceipt, testPrint) dengan implementasi no-op/mock di Android.

Audit Best-Effort: Catat device_name, client_ip (IP real via Gin SetTrustedProxies), device_ip, wifi_ssid, latitude, longitude, dan location_status. Jika izin lokasi/GPS mati di Android, transaksi tetap jalan dengan location_status sesuai kondisi.

Data Access: Wajib menggunakan SQLC; dilarang menggabungkan string SQL manual.

4. Pedoman UI/UX (Cashier Android & Web)

Palet warna: Primary #14532D, Secondary #FFF8EB, Accent #F59E0B, Background #F8FAFC, Text #1F2937.

Tipografi: Inter / sans-serif modern; gunakan tabular-nums untuk harga dan total.

Responsive Android: Tablet landscape split 60% katalog / 40% keranjang; smartphone portrait grid 2 kolom + floating cart button + bottom sheet.

Touch targets: Minimal 48dp agar nyaman ditekan jari.

Tanpa analytics di layar kasir: Jangan menaruh grafik/dashboard owner di halaman POS.

Status sinkronisasi jujur: Bedakan Online (hijau), Offline (oranye), Sync pending (kuning), dan jangan tampilkan transaksi offline sebagai sudah diterima server.

5. Verification Gate (Wajib Dijalankan Sebelum Menyatakan Tugas Selesai)

Backend (backend/api/):

sqlc generate
go vet ./...
go test -race ./...
govulncheck ./...


Web (apps/web/):

npx tsc --noEmit
npm run build


Android (apps/cashier-android/):

./gradlew testDebugUnitTest


6. Format Kerja Agent

Kerjakan per vertical slice kecil; ikuti pola golden module yang sudah disetujui.

Untuk setiap perubahan DB, buat pasangan migrasi up dan down (golang-migrate) dan pastikan up → down → up sukses.

Jangan menelan error secara diam-diam, jangan membocorkan SQL error/stack trace ke response HTTP, dan jangan pernah melakukan git commit secret/file .env.

Saat melaporkan selesai, ringkas: file yang diubah, invariant mana yang relevan, dan hasil perintah verification gate di atas.