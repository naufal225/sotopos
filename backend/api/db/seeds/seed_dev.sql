-- SotoPOS Phase 1 Development Seed
-- Run after migration 000001_init_schema.up.sql. Idempotent via ON CONFLICT DO NOTHING.
-- Credentials below are LOCAL DEVELOPMENT ONLY:
--   - Platform Admin : admin@sotopos.local / Admin123!
--   - Owner          : ibu@warungsoto.local / Owner123!
--   - Cashier Andi   : pair using POST /api/v1/devices/pairing-codes; PIN 123456
-- No pairing code or paired device is seeded; pairing must go through the real flow.

BEGIN;

INSERT INTO tenants (id, name, slug, is_active)
VALUES (
    '01941000-0000-7000-8000-000000000001',
    'Warung Soto Ibu',
    'warung-soto-ibu',
    TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO outlets (id, tenant_id, code, name, address, timezone, is_active)
VALUES (
    '01941000-0000-7000-8000-000000000010',
    '01941000-0000-7000-8000-000000000001',
    'OUT-01',
    'Warung Soto Ibu - Cabang Utama',
    'Jl. Contoh Raya No. 12, Bekasi',
    'Asia/Jakarta',
    TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, tenant_id, role, full_name, email, password_hash, pin_hash, is_active)
VALUES
    (
        '01941000-0000-7000-8000-000000000100',
        NULL,
        'PLATFORM_ADMIN',
        'Admin Platform',
        'admin@sotopos.local',
        '$2a$10$GJmQrHaJZPJlrgM3g9TbueeWBo57eues5XTHS9KGXv0zVTqndIaZO',
        NULL,
        TRUE
    ),
    (
        '01941000-0000-7000-8000-000000000101',
        '01941000-0000-7000-8000-000000000001',
        'OWNER',
        'Ibu Sari',
        'ibu@warungsoto.local',
        '$2a$10$Iv/QVTYHRIcq90oc6bY5Q.IdaCbWrEiTIR5s6GkJjW/keZaUsWd5C',
        NULL,
        TRUE
    ),
    (
        '01941000-0000-7000-8000-000000000102',
        '01941000-0000-7000-8000-000000000001',
        'CASHIER',
        'Andi',
        NULL,
        NULL,
        '$2a$10$D8V/3E/zjDSCDkn8CKSS4eruk8PNNqLQd2DG01lojDBELab6kU78u',
        TRUE
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_outlets (user_id, outlet_id)
VALUES
    ('01941000-0000-7000-8000-000000000101', '01941000-0000-7000-8000-000000000010'),
    ('01941000-0000-7000-8000-000000000102', '01941000-0000-7000-8000-000000000010')
ON CONFLICT DO NOTHING;

INSERT INTO categories (id, tenant_id, name, sort_order, is_active)
VALUES
    ('01941000-0000-7000-8000-000000000301', '01941000-0000-7000-8000-000000000001', 'Soto',     1, TRUE),
    ('01941000-0000-7000-8000-000000000302', '01941000-0000-7000-8000-000000000001', 'Makanan',  2, TRUE),
    ('01941000-0000-7000-8000-000000000303', '01941000-0000-7000-8000-000000000001', 'Minuman',  3, TRUE),
    ('01941000-0000-7000-8000-000000000304', '01941000-0000-7000-8000-000000000001', 'Tambahan', 4, TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO products (id, tenant_id, category_id, sku, name, price, image_url, is_active, version)
VALUES
    ('01941000-0000-7000-8000-000000000401', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000301', 'SOT-AYM', 'Soto Ayam',    18000, '/static/products/soto-ayam.jpg',    TRUE, 1),
    ('01941000-0000-7000-8000-000000000402', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000301', 'SOT-DGG', 'Soto Daging',  22000, '/static/products/soto-daging.jpg',  TRUE, 1),
    ('01941000-0000-7000-8000-000000000403', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000301', 'SOT-BBT', 'Soto Babat',   20000, '/static/products/soto-babat.jpg',   TRUE, 1),
    ('01941000-0000-7000-8000-000000000404', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000301', 'SOT-CMP', 'Soto Campur',  25000, '/static/products/soto-campur.jpg',  TRUE, 1),
    ('01941000-0000-7000-8000-000000000405', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000302', 'MKN-NSI', 'Nasi Putih',    5000, '/static/products/nasi-putih.jpg',   TRUE, 1),
    ('01941000-0000-7000-8000-000000000406', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000304', 'TMB-KRP', 'Kerupuk',       2000, '/static/products/kerupuk.jpg',      TRUE, 1),
    ('01941000-0000-7000-8000-000000000407', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000303', 'MNM-THM', 'Teh Manis',     5000, '/static/products/teh-manis.jpg',    TRUE, 1),
    ('01941000-0000-7000-8000-000000000408', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000303', 'MNM-ETM', 'Es Teh Manis',  6000, '/static/products/es-teh-manis.jpg', TRUE, 1),
    ('01941000-0000-7000-8000-000000000409', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000303', 'MNM-EJR', 'Es Jeruk',      8000, '/static/products/es-jeruk.jpg',     TRUE, 1),
    ('01941000-0000-7000-8000-000000000410', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000303', 'MNM-AIR', 'Air Mineral',   4000, '/static/products/air-mineral.jpg',  TRUE, 1),
    ('01941000-0000-7000-8000-000000000411', '01941000-0000-7000-8000-000000000001', '01941000-0000-7000-8000-000000000301', 'SOT-ARS', 'Soto Arsip',   19000, NULL,                               FALSE, 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO discount_presets (id, tenant_id, name, discount_type, value, is_active)
VALUES
    ('01941000-0000-7000-8000-000000000501', '01941000-0000-7000-8000-000000000001', 'Promo 5%',        'PERCENT', 5,    TRUE),
    ('01941000-0000-7000-8000-000000000502', '01941000-0000-7000-8000-000000000001', 'Promo 10%',       'PERCENT', 10,   TRUE),
    ('01941000-0000-7000-8000-000000000503', '01941000-0000-7000-8000-000000000001', 'Potongan Rp5rb',  'FIXED',   5000, TRUE)
ON CONFLICT (id) DO NOTHING;

COMMIT;
