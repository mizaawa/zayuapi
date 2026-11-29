package dto

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type Announcement struct {
	ID               int64  `json:"id"`
	Title            string `json:"title"`
	Content          string `json:"content"`
	Category         string `json:"category"`
	Status           string `json:"status"`
	NotifyMode       string `json:"notify_mode"`
	IsPinned         bool   `json:"is_pinned"`
	IsCategoryPinned bool   `json:"is_category_pinned"`
	ReadCount        int64  `json:"read_count"`

	Targeting service.AnnouncementTargeting `json:"targeting"`

	StartsAt *time.Time `json:"starts_at,omitempty"`
	EndsAt   *time.Time `json:"ends_at,omitempty"`

	CreatedBy *int64 `json:"created_by,omitempty"`
	UpdatedBy *int64 `json:"updated_by,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type UserAnnouncement struct {
	ID               int64  `json:"id"`
	Title            string `json:"title"`
	Content          string `json:"content"`
	Category         string `json:"category"`
	NotifyMode       string `json:"notify_mode"`
	IsPinned         bool   `json:"is_pinned"`
	IsCategoryPinned bool   `json:"is_category_pinned"`

	StartsAt *time.Time `json:"starts_at,omitempty"`
	EndsAt   *time.Time `json:"ends_at,omitempty"`

	ReadAt *time.Time `json:"read_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func AnnouncementFromService(a *service.Announcement) *Announcement {
	if a == nil {
		return nil
	}
	return &Announcement{
		ID:               a.ID,
		Title:            a.Title,
		Content:          a.Content,
		Category:         a.Category,
		Status:           a.Status,
		NotifyMode:       a.NotifyMode,
		IsPinned:         a.IsPinned,
		IsCategoryPinned: a.IsCategoryPinned,
		ReadCount:        a.ReadCount,
		Targeting:        a.Targeting,
		StartsAt:         a.StartsAt,
		EndsAt:           a.EndsAt,
		CreatedBy:        a.CreatedBy,
		UpdatedBy:        a.UpdatedBy,
		CreatedAt:        a.CreatedAt,
		UpdatedAt:        a.UpdatedAt,
	}
}

func UserAnnouncementFromService(a *service.UserAnnouncement) *UserAnnouncement {
	if a == nil {
		return nil
	}
	return &UserAnnouncement{
		ID:               a.Announcement.ID,
		Title:            a.Announcement.Title,
		Content:          a.Announcement.Content,
		Category:         a.Announcement.Category,
		NotifyMode:       a.Announcement.NotifyMode,
		IsPinned:         a.Announcement.IsPinned,
		IsCategoryPinned: a.Announcement.IsCategoryPinned,
		StartsAt:         a.Announcement.StartsAt,
		EndsAt:           a.Announcement.EndsAt,
		ReadAt:           a.ReadAt,
		CreatedAt:        a.Announcement.CreatedAt,
		UpdatedAt:        a.Announcement.UpdatedAt,
	}
}
