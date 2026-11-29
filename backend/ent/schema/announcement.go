package schema

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Announcement holds the schema definition for the Announcement entity.
//
// 删除策略：硬删除（已读记录通过外键级联删除）
type Announcement struct {
	ent.Schema
}

func (Announcement) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "announcements"},
	}
}

func (Announcement) Fields() []ent.Field {
	return []ent.Field{
		field.String("title").
			MaxLen(200).
			NotEmpty().
			Comment("公告标题"),
		field.String("content").
			SchemaType(map[string]string{dialect.Postgres: "text"}).
			NotEmpty().
			Comment("公告内容（支持 Markdown）"),
		field.String("category").
			MaxLen(20).
			Default(domain.AnnouncementCategorySystem).
			Comment("公告分组: system(系统公告), pricing(调价公告), model(模型更新)"),
		field.String("status").
			MaxLen(20).
			Default(domain.AnnouncementStatusDraft).
			Comment("状态: draft, active, archived"),
		field.String("notify_mode").
			MaxLen(20).
			Default(domain.AnnouncementNotifyModeSilent).
			Comment("通知模式: silent(仅铃铛), popup(弹窗提醒)"),
		field.Bool("is_pinned").
			Default(false).
			Comment("全局置顶（全站最多一个）"),
		field.Bool("is_category_pinned").
			Default(false).
			Comment("板块置顶（每个分组最多一个）"),
		field.JSON("targeting", domain.AnnouncementTargeting{}).
			Optional().
			SchemaType(map[string]string{dialect.Postgres: "jsonb"}).
			Comment("展示条件（JSON 规则）"),
		field.Time("starts_at").
			Optional().
			Nillable().
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}).
			Comment("开始展示时间（为空表示立即生效）"),
		field.Time("ends_at").
			Optional().
			Nillable().
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}).
			Comment("结束展示时间（为空表示永久生效）"),
		field.Int64("created_by").
			Optional().
			Nillable().
			Comment("创建人用户ID（管理员）"),
		field.Int64("updated_by").
			Optional().
			Nillable().
			Comment("更新人用户ID（管理员）"),
		field.Time("created_at").
			Immutable().
			Default(time.Now).
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now).
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}

func (Announcement) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("reads", AnnouncementRead.Type),
	}
}

func (Announcement) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("is_pinned").
			Unique().
			StorageKey("announcements_single_pinned").
			Annotations(entsql.IndexWhere("is_pinned = true")),
		index.Fields("category").
			Unique().
			StorageKey("announcements_single_category_pinned").
			Annotations(entsql.IndexWhere("is_category_pinned = true")),
		index.Fields("category"),
		index.Fields("status"),
		index.Fields("created_at"),
		index.Fields("starts_at"),
		index.Fields("ends_at"),
	}
}
