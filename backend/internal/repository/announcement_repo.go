package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/announcement"
	"github.com/Wei-Shaw/sub2api/ent/announcementread"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
)

type announcementRepository struct {
	client *dbent.Client
}

func NewAnnouncementRepository(client *dbent.Client) service.AnnouncementRepository {
	return &announcementRepository{client: client}
}

func (r *announcementRepository) Create(ctx context.Context, a *service.Announcement) error {
	create := func(client *dbent.Client) (*dbent.Announcement, error) {
		builder := client.Announcement.Create().
			SetTitle(a.Title).
			SetContent(a.Content).
			SetCategory(a.Category).
			SetStatus(a.Status).
			SetNotifyMode(a.NotifyMode).
			SetIsPinned(a.IsPinned).
			SetIsCategoryPinned(a.IsCategoryPinned).
			SetTargeting(a.Targeting)

		if a.StartsAt != nil {
			builder.SetStartsAt(*a.StartsAt)
		}
		if a.EndsAt != nil {
			builder.SetEndsAt(*a.EndsAt)
		}
		if a.CreatedBy != nil {
			builder.SetCreatedBy(*a.CreatedBy)
		}
		if a.UpdatedBy != nil {
			builder.SetUpdatedBy(*a.UpdatedBy)
		}
		return builder.Save(ctx)
	}

	var created *dbent.Announcement
	var err error
	if a.IsPinned || a.IsCategoryPinned {
		err = r.withAnnouncementPinTx(ctx, a.IsPinned, a.IsCategoryPinned, a.Category, func(client *dbent.Client) error {
			if a.IsPinned {
				if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_pinned = FALSE WHERE is_pinned = TRUE"); err != nil {
					return err
				}
			}
			if a.IsCategoryPinned {
				if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_category_pinned = FALSE WHERE is_category_pinned = TRUE AND category = $1", a.Category); err != nil {
					return err
				}
			}
			created, err = create(client)
			return err
		})
	} else {
		created, err = create(clientFromContext(ctx, r.client))
	}
	if err != nil {
		return err
	}

	applyAnnouncementEntityToService(a, created)
	return nil
}

func (r *announcementRepository) GetByID(ctx context.Context, id int64) (*service.Announcement, error) {
	m, err := r.client.Announcement.Query().
		Where(announcement.IDEQ(id)).
		Only(ctx)
	if err != nil {
		return nil, translatePersistenceError(err, service.ErrAnnouncementNotFound, nil)
	}
	return announcementEntityToService(m), nil
}

func (r *announcementRepository) Update(ctx context.Context, a *service.Announcement) error {
	update := func(client *dbent.Client) (*dbent.Announcement, error) {
		builder := client.Announcement.UpdateOneID(a.ID).
			SetTitle(a.Title).
			SetContent(a.Content).
			SetCategory(a.Category).
			SetStatus(a.Status).
			SetNotifyMode(a.NotifyMode).
			SetIsPinned(a.IsPinned).
			SetIsCategoryPinned(a.IsCategoryPinned).
			SetTargeting(a.Targeting)

		if a.StartsAt != nil {
			builder.SetStartsAt(*a.StartsAt)
		} else {
			builder.ClearStartsAt()
		}
		if a.EndsAt != nil {
			builder.SetEndsAt(*a.EndsAt)
		} else {
			builder.ClearEndsAt()
		}
		if a.CreatedBy != nil {
			builder.SetCreatedBy(*a.CreatedBy)
		} else {
			builder.ClearCreatedBy()
		}
		if a.UpdatedBy != nil {
			builder.SetUpdatedBy(*a.UpdatedBy)
		} else {
			builder.ClearUpdatedBy()
		}

		return builder.Save(ctx)
	}

	var updated *dbent.Announcement
	var err error
	if a.IsPinned || a.IsCategoryPinned {
		err = r.withAnnouncementPinTx(ctx, a.IsPinned, a.IsCategoryPinned, a.Category, func(client *dbent.Client) error {
			if a.IsPinned {
				if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_pinned = FALSE WHERE is_pinned = TRUE AND id <> $1", a.ID); err != nil {
					return err
				}
			}
			if a.IsCategoryPinned {
				if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_category_pinned = FALSE WHERE is_category_pinned = TRUE AND category = $1 AND id <> $2", a.Category, a.ID); err != nil {
					return err
				}
			}
			updated, err = update(client)
			return err
		})
	} else {
		updated, err = update(clientFromContext(ctx, r.client))
	}
	if err != nil {
		return translatePersistenceError(err, service.ErrAnnouncementNotFound, nil)
	}

	a.UpdatedAt = updated.UpdatedAt
	a.IsPinned = updated.IsPinned
	a.IsCategoryPinned = updated.IsCategoryPinned
	a.Category = updated.Category
	return nil
}

func (r *announcementRepository) withAnnouncementPinTx(
	ctx context.Context,
	global bool,
	category bool,
	categoryName string,
	fn func(client *dbent.Client) error,
) error {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		return fn(tx.Client())
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()

	if client.Driver().Dialect() == dialect.Postgres {
		keys := make([]string, 0, 2)
		if global {
			keys = append(keys, "announcements:pin")
		}
		if category {
			keys = append(keys, "announcements:category-pin:"+categoryName)
		}
		for _, key := range keys {
			rows, err := client.QueryContext(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockHash(key))
			if err != nil {
				return fmt.Errorf("lock announcement pin: %w", err)
			}
			if err := rows.Close(); err != nil {
				return err
			}
		}
	}

	if err := fn(client); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *announcementRepository) TogglePin(ctx context.Context, id int64) (*service.AnnouncementPinResult, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()

	// Serialize replacements even when no announcement is currently pinned.
	if client.Driver().Dialect() == dialect.Postgres {
		rows, err := client.QueryContext(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockHash("announcements:pin"))
		if err != nil {
			return nil, fmt.Errorf("lock announcement pin: %w", err)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}

	item, err := client.Announcement.Get(ctx, id)
	if err != nil {
		return nil, translatePersistenceError(err, service.ErrAnnouncementNotFound, nil)
	}
	result := &service.AnnouncementPinResult{Scope: service.AnnouncementPinScopeGlobal}
	if !item.IsPinned {
		previous, err := client.Announcement.Query().Where(announcement.IsPinnedEQ(true)).Only(ctx)
		if err != nil && !dbent.IsNotFound(err) {
			return nil, err
		}
		if previous != nil {
			result.ReplacedAnnouncementID = &previous.ID
			if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_pinned = FALSE WHERE id = $1", previous.ID); err != nil {
				return nil, err
			}
		}
	}

	// A pin change must not make the announcement content appear newly edited.
	updated, err := client.ExecContext(ctx, "UPDATE announcements SET is_pinned = $1 WHERE id = $2", !item.IsPinned, id)
	if err != nil {
		return nil, err
	}
	rowsAffected, err := updated.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, service.ErrAnnouncementNotFound
	}
	item.IsPinned = !item.IsPinned
	result.Announcement = announcementEntityToService(item)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *announcementRepository) ToggleCategoryPin(ctx context.Context, id int64) (*service.AnnouncementPinResult, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()

	item, err := client.Announcement.Get(ctx, id)
	if err != nil {
		return nil, translatePersistenceError(err, service.ErrAnnouncementNotFound, nil)
	}

	if client.Driver().Dialect() == dialect.Postgres {
		rows, err := client.QueryContext(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockHash("announcements:category-pin:"+item.Category))
		if err != nil {
			return nil, fmt.Errorf("lock announcement category pin: %w", err)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}

	result := &service.AnnouncementPinResult{
		Scope:    service.AnnouncementPinScopeCategory,
		Category: item.Category,
	}
	if !item.IsCategoryPinned {
		previous, err := client.Announcement.Query().
			Where(announcement.IsCategoryPinnedEQ(true), announcement.CategoryEQ(item.Category)).
			Only(ctx)
		if err != nil && !dbent.IsNotFound(err) {
			return nil, err
		}
		if previous != nil {
			result.ReplacedAnnouncementID = &previous.ID
			if _, err := client.ExecContext(ctx, "UPDATE announcements SET is_category_pinned = FALSE WHERE id = $1", previous.ID); err != nil {
				return nil, err
			}
		}
	}

	updated, err := client.ExecContext(ctx, "UPDATE announcements SET is_category_pinned = $1 WHERE id = $2", !item.IsCategoryPinned, id)
	if err != nil {
		return nil, err
	}
	rowsAffected, err := updated.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, service.ErrAnnouncementNotFound
	}
	item.IsCategoryPinned = !item.IsCategoryPinned
	result.Announcement = announcementEntityToService(item)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *announcementRepository) Delete(ctx context.Context, id int64) error {
	client := clientFromContext(ctx, r.client)
	_, err := client.Announcement.Delete().Where(announcement.IDEQ(id)).Exec(ctx)
	return err
}

func (r *announcementRepository) List(
	ctx context.Context,
	params pagination.PaginationParams,
	filters service.AnnouncementListFilters,
) ([]service.Announcement, *pagination.PaginationResult, error) {
	q := r.client.Announcement.Query()

	if filters.Status != "" {
		q = q.Where(announcement.StatusEQ(filters.Status))
	}
	if filters.Category != "" {
		q = q.Where(announcement.CategoryEQ(filters.Category))
	}
	if filters.Search != "" {
		q = q.Where(
			announcement.Or(
				announcement.TitleContainsFold(filters.Search),
				announcement.ContentContainsFold(filters.Search),
			),
		)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	itemsQuery := q.
		Order(dbent.Desc(announcement.FieldIsPinned), dbent.Desc(announcement.FieldIsCategoryPinned)).
		Offset(params.Offset()).
		Limit(params.Limit())
	for _, order := range announcementListOrders(params) {
		itemsQuery = itemsQuery.Order(order)
	}

	items, err := itemsQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	out := announcementEntitiesToService(items)
	return out, paginationResultFromTotal(int64(total), params), nil
}

func announcementListOrder(params pagination.PaginationParams) (string, string) {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := params.NormalizedSortOrder(pagination.SortOrderDesc)

	switch sortBy {
	case "title":
		return announcement.FieldTitle, sortOrder
	case "status":
		return announcement.FieldStatus, sortOrder
	case "notify_mode":
		return announcement.FieldNotifyMode, sortOrder
	case "category":
		return announcement.FieldCategory, sortOrder
	case "starts_at":
		return announcement.FieldStartsAt, sortOrder
	case "ends_at":
		return announcement.FieldEndsAt, sortOrder
	case "id":
		return announcement.FieldID, sortOrder
	case "", "created_at":
		return announcement.FieldCreatedAt, sortOrder
	default:
		return announcement.FieldCreatedAt, pagination.SortOrderDesc
	}
}

func announcementListOrders(params pagination.PaginationParams) []func(*entsql.Selector) {
	field, sortOrder := announcementListOrder(params)

	if sortOrder == pagination.SortOrderAsc {
		if field == announcement.FieldID {
			return []func(*entsql.Selector){
				dbent.Asc(field),
			}
		}
		return []func(*entsql.Selector){
			dbent.Asc(field),
			dbent.Asc(announcement.FieldID),
		}
	}

	if field == announcement.FieldID {
		return []func(*entsql.Selector){
			dbent.Desc(field),
		}
	}
	return []func(*entsql.Selector){
		dbent.Desc(field),
		dbent.Desc(announcement.FieldID),
	}
}

func (r *announcementRepository) ListActive(ctx context.Context, now time.Time) ([]service.Announcement, error) {
	q := r.client.Announcement.Query().
		Where(
			announcement.StatusEQ(service.AnnouncementStatusActive),
			announcement.Or(announcement.StartsAtIsNil(), announcement.StartsAtLTE(now)),
			announcement.Or(announcement.EndsAtIsNil(), announcement.EndsAtGT(now)),
		).
		Order(dbent.Desc(announcement.FieldIsPinned), dbent.Desc(announcement.FieldIsCategoryPinned), dbent.Desc(announcement.FieldID)).
		Limit(200)

	items, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	return announcementEntitiesToService(items), nil
}

func (r *announcementRepository) CountReadsByAnnouncementIDs(ctx context.Context, announcementIDs []int64) (map[int64]int64, error) {
	counts := make(map[int64]int64, len(announcementIDs))
	if len(announcementIDs) == 0 {
		return counts, nil
	}

	var rows []struct {
		AnnouncementID int64 `json:"announcement_id"`
		Count          int64 `json:"count"`
	}
	err := r.client.AnnouncementRead.Query().
		Where(announcementread.AnnouncementIDIn(announcementIDs...)).
		GroupBy(announcementread.FieldAnnouncementID).
		Aggregate(dbent.Count()).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.AnnouncementID] = row.Count
	}
	return counts, nil
}

func (r *announcementRepository) Stats(ctx context.Context) (*service.AnnouncementStats, error) {
	stats := &service.AnnouncementStats{
		ByCategory: map[string]int64{},
		ByStatus:   map[string]int64{},
	}

	total, err := r.client.Announcement.Query().Count(ctx)
	if err != nil {
		return nil, err
	}
	stats.Total = int64(total)

	var categoryRows []struct {
		Category string `json:"category"`
		Count    int64  `json:"count"`
	}
	if err := r.client.Announcement.Query().
		GroupBy(announcement.FieldCategory).
		Aggregate(dbent.Count()).
		Scan(ctx, &categoryRows); err != nil {
		return nil, err
	}
	for _, row := range categoryRows {
		stats.ByCategory[row.Category] = row.Count
	}

	var statusRows []struct {
		Status string `json:"status"`
		Count  int64  `json:"count"`
	}
	if err := r.client.Announcement.Query().
		GroupBy(announcement.FieldStatus).
		Aggregate(dbent.Count()).
		Scan(ctx, &statusRows); err != nil {
		return nil, err
	}
	for _, row := range statusRows {
		stats.ByStatus[row.Status] = row.Count
	}

	globalPinned, err := r.client.Announcement.Query().Where(announcement.IsPinnedEQ(true)).Count(ctx)
	if err != nil {
		return nil, err
	}
	categoryPinned, err := r.client.Announcement.Query().Where(announcement.IsCategoryPinnedEQ(true)).Count(ctx)
	if err != nil {
		return nil, err
	}
	stats.GlobalPinned = int64(globalPinned)
	stats.CategoryPinned = int64(categoryPinned)
	return stats, nil
}

func applyAnnouncementEntityToService(dst *service.Announcement, src *dbent.Announcement) {
	if dst == nil || src == nil {
		return
	}
	dst.ID = src.ID
	dst.CreatedAt = src.CreatedAt
	dst.UpdatedAt = src.UpdatedAt
	dst.Category = src.Category
	dst.IsPinned = src.IsPinned
	dst.IsCategoryPinned = src.IsCategoryPinned
}

func announcementEntityToService(m *dbent.Announcement) *service.Announcement {
	if m == nil {
		return nil
	}
	return &service.Announcement{
		ID:               m.ID,
		Title:            m.Title,
		Content:          m.Content,
		Category:         m.Category,
		Status:           m.Status,
		NotifyMode:       m.NotifyMode,
		IsPinned:         m.IsPinned,
		IsCategoryPinned: m.IsCategoryPinned,
		Targeting:        m.Targeting,
		StartsAt:         m.StartsAt,
		EndsAt:           m.EndsAt,
		CreatedBy:        m.CreatedBy,
		UpdatedBy:        m.UpdatedBy,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}

func announcementEntitiesToService(models []*dbent.Announcement) []service.Announcement {
	out := make([]service.Announcement, 0, len(models))
	for i := range models {
		if s := announcementEntityToService(models[i]); s != nil {
			out = append(out, *s)
		}
	}
	return out
}
