-- 公告分组：system（系统公告）、pricing（调价公告）、model（模型更新）
ALTER TABLE announcements ADD COLUMN IF NOT EXISTS category VARCHAR(20) NOT NULL DEFAULT 'system';
ALTER TABLE announcements ADD COLUMN IF NOT EXISTS is_category_pinned BOOLEAN NOT NULL DEFAULT FALSE;

-- 历史公告统一归入系统公告，避免出现空分组。
UPDATE announcements SET category = 'system' WHERE category IS NULL OR category = '';

CREATE INDEX IF NOT EXISTS idx_announcements_category ON announcements(category);

-- 每个分组最多一条板块置顶；全局置顶的唯一索引由 205 迁移维护。
CREATE UNIQUE INDEX IF NOT EXISTS announcements_single_category_pinned
    ON announcements (category) WHERE is_category_pinned = TRUE;

COMMENT ON COLUMN announcements.category IS '公告分组: system, pricing, model';
COMMENT ON COLUMN announcements.is_category_pinned IS '板块置顶（每个分组最多一条）';
