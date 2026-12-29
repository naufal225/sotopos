-- SotoPOS Initial Schema (golang-migrate)
-- Aligned with decisions as of 2026-12-29:
-- - Multi-tenant & multi-outlet ready (server-side isolation via tenant_id / outlet_id)
-- - 3 roles only: PLATFORM_ADMIN, OWNER, CASHIER (no Manager role)
-- - 1 tablet = 1 cashier account (one-time pairing code + optional daily PIN)
-- - Direct checkout only (NO open bills, NO tables, NO shifts/opening cash modal)
-- - Void requires Owner approval (transactions are never hard-deleted)
-- - Discount presets only (UI hidden on Android until needed)
-- - Money stored strictly as BIGINT in Rupiah (no floats)
-- - Timestamps stored in TIMESTAMPTZ (UTC)
-- - Offline-first idempotency (client-generated UUID PKs on transactions/items/payments)
-- - Best-effort audit fields: device_name, real IP, wifi_ssid, latitude/longitude, location_status
-- - QRIS-ready payments schema (provider integration deferred)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------------------------------------------------------------------------
-- ENUMS
-- ---------------------------------------------------------------------------
CREATE TYPE user_role AS ENUM ('PLATFORM_ADMIN', 'OWNER', 'CASHIER');
CREATE TYPE order_type AS ENUM ('DINE_IN', 'TAKEAWAY');
CREATE TYPE transaction_status AS ENUM ('COMPLETED', 'VOID_PENDING', 'VOID');
CREATE TYPE payment_method AS ENUM ('CASH', 'QRIS');
CREATE TYPE payment_status AS ENUM ('PENDING', 'PAID', 'EXPIRED', 'FAILED', 'REFUNDED');
CREATE TYPE discount_type AS ENUM ('PERCENT', 'FIXED');
CREATE TYPE void_request_status AS ENUM ('PENDING', 'APPROVED', 'REJECTED');
CREATE TYPE location_status AS ENUM ('AVAILABLE', 'DENIED', 'UNAVAILABLE');
CREATE TYPE audit_origin AS ENUM ('ONLINE', 'OFFLINE');
CREATE TYPE offline_flag AS ENUM ('NONE', 'AFTER_DEACTIVATION');

-- ---------------------------------------------------------------------------
-- HELPER TRIGGER FOR updated_at
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------------
-- TENANCY & OUTLETS
-- ---------------------------------------------------------------------------
CREATE TABLE tenants (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(150) NOT NULL,
    slug        VARCHAR(100) NOT NULL UNIQUE,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_tenants_updated_at
BEFORE UPDATE ON tenants
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE outlets (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code        VARCHAR(32) NOT NULL,
    name        VARCHAR(150) NOT NULL,
    address     TEXT,
    timezone    VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_outlets_tenant_id ON outlets(tenant_id);

CREATE TRIGGER trg_outlets_updated_at
BEFORE UPDATE ON outlets
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- USERS, DEVICES, PAIRING CODES & REFRESH SESSIONS
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL allowed only for PLATFORM_ADMIN
    tenant_id       UUID REFERENCES tenants(id) ON DELETE RESTRICT,
    role            user_role NOT NULL,
    full_name       VARCHAR(150) NOT NULL,
    -- Required for OWNER / PLATFORM_ADMIN login (email + password)
    email           VARCHAR(255) UNIQUE,
    password_hash   TEXT,
    -- Optional daily PIN hash for CASHIER on paired Android tablet
    pin_hash        TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    deactivated_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_platform_admin_tenant CHECK (
        (role = 'PLATFORM_ADMIN' AND tenant_id IS NULL) OR
        (role IN ('OWNER', 'CASHIER') AND tenant_id IS NOT NULL)
    ),
    CONSTRAINT chk_web_credentials CHECK (
        role = 'CASHIER' OR (email IS NOT NULL AND password_hash IS NOT NULL)
    )
);

CREATE INDEX idx_users_tenant_role ON users(tenant_id, role);

CREATE TRIGGER trg_users_updated_at
BEFORE UPDATE ON users
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE user_outlets (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    outlet_id   UUID NOT NULL REFERENCES outlets(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, outlet_id)
);

-- 1 tablet = 1 cashier account (enforced by partial unique index below)
CREATE TABLE devices (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID NOT NULL REFERENCES outlets(id) ON DELETE RESTRICT,
    cashier_user_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    device_code         VARCHAR(32) NOT NULL,
    device_name         VARCHAR(150) NOT NULL,
    device_model        VARCHAR(150),
    android_version     VARCHAR(32),
    -- Hashed device credential / secret stored in Android Keystore
    device_token_hash   TEXT NOT NULL,
    last_ip             INET,
    last_wifi_ssid      VARCHAR(128),
    last_seen_at        TIMESTAMPTZ,
    last_synced_at      TIMESTAMPTZ,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    revoked_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, device_code)
);

-- Enforce 1 active tablet per cashier account
CREATE UNIQUE INDEX uq_devices_active_cashier
ON devices(cashier_user_id)
WHERE is_active = TRUE AND revoked_at IS NULL;

CREATE INDEX idx_devices_tenant_outlet ON devices(tenant_id, outlet_id);

CREATE TRIGGER trg_devices_updated_at
BEFORE UPDATE ON devices
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One-time pairing / activation code generated by Owner or Platform Admin
CREATE TABLE device_pairing_codes (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID NOT NULL REFERENCES outlets(id) ON DELETE RESTRICT,
    cashier_user_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    code_hash           TEXT NOT NULL UNIQUE,
    created_by_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    expires_at          TIMESTAMPTZ NOT NULL,
    used_at             TIMESTAMPTZ,
    used_by_device_id   UUID REFERENCES devices(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_pairing_codes_cashier ON device_pairing_codes(cashier_user_id, expires_at);

-- Refresh sessions (Access token: 1 hour JWT, Refresh token: 7 days)
CREATE TABLE refresh_sessions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id   UUID REFERENCES devices(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    client_ip   INET,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_refresh_sessions_user ON refresh_sessions(user_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_refresh_sessions_device ON refresh_sessions(device_id) WHERE revoked_at IS NULL;

-- ---------------------------------------------------------------------------
-- CATALOG & PRESET DISCOUNTS
-- ---------------------------------------------------------------------------
CREATE TABLE categories (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    name        VARCHAR(100) NOT NULL,
    sort_order  INT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE INDEX idx_categories_tenant ON categories(tenant_id, sort_order);

CREATE TRIGGER trg_categories_updated_at
BEFORE UPDATE ON categories
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE products (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    category_id     UUID NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    sku             VARCHAR(64),
    name            VARCHAR(150) NOT NULL,
    price           BIGINT NOT NULL CHECK (price >= 0),
    image_url       TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    version         INT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, sku)
);

CREATE INDEX idx_products_tenant_category ON products(tenant_id, category_id) WHERE is_active = TRUE;

CREATE TRIGGER trg_products_updated_at
BEFORE UPDATE ON products
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Preset discounts only (Android UI hidden initially via feature flag)
CREATE TABLE discount_presets (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    name            VARCHAR(100) NOT NULL,
    discount_type   discount_type NOT NULL,
    -- If PERCENT: 1..100; if FIXED: integer Rupiah amount
    value           BIGINT NOT NULL CHECK (value > 0),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name),
    CONSTRAINT chk_discount_percent_range CHECK (
        discount_type <> 'PERCENT' OR value <= 100
    )
);

CREATE INDEX idx_discount_presets_tenant ON discount_presets(tenant_id) WHERE is_active = TRUE;

CREATE TRIGGER trg_discount_presets_updated_at
BEFORE UPDATE ON discount_presets
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- TRANSACTIONS, ITEMS (PRICE SNAPSHOT) & PAYMENTS
-- ---------------------------------------------------------------------------
CREATE TABLE transactions (
    -- Client-generated UUID (UUIDv7 recommended) for offline idempotency
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID NOT NULL REFERENCES outlets(id) ON DELETE RESTRICT,
    cashier_id          UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    device_id           UUID NOT NULL REFERENCES devices(id) ON DELETE RESTRICT,
    receipt_number      VARCHAR(64) NOT NULL,
    order_type          order_type NOT NULL DEFAULT 'DINE_IN',
    status              transaction_status NOT NULL DEFAULT 'COMPLETED',
    gross_amount        BIGINT NOT NULL CHECK (gross_amount >= 0),
    discount_preset_id  UUID REFERENCES discount_presets(id) ON DELETE SET NULL,
    discount_name       VARCHAR(100),
    discount_amount     BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    net_amount          BIGINT NOT NULL CHECK (net_amount >= 0),
    -- Origin & sync metadata
    origin              audit_origin NOT NULL,
    offline_flag        offline_flag NOT NULL DEFAULT 'NONE',
    created_at_device   TIMESTAMPTZ NOT NULL,
    received_at_server  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Best-effort device/network/location context captured at checkout time
    device_name         VARCHAR(150),
    created_ip_device   INET,
    sync_request_ip     INET,
    wifi_ssid           VARCHAR(128),
    latitude            DOUBLE PRECISION,
    longitude           DOUBLE PRECISION,
    location_status     location_status NOT NULL DEFAULT 'UNAVAILABLE',
    correlation_id      UUID,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, receipt_number),
    CONSTRAINT chk_transaction_net CHECK (net_amount = GREATEST(0, gross_amount - discount_amount))
);

CREATE INDEX idx_transactions_tenant_created ON transactions(tenant_id, created_at_device DESC);
CREATE INDEX idx_transactions_outlet_created ON transactions(outlet_id, created_at_device DESC);
CREATE INDEX idx_transactions_cashier ON transactions(cashier_id, created_at_device DESC);
CREATE INDEX idx_transactions_status ON transactions(tenant_id, status);
CREATE INDEX idx_transactions_offline_flag ON transactions(tenant_id, offline_flag) WHERE offline_flag <> 'NONE';

CREATE TRIGGER trg_transactions_updated_at
BEFORE UPDATE ON transactions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE transaction_items (
    id                  UUID PRIMARY KEY,
    transaction_id      UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    product_id          UUID REFERENCES products(id) ON DELETE SET NULL,
    -- Locked local snapshot at the time of transaction
    product_name        VARCHAR(150) NOT NULL,
    category_name       VARCHAR(100) NOT NULL,
    unit_price          BIGINT NOT NULL CHECK (unit_price >= 0),
    quantity            INT NOT NULL CHECK (quantity > 0),
    line_total          BIGINT NOT NULL CHECK (line_total >= 0),
    CONSTRAINT chk_item_line_total CHECK (line_total = unit_price * quantity)
);

CREATE INDEX idx_transaction_items_tx_id ON transaction_items(transaction_id);

-- 1:N to stay future-proof for QRIS & split payments
CREATE TABLE payments (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    transaction_id      UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    method              payment_method NOT NULL,
    amount              BIGINT NOT NULL CHECK (amount >= 0),
    received_amount     BIGINT NOT NULL CHECK (received_amount >= 0),
    change_amount       BIGINT NOT NULL DEFAULT 0 CHECK (change_amount >= 0),
    status              payment_status NOT NULL DEFAULT 'PAID',
    -- Optional fields for future QRIS provider integration
    provider            VARCHAR(64),
    provider_invoice_id VARCHAR(150),
    provider_reference  VARCHAR(150),
    paid_at             TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payments_transaction_id ON payments(transaction_id);
CREATE INDEX idx_payments_tenant_method ON payments(tenant_id, method, status);
CREATE UNIQUE INDEX uq_payments_provider_invoice
ON payments(provider, provider_invoice_id)
WHERE provider IS NOT NULL AND provider_invoice_id IS NOT NULL;

CREATE TRIGGER trg_payments_updated_at
BEFORE UPDATE ON payments
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- VOID REQUESTS (OWNER APPROVAL REQUIRED)
-- ---------------------------------------------------------------------------
CREATE TABLE void_requests (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID NOT NULL REFERENCES outlets(id) ON DELETE RESTRICT,
    transaction_id      UUID NOT NULL REFERENCES transactions(id) ON DELETE RESTRICT,
    requested_by        UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason              TEXT NOT NULL,
    status              void_request_status NOT NULL DEFAULT 'PENDING',
    reviewed_by         UUID REFERENCES users(id) ON DELETE RESTRICT,
    review_note         TEXT,
    requested_at        TIMESTAMPTZ NOT NULL,
    reviewed_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Prevent multiple simultaneous pending void requests for the same transaction
CREATE UNIQUE INDEX uq_void_requests_pending_tx
ON void_requests(transaction_id)
WHERE status = 'PENDING';

CREATE INDEX idx_void_requests_tenant_status ON void_requests(tenant_id, status, requested_at DESC);

CREATE TRIGGER trg_void_requests_updated_at
BEFORE UPDATE ON void_requests
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- SYNC BATCHES, AUDIT LOGS (APPEND-ONLY) & NOTIFICATIONS
-- ---------------------------------------------------------------------------
CREATE TABLE sync_batches (
    id                  UUID PRIMARY KEY,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID NOT NULL REFERENCES outlets(id) ON DELETE RESTRICT,
    device_id           UUID NOT NULL REFERENCES devices(id) ON DELETE RESTRICT,
    record_count        INT NOT NULL CHECK (record_count >= 0),
    accepted_count      INT NOT NULL DEFAULT 0 CHECK (accepted_count >= 0),
    flagged_count       INT NOT NULL DEFAULT 0 CHECK (flagged_count >= 0),
    failed_count        INT NOT NULL DEFAULT 0 CHECK (failed_count >= 0),
    sync_request_ip     INET,
    wifi_ssid           VARCHAR(128),
    received_at_server  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sync_batches_device ON sync_batches(device_id, received_at_server DESC);

-- Append-only audit log capturing device name, real IP, Wi-Fi SSID & location
CREATE TABLE audit_logs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL allowed for platform-level events
    tenant_id           UUID REFERENCES tenants(id) ON DELETE RESTRICT,
    outlet_id           UUID REFERENCES outlets(id) ON DELETE RESTRICT,
    actor_user_id       UUID REFERENCES users(id) ON DELETE SET NULL,
    device_id           UUID REFERENCES devices(id) ON DELETE SET NULL,
    device_name         VARCHAR(150),
    action              VARCHAR(100) NOT NULL,
    entity_type         VARCHAR(64) NOT NULL,
    entity_id           UUID,
    before_data         JSONB,
    after_data          JSONB,
    reason              TEXT,
    client_ip           INET,
    device_ip           INET,
    wifi_ssid           VARCHAR(128),
    latitude            DOUBLE PRECISION,
    longitude           DOUBLE PRECISION,
    location_status     location_status NOT NULL DEFAULT 'UNAVAILABLE',
    origin              audit_origin NOT NULL DEFAULT 'ONLINE',
    correlation_id      UUID,
    created_at_device   TIMESTAMPTZ,
    received_at_server  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_tenant_time ON audit_logs(tenant_id, received_at_server DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs(entity_type, entity_id);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_user_id, received_at_server DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs(action, received_at_server DESC);

CREATE TABLE notifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID REFERENCES tenants(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title           VARCHAR(150) NOT NULL,
    body            TEXT NOT NULL,
    type            VARCHAR(64) NOT NULL,
    entity_type     VARCHAR(64),
    entity_id       UUID,
    read_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user_unread ON notifications(user_id, created_at DESC) WHERE read_at IS NULL;