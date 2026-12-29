-- SotoPOS Initial Schema Rollback (golang-migrate)

DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS sync_batches;
DROP TABLE IF EXISTS void_requests;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS transaction_items;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS discount_presets;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS refresh_sessions;
DROP TABLE IF EXISTS device_pairing_codes;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS user_outlets;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS outlets;
DROP TABLE IF EXISTS tenants;

DROP FUNCTION IF EXISTS set_updated_at();

DROP TYPE IF EXISTS offline_flag;
DROP TYPE IF EXISTS audit_origin;
DROP TYPE IF EXISTS location_status;
DROP TYPE IF EXISTS void_request_status;
DROP TYPE IF EXISTS discount_type;
DROP TYPE IF EXISTS payment_status;
DROP TYPE IF EXISTS payment_method;
DROP TYPE IF EXISTS transaction_status;
DROP TYPE IF EXISTS order_type;
DROP TYPE IF EXISTS user_role;