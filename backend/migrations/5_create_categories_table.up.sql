CREATE TABLE IF NOT EXISTS categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(32) NOT NULL CHECK (type IN ('EXPENSE', 'INCOME', 'DEBT')),
    icon VARCHAR(64) NOT NULL DEFAULT '',
    description VARCHAR(500) NOT NULL DEFAULT '',
    parent_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_categories_user_id ON categories (user_id);
CREATE INDEX IF NOT EXISTS idx_categories_parent_id ON categories (parent_id);
CREATE INDEX IF NOT EXISTS idx_categories_deleted_at ON categories (deleted_at);

-- Unique category name per user per parent level. COALESCE lets the
-- index cover root categories (parent_id IS NULL) as well as children.
CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_user_parent_name_active
ON categories (user_id, COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'), name)
WHERE deleted_at IS NULL;
