-- ------------------------------------------------------------
-- Enable Foreign Key Enforcement
-- ------------------------------------------------------------
PRAGMA foreign_keys = ON;

-- ------------------------------------------------------------
-- USERS
-- Stores registered user accounts.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    email           TEXT NOT NULL UNIQUE,
    username        TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    role            TEXT NOT NULL CHECK(role IN ('user', 'admin')) DEFAULT 'user',
    blocked         BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_ci ON users(LOWER(email));
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_ci ON users(LOWER(username));

-- ------------------------------------------------------------
-- SESSIONS
-- Tracks user sessions for authentication and persistence.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL,
    ip_address TEXT,
    user_agent TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME NOT NULL CHECK(expires_at > CURRENT_TIMESTAMP),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

DELETE FROM sessions WHERE expires_at <= CURRENT_TIMESTAMP;
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);

-- ------------------------------------------------------------
-- POSTS
-- Main content table. Each post belongs to one user.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS posts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    title TEXT NOT NULL CHECK(length(TRIM(title)) BETWEEN 1 AND 200),
    body TEXT NOT NULL CHECK(length(TRIM(body)) BETWEEN 1 AND 3000),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_posts_user_id ON posts(user_id);
CREATE INDEX IF NOT EXISTS idx_posts_created_at ON posts(created_at);

-- Optional trigger to auto-update timestamps
CREATE TRIGGER IF NOT EXISTS trg_posts_updated_at
AFTER UPDATE ON posts
FOR EACH ROW
BEGIN
    UPDATE posts SET updated_at = CURRENT_TIMESTAMP WHERE id = OLD.id;
END;

-- ------------------------------------------------------------
-- COMMENTS
-- Threaded comment system supporting nesting via parent_id.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    post_id INTEGER NOT NULL,
    parent_id INTEGER DEFAULT NULL,
    content TEXT NOT NULL CHECK(length(TRIM(content)) BETWEEN 1 AND 1250),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME,
    depth INTEGER NOT NULL DEFAULT 0 CHECK(depth >= 0 AND depth <= 5),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
    FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_comments_post_id ON comments(post_id);
CREATE INDEX IF NOT EXISTS idx_comments_parent_id ON comments(parent_id);
CREATE INDEX IF NOT EXISTS idx_comments_created_at ON comments(created_at);

-- Trigger to set comment depth based on parent comment
CREATE TRIGGER IF NOT EXISTS trg_comments_set_depth
BEFORE INSERT ON comments
FOR EACH ROW
WHEN NEW.parent_id IS NOT NULL
BEGIN
    UPDATE comments
    SET depth = (SELECT depth + 1 FROM comments WHERE id = NEW.parent_id)
    WHERE id = NEW.id;
END;

-- Optional trigger to auto-update timestamps
CREATE TRIGGER IF NOT EXISTS trg_comments_updated_at
AFTER UPDATE ON comments
FOR EACH ROW
BEGIN
    UPDATE comments SET updated_at = CURRENT_TIMESTAMP WHERE id = OLD.id;
END;

-- ------------------------------------------------------------
-- CATEGORIES
-- Simple list of categories for classifying posts.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE CHECK(length(name) BETWEEN 1 AND 50)
);

-- ------------------------------------------------------------
-- POST_CATEGORIES
-- Many-to-many mapping between posts and categories.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS post_categories (
    post_id         INTEGER NOT NULL,
    category_id     INTEGER NOT NULL,
    PRIMARY KEY (post_id, category_id),
    FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
    FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_post_categories_post_category ON post_categories(post_id, category_id);
CREATE INDEX IF NOT EXISTS idx_post_categories_post_id ON post_categories(post_id);
CREATE INDEX IF NOT EXISTS idx_post_categories_category_id ON post_categories(category_id);

-- ------------------------------------------------------------
-- LIKES
-- Stores likes/dislikes for both posts and comments.
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS likes (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id         INTEGER NOT NULL,
    target_id       INTEGER NOT NULL,
    target_type     TEXT NOT NULL CHECK(target_type IN ('post', 'comment')),
    value           INTEGER NOT NULL CHECK(value IN (1, -1)),
    CONSTRAINT unique_user_target UNIQUE (user_id, target_id, target_type),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_likes_target ON likes(target_id, target_type);

