package notifications

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/middleware"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type Store interface {
	ListNotificationsByUser(ctx context.Context, arg sqlcgen.ListNotificationsByUserParams) ([]sqlcgen.ListNotificationsByUserRow, error)
	CountUnreadNotificationsByUser(ctx context.Context, userID uuid.UUID) (int64, error)
	MarkNotificationRead(ctx context.Context, arg sqlcgen.MarkNotificationReadParams) (sqlcgen.MarkNotificationReadRow, error)
	MarkAllNotificationsRead(ctx context.Context, userID uuid.UUID) (int64, error)
}

type Service interface {
	List(ctx context.Context, actor middleware.AuthContext, filter ListFilter) (ListResponse, error)
	MarkRead(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (MarkReadResponse, error)
	MarkAllRead(ctx context.Context, actor middleware.AuthContext) (ReadAllResponse, error)
}

type service struct {
	store Store
}

func NewService(store Store) Service {
	return &service{store: store}
}

func (s *service) List(ctx context.Context, actor middleware.AuthContext, filter ListFilter) (ListResponse, error) {
	if actor.UserID == uuid.Nil {
		return ListResponse{}, ErrUnauthorized
	}
	if s.store == nil {
		return ListResponse{}, errors.New("database is not configured")
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.store.ListNotificationsByUser(ctx, sqlcgen.ListNotificationsByUserParams{
		UserID:      actor.UserID,
		UnreadOnly:  filter.UnreadOnly,
		LimitCount:  int32(limit),
		OffsetCount: int32(offset),
	})
	if err != nil {
		return ListResponse{}, fmt.Errorf("list notifications: %w", err)
	}

	unreadCount, err := s.store.CountUnreadNotificationsByUser(ctx, actor.UserID)
	if err != nil {
		return ListResponse{}, fmt.Errorf("count unread notifications: %w", err)
	}

	items := make([]NotificationItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, NotificationItem{
			ID:         r.ID,
			TenantID:   uuidPtr(r.TenantID),
			Title:      r.Title,
			Body:       r.Body,
			Type:       r.Type,
			EntityType: r.EntityType,
			EntityID:   uuidPtr(r.EntityID),
			ReadAt:     r.ReadAt,
			CreatedAt:  r.CreatedAt.Time.UTC(),
		})
	}

	return ListResponse{
		Items:       items,
		UnreadCount: unreadCount,
		Limit:       limit,
		Offset:      offset,
	}, nil
}

func (s *service) MarkRead(ctx context.Context, actor middleware.AuthContext, id uuid.UUID) (MarkReadResponse, error) {
	if actor.UserID == uuid.Nil {
		return MarkReadResponse{}, ErrUnauthorized
	}
	if s.store == nil {
		return MarkReadResponse{}, errors.New("database is not configured")
	}

	row, err := s.store.MarkNotificationRead(ctx, sqlcgen.MarkNotificationReadParams{
		ID:     id,
		UserID: actor.UserID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MarkReadResponse{}, ErrNotFound
		}
		return MarkReadResponse{}, fmt.Errorf("mark notification read: %w", err)
	}

	return MarkReadResponse{
		ID:     row.ID,
		ReadAt: row.ReadAt,
	}, nil
}

func (s *service) MarkAllRead(ctx context.Context, actor middleware.AuthContext) (ReadAllResponse, error) {
	if actor.UserID == uuid.Nil {
		return ReadAllResponse{}, ErrUnauthorized
	}
	if s.store == nil {
		return ReadAllResponse{}, errors.New("database is not configured")
	}

	updated, err := s.store.MarkAllNotificationsRead(ctx, actor.UserID)
	if err != nil {
		return ReadAllResponse{}, fmt.Errorf("mark all notifications read: %w", err)
	}

	return ReadAllResponse{UpdatedCount: updated}, nil
}

func uuidPtr(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid || id.UUID == uuid.Nil {
		return nil
	}
	v := id.UUID
	return &v
}