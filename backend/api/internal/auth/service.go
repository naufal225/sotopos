package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/config"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
)

const (
	crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	pairingCodeLength = 12
	deviceCodePrefix  = "DEV-"
	dummyPasswordHash = "$2a$10$EWKLU9yv7HM8ZnprSMHKQuE9lts9rtn5l8bF5rwu.xGr4SaZKp6RO"
)

type Service interface {
	Login(ctx context.Context, req LoginRequest, clientIP string) (AuthResponse, error)
	Refresh(ctx context.Context, req RefreshRequest, clientIP string) (AuthResponse, error)
	Logout(ctx context.Context, actor middleware.AuthContext, clientIP string) error
	Me(ctx context.Context, actor middleware.AuthContext) (MeResponse, error)
	VerifyPIN(ctx context.Context, actor middleware.AuthContext, req VerifyPINRequest) (VerifyPINResponse, error)
	CreatePairingCode(ctx context.Context, actor middleware.AuthContext, req CreatePairingCodeRequest, clientIP string) (CreatePairingCodeResponse, error)
	Pair(ctx context.Context, req PairRequest, clientIP string) (PairResponse, error)
	DeactivateStaff(ctx context.Context, actor middleware.AuthContext, staffID uuid.UUID, clientIP string) (DeactivateStaffResponse, error)
	RevokeDevice(ctx context.Context, actor middleware.AuthContext, deviceID uuid.UUID, clientIP string) (RevokeDeviceResponse, error)
}

type service struct {
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
	tokens  *platform.TokenManager
	cfg     config.AuthConfig
	logger  *slog.Logger
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, tokens *platform.TokenManager, cfg config.AuthConfig, logger *slog.Logger) Service {
	if logger == nil {
		logger = slog.Default()
	}
	var queries *sqlcgen.Queries
	if pool != nil {
		queries = sqlcgen.New(pool)
	}
	return &service{
		pool:    pool,
		queries: queries,
		tokens:  tokens,
		cfg:     cfg,
		logger:  logger,
		now:     time.Now,
	}
}

func (s *service) Login(ctx context.Context, req LoginRequest, clientIP string) (AuthResponse, error) {
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		return AuthResponse{}, validationError("email is invalid")
	}
	if req.Password == "" {
		return AuthResponse{}, validationError("password is required")
	}
	if len(req.Password) > 1024 {
		return AuthResponse{}, validationError("password is too long")
	}
	if s.queries == nil {
		return AuthResponse{}, errors.New("database is not configured")
	}

	q := s.queries
	user, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(req.Password))
			return AuthResponse{}, ErrInvalidCredentials
		}
		return AuthResponse{}, fmt.Errorf("get user by email: %w", err)
	}

	hash := user.PasswordHash
	if hash == "" {
		hash = dummyPasswordHash
	}
	passwordOK := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) == nil
	eligible := passwordOK &&
		user.IsActive &&
		user.DeactivatedAt == nil &&
		(user.Role == platform.RoleOwner || user.Role == platform.RolePlatformAdmin)
	if !eligible {
		return AuthResponse{}, ErrInvalidCredentials
	}

	var tenantID *uuid.UUID
	switch user.Role {
	case platform.RoleOwner:
		if !user.TenantID.Valid {
			return AuthResponse{}, ErrInvalidCredentials
		}
		active, err := s.isTenantActive(ctx, q, user.TenantID.UUID)
		if err != nil {
			return AuthResponse{}, err
		}
		if !active {
			return AuthResponse{}, ErrInvalidCredentials
		}
		tenant := user.TenantID.UUID
		tenantID = &tenant
	case platform.RolePlatformAdmin:
		if user.TenantID.Valid {
			return AuthResponse{}, ErrInvalidCredentials
		}
	default:
		return AuthResponse{}, ErrInvalidCredentials
	}

	now := s.now().UTC()
	sessionID, err := newUUIDv7()
	if err != nil {
		return AuthResponse{}, err
	}
	refreshPlain, refreshHash, err := generateOpaqueToken()
	if err != nil {
		return AuthResponse{}, err
	}
	refreshExpiresAt := now.Add(s.cfg.RefreshTTL)
	if err := q.CreateRefreshSession(ctx, sqlcgen.CreateRefreshSessionParams{
		ID:        sessionID,
		UserID:    user.ID,
		TokenHash: refreshHash,
		ExpiresAt: timestamptz(refreshExpiresAt),
		ClientIp:  ipText(clientIP),
	}); err != nil {
		return AuthResponse{}, fmt.Errorf("create refresh session: %w", err)
	}

	accessToken, _, err := s.tokens.Issue(user.ID, sessionID, user.Role, tenantID, nil, nil)
	if err != nil {
		s.revokeSessionBestEffort(ctx, q, sessionID, user.ID)
		return AuthResponse{}, err
	}

	if err := platform.InsertAudit(ctx, q, platform.AuditEvent{
		TenantID:    tenantID,
		ActorUserID: &user.ID,
		Action:      "AUTH_LOGIN",
		EntityType:  "user",
		EntityID:    &user.ID,
		ClientIP:    clientIP,
		DeviceIP:    clientIP,
	}); err != nil {
		s.logger.Warn("login audit failed", "error", err, "user_id", user.ID.String())
	}

	profile := UserProfile{
		ID:       user.ID,
		Role:     user.Role,
		FullName: user.FullName,
		Email:    user.Email,
		TenantID: tenantID,
	}
	return AuthResponse{
		AccessToken:      accessToken,
		RefreshToken:     refreshPlain,
		TokenType:        "Bearer",
		ExpiresIn:        int64(s.cfg.AccessTTL / time.Second),
		RefreshExpiresIn: int64(s.cfg.RefreshTTL / time.Second),
		User:             profile,
	}, nil
}

func (s *service) Refresh(ctx context.Context, req RefreshRequest, clientIP string) (AuthResponse, error) {
	if req.RefreshToken == "" || len(req.RefreshToken) > 512 {
		return AuthResponse{}, validationError("refresh_token is required")
	}
	if s.queries == nil {
		return AuthResponse{}, errors.New("database is not configured")
	}

	q := s.queries
	oldHash := hashOpaqueToken(req.RefreshToken)
	newPlain, newHash, err := generateOpaqueToken()
	if err != nil {
		return AuthResponse{}, err
	}
	now := s.now().UTC()
	newExpiresAt := now.Add(s.cfg.RefreshTTL)

	session, err := q.RotateRefreshSession(ctx, sqlcgen.RotateRefreshSessionParams{
		OldTokenHash: oldHash,
		NewTokenHash: newHash,
		NewExpiresAt: timestamptz(newExpiresAt),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		return AuthResponse{}, fmt.Errorf("rotate refresh session: %w", err)
	}

	user, err := q.GetUserByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		return AuthResponse{}, fmt.Errorf("get user by id: %w", err)
	}
	if !user.IsActive || user.DeactivatedAt != nil {
		s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
		return AuthResponse{}, ErrInvalidRefreshToken
	}

	profile := UserProfile{
		ID:       user.ID,
		Role:     user.Role,
		FullName: user.FullName,
		Email:    user.Email,
	}
	var tenantID, outletID, deviceID *uuid.UUID

	switch user.Role {
	case platform.RolePlatformAdmin:
		if user.TenantID.Valid || session.DeviceID.Valid {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
	case platform.RoleOwner:
		if !user.TenantID.Valid || session.DeviceID.Valid {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		active, err := s.isTenantActive(ctx, q, user.TenantID.UUID)
		if err != nil {
			return AuthResponse{}, err
		}
		if !active {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		tenant := user.TenantID.UUID
		tenantID = &tenant
	case platform.RoleCashier:
		if !user.TenantID.Valid || !session.DeviceID.Valid {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		device, err := q.GetDeviceByID(ctx, session.DeviceID.UUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
				return AuthResponse{}, ErrInvalidRefreshToken
			}
			return AuthResponse{}, fmt.Errorf("get device by id: %w", err)
		}
		if !device.IsActive || device.RevokedAt != nil ||
			device.CashierUserID != user.ID ||
			device.TenantID != user.TenantID.UUID {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		active, err := s.isTenantActive(ctx, q, user.TenantID.UUID)
		if err != nil {
			return AuthResponse{}, err
		}
		if !active {
			s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
			return AuthResponse{}, ErrInvalidRefreshToken
		}
		tenant := user.TenantID.UUID
		outlet := device.OutletID
		deviceValue := device.ID
		tenantID = &tenant
		outletID = &outlet
		deviceID = &deviceValue
	default:
		s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
		return AuthResponse{}, ErrInvalidRefreshToken
	}

	profile.TenantID = tenantID
	profile.OutletID = outletID
	profile.DeviceID = deviceID

	accessToken, _, err := s.tokens.Issue(user.ID, session.ID, user.Role, tenantID, outletID, deviceID)
	if err != nil {
		s.revokeSessionBestEffort(ctx, q, session.ID, session.UserID)
		return AuthResponse{}, err
	}

	return AuthResponse{
		AccessToken:      accessToken,
		RefreshToken:     newPlain,
		TokenType:        "Bearer",
		ExpiresIn:        int64(s.cfg.AccessTTL / time.Second),
		RefreshExpiresIn: int64(s.cfg.RefreshTTL / time.Second),
		User:             profile,
	}, nil
}

func (s *service) Logout(ctx context.Context, actor middleware.AuthContext, clientIP string) error {
	if actor.UserID == uuid.Nil || actor.SessionID == uuid.Nil {
		return ErrUnauthorized
	}
	if s.queries == nil {
		return errors.New("database is not configured")
	}
	q := s.queries
	if _, err := q.RevokeRefreshSessionBySID(ctx, sqlcgen.RevokeRefreshSessionBySIDParams{
		ID:     actor.SessionID,
		UserID: actor.UserID,
	}); err != nil {
		return fmt.Errorf("revoke refresh session: %w", err)
	}

	if err := platform.InsertAudit(ctx, q, platform.AuditEvent{
		TenantID:    actor.TenantID,
		OutletID:    actor.OutletID,
		ActorUserID: &actor.UserID,
		DeviceID:    actor.DeviceID,
		Action:      "AUTH_LOGOUT",
		EntityType:  "refresh_session",
		EntityID:    &actor.SessionID,
		ClientIP:    clientIP,
		DeviceIP:    clientIP,
	}); err != nil {
		s.logger.Warn("logout audit failed", "error", err, "user_id", actor.UserID.String())
	}
	return nil
}

func (s *service) Me(ctx context.Context, actor middleware.AuthContext) (MeResponse, error) {
	if actor.UserID == uuid.Nil || s.queries == nil {
		if s.queries == nil {
			return MeResponse{}, errors.New("database is not configured")
		}
		return MeResponse{}, ErrUnauthorized
	}
	q := s.queries
	user, err := q.GetUserByID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MeResponse{}, ErrUnauthorized
		}
		return MeResponse{}, fmt.Errorf("get user by id: %w", err)
	}
	if !user.IsActive || user.DeactivatedAt != nil || user.Role != actor.Role || !sameTenant(user.TenantID, actor.TenantID) {
		return MeResponse{}, ErrUnauthorized
	}

	profile := UserProfile{
		ID:       user.ID,
		Role:     user.Role,
		FullName: user.FullName,
		Email:    user.Email,
	}

	var deviceProfile *DeviceProfile
	switch user.Role {
	case platform.RolePlatformAdmin:
		if user.TenantID.Valid || actor.TenantID != nil || actor.OutletID != nil || actor.DeviceID != nil {
			return MeResponse{}, ErrUnauthorized
		}
	case platform.RoleOwner:
		if !user.TenantID.Valid || actor.TenantID == nil || actor.OutletID != nil || actor.DeviceID != nil {
			return MeResponse{}, ErrUnauthorized
		}
		active, err := s.isTenantActive(ctx, q, user.TenantID.UUID)
		if err != nil {
			return MeResponse{}, err
		}
		if !active {
			return MeResponse{}, ErrUnauthorized
		}
		tenant := user.TenantID.UUID
		profile.TenantID = &tenant
	case platform.RoleCashier:
		if !user.TenantID.Valid || actor.TenantID == nil || actor.OutletID == nil || actor.DeviceID == nil {
			return MeResponse{}, ErrUnauthorized
		}
		active, err := s.isTenantActive(ctx, q, user.TenantID.UUID)
		if err != nil {
			return MeResponse{}, err
		}
		if !active {
			return MeResponse{}, ErrUnauthorized
		}
		device, err := q.GetDeviceByID(ctx, *actor.DeviceID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return MeResponse{}, ErrUnauthorized
			}
			return MeResponse{}, fmt.Errorf("get device by id: %w", err)
		}
		if !device.IsActive || device.RevokedAt != nil ||
			device.CashierUserID != user.ID ||
			device.TenantID != user.TenantID.UUID ||
			device.OutletID != *actor.OutletID {
			return MeResponse{}, ErrUnauthorized
		}
		tenant := user.TenantID.UUID
		outlet := device.OutletID
		deviceID := device.ID
		profile.TenantID = &tenant
		profile.OutletID = &outlet
		profile.DeviceID = &deviceID
		deviceProfile = &DeviceProfile{
			ID:             device.ID,
			DeviceCode:     device.DeviceCode,
			DeviceName:     device.DeviceName,
			DeviceModel:    textPointer(device.DeviceModel),
			AndroidVersion: textPointer(device.AndroidVersion),
			IsActive:       device.IsActive,
		}
	default:
		return MeResponse{}, ErrUnauthorized
	}

	return MeResponse{UserProfile: profile, Device: deviceProfile}, nil
}

func (s *service) VerifyPIN(ctx context.Context, actor middleware.AuthContext, req VerifyPINRequest) (VerifyPINResponse, error) {
	if actor.Role != platform.RoleCashier {
		return VerifyPINResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil || actor.TenantID == nil || actor.DeviceID == nil {
		return VerifyPINResponse{}, ErrForbidden
	}
	if !validPIN(req.PIN) {
		return VerifyPINResponse{}, validationError("pin must be 4-8 digits")
	}
	if s.queries == nil {
		return VerifyPINResponse{}, errors.New("database is not configured")
	}
	q := s.queries
	pinHash, err := q.GetUserPinHashByID(ctx, sqlcgen.GetUserPinHashByIDParams{
		ID:       actor.UserID,
		TenantID: *actor.TenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VerifyPINResponse{}, ErrInvalidPIN
		}
		return VerifyPINResponse{}, fmt.Errorf("get user pin hash: %w", err)
	}
	if pinHash == "" {
		return VerifyPINResponse{}, ErrPINNotConfigured
	}
	if err := bcrypt.CompareHashAndPassword([]byte(pinHash), []byte(req.PIN)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return VerifyPINResponse{}, ErrInvalidPIN
		}
		return VerifyPINResponse{}, fmt.Errorf("compare pin hash: %w", err)
	}
	return VerifyPINResponse{Valid: true}, nil
}

func (s *service) CreatePairingCode(
	ctx context.Context,
	actor middleware.AuthContext,
	req CreatePairingCodeRequest,
	clientIP string,
) (CreatePairingCodeResponse, error) {
	if actor.Role != platform.RoleOwner && actor.Role != platform.RolePlatformAdmin {
		return CreatePairingCodeResponse{}, ErrForbidden
	}
	if actor.UserID == uuid.Nil {
		return CreatePairingCodeResponse{}, ErrUnauthorized
	}
	if actor.Role == platform.RoleOwner && (actor.TenantID == nil || *actor.TenantID == uuid.Nil) {
		return CreatePairingCodeResponse{}, ErrForbidden
	}
	if actor.Role == platform.RolePlatformAdmin && actor.TenantID != nil {
		return CreatePairingCodeResponse{}, ErrForbidden
	}

	cashierID, err := parseUUIDField("cashier_user_id", req.CashierUserID)
	if err != nil {
		return CreatePairingCodeResponse{}, err
	}
	outletID, err := parseUUIDField("outlet_id", req.OutletID)
	if err != nil {
		return CreatePairingCodeResponse{}, err
	}

	ttl := s.cfg.PairingCodeTTL
	maxMinutes := int(s.cfg.PairingCodeMaxTTL / time.Minute)
	if req.ExpiresInMinutes != nil {
		minutes := *req.ExpiresInMinutes
		if minutes <= 0 {
			return CreatePairingCodeResponse{}, validationError("expires_in_minutes must be positive")
		}
		if maxMinutes > 0 && minutes > maxMinutes {
			return CreatePairingCodeResponse{}, validationError(fmt.Sprintf("expires_in_minutes must not exceed %d", maxMinutes))
		}
		ttl = time.Duration(minutes) * time.Minute
	}
	if ttl <= 0 || (s.cfg.PairingCodeMaxTTL > 0 && ttl > s.cfg.PairingCodeMaxTTL) {
		return CreatePairingCodeResponse{}, validationError("expires_in_minutes is out of range")
	}
	if s.pool == nil {
		return CreatePairingCodeResponse{}, errors.New("database is not configured")
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return CreatePairingCodeResponse{}, fmt.Errorf("begin create pairing code tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	target, err := qtx.GetPairingTarget(ctx, sqlcgen.GetPairingTargetParams{
		OutletID:      outletID,
		CashierUserID: cashierID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CreatePairingCodeResponse{}, ErrNotFound
		}
		return CreatePairingCodeResponse{}, fmt.Errorf("get pairing target: %w", err)
	}
	if !target.TenantID.Valid || target.TenantID.UUID == uuid.Nil {
		return CreatePairingCodeResponse{}, ErrNotFound
	}
	tenantID := target.TenantID.UUID
	if actor.Role == platform.RoleOwner && *actor.TenantID != tenantID {
		return CreatePairingCodeResponse{}, ErrNotFound
	}

	if _, err := qtx.LockCashierForPairing(ctx, sqlcgen.LockCashierForPairingParams{
		OutletID:      outletID,
		TenantID:      tenantID,
		CashierUserID: cashierID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CreatePairingCodeResponse{}, ErrNotFound
		}
		return CreatePairingCodeResponse{}, fmt.Errorf("lock cashier for pairing: %w", err)
	}

	activeCount, err := qtx.CountActivePairingCodesForCashier(ctx, cashierID)
	if err != nil {
		return CreatePairingCodeResponse{}, fmt.Errorf("count active pairing codes: %w", err)
	}
	if activeCount >= int64(s.cfg.PairingCodeMaxActive) {
		return CreatePairingCodeResponse{}, ErrTooManyPairingCodes
	}

	now := s.now().UTC()
	expiresAt := now.Add(ttl)
	var (
		code    string
		codeID  uuid.UUID
		created sqlcgen.CreatePairingCodeRow
	)
	for attempt := 0; attempt < 3; attempt++ {
		generated, err := generatePairingCode()
		if err != nil {
			return CreatePairingCodeResponse{}, err
		}
		id, err := newUUIDv7()
		if err != nil {
			return CreatePairingCodeResponse{}, err
		}
		row, err := qtx.CreatePairingCode(ctx, sqlcgen.CreatePairingCodeParams{
			ID:              id,
			TenantID:        tenantID,
			OutletID:        outletID,
			CashierUserID:   cashierID,
			CodeHash:        s.hashPairingCode(generated),
			CreatedByUserID: actor.UserID,
			ExpiresAt:       timestamptz(expiresAt),
		})
		if err == nil {
			code, codeID, created = generated, id, row
			break
		}
		if !isUniqueViolation(err) {
			return CreatePairingCodeResponse{}, fmt.Errorf("create pairing code: %w", err)
		}
	}
	if code == "" {
		return CreatePairingCodeResponse{}, errors.New("generate unique pairing code failed")
	}
	if created.ExpiresAt.Valid {
		expiresAt = created.ExpiresAt.Time.UTC()
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:        &tenantID,
		OutletID:        &outletID,
		ActorUserID:     &actor.UserID,
		Action:          "PAIRING_CODE_CREATED",
		EntityType:      "device_pairing_code",
		EntityID:        &codeID,
		ClientIP:        clientIP,
		DeviceIP:        clientIP,
		CreatedAtDevice: &now,
	}); err != nil {
		return CreatePairingCodeResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return CreatePairingCodeResponse{}, fmt.Errorf("commit create pairing code tx: %w", err)
	}
	return CreatePairingCodeResponse{
		ID:            codeID,
		TenantID:      tenantID,
		OutletID:      outletID,
		CashierUserID: cashierID,
		Code:          code,
		ExpiresAt:     expiresAt,
	}, nil
}

func (s *service) Pair(ctx context.Context, req PairRequest, clientIP string) (PairResponse, error) {
	code, ok := normalizePairingCode(req.Code)
	if !ok {
		return PairResponse{}, validationError("code must be a 12-character pairing code")
	}
	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceName == "" {
		return PairResponse{}, validationError("device_name is required")
	}
	if len(deviceName) > 150 {
		return PairResponse{}, validationError("device_name must not exceed 150 characters")
	}
	deviceModel := strings.TrimSpace(req.DeviceModel)
	if len(deviceModel) > 150 {
		return PairResponse{}, validationError("device_model must not exceed 150 characters")
	}
	androidVersion := strings.TrimSpace(req.AndroidVersion)
	if len(androidVersion) > 32 {
		return PairResponse{}, validationError("android_version must not exceed 32 characters")
	}
	if s.pool == nil {
		return PairResponse{}, errors.New("database is not configured")
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return PairResponse{}, fmt.Errorf("begin pair tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)

	claim, err := qtx.ClaimPairingCode(ctx, s.hashPairingCode(code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PairResponse{}, ErrPairingCodeUnavailable
		}
		return PairResponse{}, fmt.Errorf("claim pairing code: %w", err)
	}

	locked, err := qtx.LockCashierForPairing(ctx, sqlcgen.LockCashierForPairingParams{
		OutletID:      claim.OutletID,
		TenantID:      claim.TenantID,
		CashierUserID: claim.CashierUserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PairResponse{}, ErrPairingTargetUnavailable
		}
		return PairResponse{}, fmt.Errorf("lock cashier for pairing: %w", err)
	}

	if _, err := qtx.RevokeDeviceSessionsForCashier(ctx, claim.CashierUserID); err != nil {
		return PairResponse{}, fmt.Errorf("revoke previous device sessions: %w", err)
	}
	if _, err := qtx.RevokeActiveDevicesForCashier(ctx, claim.CashierUserID); err != nil {
		return PairResponse{}, fmt.Errorf("revoke previous devices: %w", err)
	}

	deviceID, err := newUUIDv7()
	if err != nil {
		return PairResponse{}, err
	}
	deviceCode, err := generateDeviceCode()
	if err != nil {
		return PairResponse{}, err
	}
	deviceToken, deviceTokenHash, err := generateOpaqueToken()
	if err != nil {
		return PairResponse{}, err
	}
	if _, err := qtx.CreateDevice(ctx, sqlcgen.CreateDeviceParams{
		ID:              deviceID,
		TenantID:        claim.TenantID,
		OutletID:        claim.OutletID,
		CashierUserID:   claim.CashierUserID,
		DeviceCode:      deviceCode,
		DeviceName:      deviceName,
		DeviceModel:     textValue(deviceModel),
		AndroidVersion:  textValue(androidVersion),
		DeviceTokenHash: deviceTokenHash,
		LastIp:          ipText(clientIP),
	}); err != nil {
		return PairResponse{}, fmt.Errorf("create device: %w", err)
	}

	bound, err := qtx.SetPairingCodeDevice(ctx, sqlcgen.SetPairingCodeDeviceParams{
		DeviceID: deviceID,
		ID:       claim.ID,
	})
	if err != nil {
		return PairResponse{}, fmt.Errorf("bind pairing code to device: %w", err)
	}
	if bound != 1 {
		return PairResponse{}, errors.New("pairing code could not be bound to device")
	}
	if err := qtx.InvalidateOtherPairingCodesForCashier(ctx, sqlcgen.InvalidateOtherPairingCodesForCashierParams{
		CashierUserID: claim.CashierUserID,
		KeepCodeID:    claim.ID,
	}); err != nil {
		return PairResponse{}, fmt.Errorf("invalidate other pairing codes: %w", err)
	}

	now := s.now().UTC()
	sessionID, err := newUUIDv7()
	if err != nil {
		return PairResponse{}, err
	}
	refreshPlain, refreshHash, err := generateOpaqueToken()
	if err != nil {
		return PairResponse{}, err
	}
	if err := qtx.CreateRefreshSession(ctx, sqlcgen.CreateRefreshSessionParams{
		ID:        sessionID,
		UserID:    claim.CashierUserID,
		DeviceID:  uuid.NullUUID{UUID: deviceID, Valid: true},
		TokenHash: refreshHash,
		ExpiresAt: timestamptz(now.Add(s.cfg.RefreshTTL)),
		ClientIp:  ipText(clientIP),
	}); err != nil {
		return PairResponse{}, fmt.Errorf("create paired refresh session: %w", err)
	}

	if err := platform.InsertAudit(ctx, qtx, platform.AuditEvent{
		TenantID:        &claim.TenantID,
		OutletID:        &claim.OutletID,
		ActorUserID:     &claim.CashierUserID,
		DeviceID:        &deviceID,
		DeviceName:      deviceName,
		Action:          "DEVICE_PAIRED",
		EntityType:      "device",
		EntityID:        &deviceID,
		ClientIP:        clientIP,
		DeviceIP:        clientIP,
		CreatedAtDevice: &now,
	}); err != nil {
		return PairResponse{}, err
	}

	accessToken, _, err := s.tokens.Issue(
		claim.CashierUserID,
		sessionID,
		platform.RoleCashier,
		&claim.TenantID,
		&claim.OutletID,
		&deviceID,
	)
	if err != nil {
		return PairResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return PairResponse{}, fmt.Errorf("commit pair tx: %w", err)
	}

	tenantID := claim.TenantID
	outletID := claim.OutletID
	profile := UserProfile{
		ID:       claim.CashierUserID,
		Role:     platform.RoleCashier,
		FullName: locked.FullName,
		TenantID: &tenantID,
		OutletID: &outletID,
		DeviceID: &deviceID,
	}
	return PairResponse{
		AuthResponse: AuthResponse{
			AccessToken:      accessToken,
			RefreshToken:     refreshPlain,
			TokenType:        "Bearer",
			ExpiresIn:        int64(s.cfg.AccessTTL / time.Second),
			RefreshExpiresIn: int64(s.cfg.RefreshTTL / time.Second),
			User:             profile,
		},
		Device: PairedDevice{
			ID:             deviceID,
			DeviceCode:     deviceCode,
			DeviceName:     deviceName,
			DeviceModel:    deviceModel,
			AndroidVersion: androidVersion,
			DeviceToken:    deviceToken,
		},
	}, nil
}

func (s *service) isTenantActive(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (bool, error) {
	tenant, err := q.GetTenantByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("get tenant: %w", err)
	}
	return tenant.IsActive, nil
}

func (s *service) revokeSessionBestEffort(ctx context.Context, q *sqlcgen.Queries, sessionID, userID uuid.UUID) {
	if _, err := q.RevokeRefreshSessionBySID(ctx, sqlcgen.RevokeRefreshSessionBySIDParams{
		ID:     sessionID,
		UserID: userID,
	}); err != nil {
		s.logger.Warn("revoke refresh session failed", "error", err, "session_id", sessionID.String())
	}
}

func (s *service) hashPairingCode(code string) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.PairingCodePepper))
	_, _ = mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

func normalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func validEmail(email string) bool {
	if email == "" || len(email) > 255 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	if strings.Count(email, "@") != 1 {
		return false
	}
	parts := strings.SplitN(email, "@", 2)
	local, domain := parts[0], parts[1]
	if local == "" || len(local) > 64 || domain == "" || len(domain) > 253 {
		return false
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") ||
		strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

func validPIN(pin string) bool {
	if len(pin) < 4 || len(pin) > 8 {
		return false
	}
	for i := 0; i < len(pin); i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return false
		}
	}
	return true
}

func parseUUIDField(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, validationError(field + " must be a valid UUID")
	}
	return id, nil
}

func generateOpaqueToken() (plain string, hash string, err error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", "", fmt.Errorf("generate token: %w", err)
	}
	plain = base64.RawURLEncoding.EncodeToString(buffer)
	return plain, hashOpaqueToken(plain), nil
}

func hashOpaqueToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func generatePairingCode() (string, error) {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate pairing code: %w", err)
	}
	value := binary.BigEndian.Uint64(buffer)
	code := make([]byte, pairingCodeLength)
	for i := pairingCodeLength - 1; i >= 0; i-- {
		code[i] = crockfordAlphabet[value&31]
		value >>= 5
	}
	return string(code), nil
}

func normalizePairingCode(raw string) (string, bool) {
	compact := make([]byte, 0, pairingCodeLength)
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		switch {
		case r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r':
			continue
		case r == 'I' || r == 'L':
			r = '1'
		case r == 'O':
			r = '0'
		}
		if r > 127 {
			return "", false
		}
		compact = append(compact, byte(r))
	}
	if len(compact) != pairingCodeLength {
		return "", false
	}
	for _, b := range compact {
		if !strings.ContainsRune(crockfordAlphabet, rune(b)) {
			return "", false
		}
	}
	return string(compact), true
}

func generateDeviceCode() (string, error) {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate device code: %w", err)
	}
	return deviceCodePrefix + strings.ToUpper(hex.EncodeToString(buffer)), nil
}

func newUUIDv7() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuid v7: %w", err)
	}
	return id, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func timestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func textValue(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	copied := value.String
	return &copied
}

func ipText(raw string) pgtype.Text {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: addr.Unmap().String(), Valid: true}
}

func sameTenant(column uuid.NullUUID, claim *uuid.UUID) bool {
	if !column.Valid {
		return claim == nil
	}
	return claim != nil && *claim == column.UUID
}
