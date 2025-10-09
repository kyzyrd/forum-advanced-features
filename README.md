# Social Media Platform

A Go-based web application for creating, viewing, and interacting with posts, comments, categories, and likes/dislikes, with user authentication and CSRF/rate-limiting protections.

## Project Structure

```
src/
├── cmd/
│   └── server/
│       └── main.go              # Application entrypoint
├── internal/
│   ├── db/
│   │   ├── schema.sql           # Database schema and migrations
│   │   └── db.go                # Database connection and migration logic
│   ├── auth/
│   │   ├── auth.go              # User registration, login, logout, and middleware
│   │   ├── session.go           # Session management logic
│   │   └── user.go              # User repository logic
│   ├── posts/
│   │   └── posts.go             # Post creation, retrieval, and listing
│   ├── comments/
│   │   └── comments.go          # Comment creation
│   ├── categories/
│   │   └── categories.go        # Category creation and listing
│   ├── likes/
│   │   └── likes.go             # Like/dislike functionality
│   ├── middleware/
│   │   └── middleware.go        # HTTP middleware for templates and auth
│   ├── web/
│   │   ├── static/
│   │   │   └── style.css        # CSS for templates
│   │   ├── templates/
│   │   │   ├── register.html    # User registration form
│   │   │   ├── login.html       # User login form
│   │   │   ├── create_post.html # Post creation form
│   │   │   ├── category_create.html # Category creation form
│   │   │   ├── categories.html  # Categories list
│   │   │   ├── posts.html       # Posts list
│   │   │   └── post.html        # Single post with comments
│   │   └── web.go               # Input sanitization utilities
│   ├── errormsg/
│   │   └── validation.go        # Error handling for validation
│   └── security/
│       ├── csrf.go              # CSRF token generation and validation
│       └── rate_limit.go        # Rate-limiting middleware
├── go.mod                       # Go module definition
└── go.sum                       # Go dependencies
```

## Database Schema

```mermaid
erDiagram
    USERS {
        int id PK
        string username
        string email
        string password_hash
        datetime created_at
    }
    POSTS {
        int id PK
        int user_id FK
        string title
        string body
        datetime created_at
    }
    COMMENTS {
        int id PK
        int post_id FK
        int user_id FK
        string content
        datetime created_at
    }
    LIKES {
        int id PK
        int user_id FK
        int target_id
        string target_type  // "post" or "comment"
        int value           // 1 = like, -1 = dislike
    }
    CATEGORIES {
        int id PK
        string name
    }
    post_categories {
        int post_id FK
        int category_id FK
    }
    SESSIONS {
        string id PK
        int user_id FK
        string ip_address
        string user_agent
        datetime created_at
        datetime expires_at
    }

    USERS ||--o{ POSTS : "creates"
    USERS ||--o{ COMMENTS : "writes"
    USERS ||--o{ LIKES : "gives"
    USERS ||--o{ SESSIONS : "has"
    POSTS ||--o{ COMMENTS : "has"
    POSTS ||--o{ LIKES : "receives"
    POSTS ||--o{ post_categories : "tagged with"
    CATEGORIES ||--o{ post_categories : "linked to"
    COMMENTS ||--o{ LIKES : "receives"
```

## Features
- User registration and login with session management
- Create, view, and categorize posts
- Comment on posts
- Like/dislike posts and comments
- CSRF protection for all POST requests
- Rate limiting for registration and login
- Input sanitization to prevent XSS
- SQLite database with migrations

## Setup Instructions

### Prerequisites
- Go 1.21+
- SQLite3
- Git

### Installation
1. Clone the repository:
   ```bash
   git clone <repository-url>
   cd src
   ```
2. Install dependencies:
   ```bash
   go mod tidy
   ```
3. Set up the database:
   - Ensure `schema.sql` is in `internal/db/`.
   - The application creates `src.db` in the project root by default.
4. (Optional) Configure environment variables:
   ```bash
   export DB_PATH=/path/to/database.db
   export TEMPLATE_DIR=/path/to/templates
   ```
5. Run the application:
   ```bash
   go run ./cmd/server/main.go
   ```
6. Access the application at `http://localhost:8080` (use HTTPS in production).

## Usage
- **Register**: `/register` to create a new account.
- **Login**: `/login` to access authenticated routes.
- **Posts**: `/posts` to view all posts; `/posts/create` to create a post.
- **Categories**: `/categories` to view or create categories; `/categories/<id>` to view posts by category.
- **Comments**: Add comments on individual post pages (`/posts/<id>`).
- **Likes/Dislikes**: Like or dislike posts/comments on post list or detail pages.
- **Logout**: `/logout` to end the session.

## Security
- **CSRF Protection**: All POST forms include CSRF tokens, validated by handlers.
- **Rate Limiting**: Applied to `/register` and `/login` (5 attempts per 15 minutes).
- **Input Sanitization**: Uses `bluemonday` for user inputs (via `web.go`).
- **Secure Cookies**: Session cookies use `HttpOnly`, `Secure` (HTTPS only), and `SameSite=Strict`.

## Dependencies
- `github.com/mattn/go-sqlite3`: SQLite driver
- (Assumed) `github.com/microcosm-cc/bluemonday`: Input sanitization
- Standard library: `net/http`, `html/template`, etc.

## Notes
- Ensure HTTPS in production to secure CSRF tokens and cookies.
- The `create_post.html` template dynamically populates categories from the database.
- Static assets are served from `./static/style.css`.
- Logs are written to stderr for database, CSRF, and session errors.

## Future Improvements
- Add category selection to `create_post.html` dynamically via API.
- Implement pagination for posts and comments.
- Add user profile pages.
- Enhance error handling with custom error pages.