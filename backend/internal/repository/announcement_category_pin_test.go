package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/announcement"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func newAnnouncementPinTestRepo(t *testing.T) (*announcementRepository, *dbent.Client) {
	t.Helper()
	ctx := context.Background()
	_ = ctx
	db, err := sql.Open("sqlite", "file:announcement_category_pins?mode=memory&cache=shared")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	return &announcementRepository{client: client}, client
}

func createPinTestAnnouncement(t *testing.T, client *dbent.Client, title, category string) *dbent.Announcement {
	t.Helper()
	return client.Announcement.Create().
		SetTitle(title).
		SetContent(title + " content").
		SetCategory(category).
		SetStatus(service.AnnouncementStatusActive).
		SetUpdatedAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).
		SaveX(context.Background())
}

func TestAnnouncementCategoryPinIsUniquePerCategory(t *testing.T) {
	ctx := context.Background()
	repo, client := newAnnouncementPinTestRepo(t)
	first := createPinTestAnnouncement(t, client, "First", service.AnnouncementCategoryPricing)
	second := createPinTestAnnouncement(t, client, "Second", service.AnnouncementCategoryPricing)
	other := createPinTestAnnouncement(t, client, "Other", service.AnnouncementCategoryModel)

	result, err := repo.ToggleCategoryPin(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, result.Announcement.IsCategoryPinned)
	require.Equal(t, service.AnnouncementPinScopeCategory, result.Scope)
	require.Equal(t, service.AnnouncementCategoryPricing, result.Category)
	require.Nil(t, result.ReplacedAnnouncementID)

	result, err = repo.ToggleCategoryPin(ctx, second.ID)
	require.NoError(t, err)
	require.True(t, result.Announcement.IsCategoryPinned)
	require.Equal(t, first.ID, *result.ReplacedAnnouncementID)
	require.False(t, client.Announcement.GetX(ctx, first.ID).IsCategoryPinned)

	// A different board keeps its own pin.
	result, err = repo.ToggleCategoryPin(ctx, other.ID)
	require.NoError(t, err)
	require.True(t, result.Announcement.IsCategoryPinned)
	require.Nil(t, result.ReplacedAnnouncementID)
	require.Equal(t, 2, client.Announcement.Query().Where(announcement.IsCategoryPinnedEQ(true)).CountX(ctx))

	// The database itself refuses a second board pin in the same category.
	_, err = client.Announcement.UpdateOneID(first.ID).SetIsCategoryPinned(true).Save(ctx)
	require.True(t, dbent.IsConstraintError(err))

	// Pin changes must not bump updated_at (it drives popup revisions).
	require.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), result.Announcement.UpdatedAt)

	// Unpinning releases the slot.
	result, err = repo.ToggleCategoryPin(ctx, second.ID)
	require.NoError(t, err)
	require.False(t, result.Announcement.IsCategoryPinned)
	require.Nil(t, result.ReplacedAnnouncementID)
	require.Equal(t, 1, client.Announcement.Query().Where(announcement.IsCategoryPinnedEQ(true)).CountX(ctx))
}

func TestAnnouncementGlobalAndCategoryPinCanCoexist(t *testing.T) {
	ctx := context.Background()
	repo, client := newAnnouncementPinTestRepo(t)
	item := createPinTestAnnouncement(t, client, "Dual", service.AnnouncementCategorySystem)
	other := createPinTestAnnouncement(t, client, "Other", service.AnnouncementCategorySystem)

	global, err := repo.TogglePin(ctx, item.ID)
	require.NoError(t, err)
	require.True(t, global.Announcement.IsPinned)

	board, err := repo.ToggleCategoryPin(ctx, item.ID)
	require.NoError(t, err)
	require.True(t, board.Announcement.IsPinned)
	require.True(t, board.Announcement.IsCategoryPinned)

	// The other announcement can still own the global slot only after replacement.
	replacement, err := repo.TogglePin(ctx, other.ID)
	require.NoError(t, err)
	require.Equal(t, item.ID, *replacement.ReplacedAnnouncementID)
	require.False(t, client.Announcement.GetX(ctx, item.ID).IsPinned)
	// A global pin change does not remove the board pin.
	require.True(t, client.Announcement.GetX(ctx, item.ID).IsCategoryPinned)
}

func TestAnnouncementCreateAndUpdateRespectPinScopes(t *testing.T) {
	ctx := context.Background()
	repo, client := newAnnouncementPinTestRepo(t)
	existingGlobal := createPinTestAnnouncement(t, client, "Global", service.AnnouncementCategorySystem)
	existingBoard := createPinTestAnnouncement(t, client, "Board", service.AnnouncementCategoryPricing)
	first, err := repo.TogglePin(ctx, existingGlobal.ID)
	require.NoError(t, err)
	require.True(t, first.Announcement.IsPinned)
	board, err := repo.ToggleCategoryPin(ctx, existingBoard.ID)
	require.NoError(t, err)
	require.True(t, board.Announcement.IsCategoryPinned)

	created := &service.Announcement{
		Title: "New", Content: "New content", Category: service.AnnouncementCategoryPricing,
		Status: service.AnnouncementStatusActive, NotifyMode: service.AnnouncementNotifyModeSilent,
		IsPinned: true, IsCategoryPinned: true,
	}
	require.NoError(t, repo.Create(ctx, created))
	require.True(t, created.IsPinned)
	require.True(t, created.IsCategoryPinned)
	require.False(t, client.Announcement.GetX(ctx, existingGlobal.ID).IsPinned)
	require.False(t, client.Announcement.GetX(ctx, existingBoard.ID).IsCategoryPinned)
	require.Equal(t, 1, client.Announcement.Query().Where(announcement.IsPinnedEQ(true)).CountX(ctx))
	require.Equal(t, 1, client.Announcement.Query().Where(announcement.IsCategoryPinnedEQ(true)).CountX(ctx))

	// Moving a board-pinned announcement to another board replaces that board's pin.
	third := createPinTestAnnouncement(t, client, "Third", service.AnnouncementCategoryModel)
	_, err = repo.ToggleCategoryPin(ctx, third.ID)
	require.NoError(t, err)
	loaded, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	loaded.Category = service.AnnouncementCategoryModel
	require.NoError(t, repo.Update(ctx, loaded))
	require.False(t, client.Announcement.GetX(ctx, third.ID).IsCategoryPinned)
	require.True(t, client.Announcement.GetX(ctx, created.ID).IsCategoryPinned)
}

func TestAnnouncementStatsAndReadCounts(t *testing.T) {
	ctx := context.Background()
	repo, client := newAnnouncementPinTestRepo(t)
	system := createPinTestAnnouncement(t, client, "System", service.AnnouncementCategorySystem)
	pricing := createPinTestAnnouncement(t, client, "Pricing", service.AnnouncementCategoryPricing)
	model := createPinTestAnnouncement(t, client, "Model", service.AnnouncementCategoryModel)
	_, err := client.Announcement.UpdateOneID(model.ID).SetStatus(service.AnnouncementStatusDraft).Save(ctx)
	require.NoError(t, err)
	_, err = repo.TogglePin(ctx, system.ID)
	require.NoError(t, err)
	_, err = repo.ToggleCategoryPin(ctx, pricing.ID)
	require.NoError(t, err)

	stats, err := repo.Stats(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.ByCategory[service.AnnouncementCategorySystem])
	require.Equal(t, int64(1), stats.ByCategory[service.AnnouncementCategoryPricing])
	require.Equal(t, int64(1), stats.ByCategory[service.AnnouncementCategoryModel])
	require.Equal(t, int64(2), stats.ByStatus[service.AnnouncementStatusActive])
	require.Equal(t, int64(1), stats.ByStatus[service.AnnouncementStatusDraft])
	require.Equal(t, int64(1), stats.GlobalPinned)
	require.Equal(t, int64(1), stats.CategoryPinned)

	user, err := client.User.Create().
		SetEmail("reader@example.com").
		SetPasswordHash("hash").
		SetStatus("active").
		Save(ctx)
	require.NoError(t, err)
	_, err = client.AnnouncementRead.Create().SetAnnouncementID(system.ID).SetUserID(user.ID).Save(ctx)
	require.NoError(t, err)
	_, err = client.AnnouncementRead.Create().SetAnnouncementID(pricing.ID).SetUserID(user.ID).Save(ctx)
	require.NoError(t, err)

	counts, err := repo.CountReadsByAnnouncementIDs(ctx, []int64{system.ID, pricing.ID, model.ID})
	require.NoError(t, err)
	require.Equal(t, int64(1), counts[system.ID])
	require.Equal(t, int64(1), counts[pricing.ID])
	require.Zero(t, counts[model.ID])
}
