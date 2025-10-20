# Forum

Go-based web forum for user communication, post categorization, and interaction with likes/dislikes, using SQLite for data storage and secure authentication.

## Project Structure

```
forum/
├── Dockerfile            # Docker configuration
├── go.mod                # Go module definition
├── go.sum                # Go dependencies
├── cmd/server/
│   └── main.go           # Application entrypoint
├── internal/
│   ├── auth/
│   │   └── auth.go       # User registration, login, logout
│   ├── categories/
│   │   └── categories.go # Category creation and listing
│   ├── comments/
│   │   └── comments.go   # Comment creation and deletion
│   ├── config/
│   │   └── config.go     # Application setup and routing
│   ├── db/
│   │   ├── db.go         # Database connection and migration
│   │   └── schema.sql    # SQLite schema
│   ├── errormsg/
│   │   └── errormsg.go   # Validation and error messages
│   ├── models/
│   │   └── models.go     # Data models
│   ├── posts/
│   │   └── posts.go      # Post creation, retrieval, deletion, and likes
│   ├── sessions/
│   │   └── sessions.go   # Session management
│   ├── utils/
│   │   └── utils.go      # Utility functions
│   └── web/
│       └── web.go        # Template rendering and static file serving
├── web    
│    ├── static/
│    │   ├── reset.css              # CSS reset
│    │   └── layout.css             # Styling for templates
│    └── templates/
│        ├── layout.html            # Base template
│        ├── login.html             # User login form
│        ├── register.html          # User registration form
│        ├── posts.html             # Posts list
│        ├── post.html              # Single post with comments
│        ├── categories.html        # Categories list
│        ├── create_post.html       # Post creation form
│        ├── category_create.html   # Category creation form
│        └── like_dislike.html      # Like/dislike buttons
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
        string role
        boolean blocked
    }
    SESSIONS {
        string id PK
        int user_id FK
        string ip_address
        string user_agent
        datetime created_at
        datetime expires_at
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
        int user_id FK
        int post_id FK
        int parent_id
        string content
        datetime created_at
        int depth
    }
    CATEGORIES {
        int id PK
        string name
    }
    POST_CATEGORIES {
        int post_id FK
        int category_id FK
    }
    LIKES {
        int id PK
        int user_id FK
        int target_id
        string target_type
        int value
    }

    USERS ||--o{ SESSIONS : owns
    USERS ||--o{ POSTS : creates
    USERS ||--o{ COMMENTS : writes
    USERS ||--o{ LIKES : gives
    POSTS ||--o{ COMMENTS : has
    POSTS ||--o{ LIKES : receives
    POSTS ||--o{ POST_CATEGORIES : tagged_with
    CATEGORIES ||--o{ POST_CATEGORIES : linked_to
    COMMENTS ||--o{ LIKES : receives
    COMMENTS ||--o{ COMMENTS : parent
```

## Features
- **User Authentication**: Register and log in with email, username, and password (encrypted with bcrypt). Sessions use secure cookies with 24-hour expiration.
- **Posts**: Create, view, and delete posts (by creator). Filter by categories, user-created posts, or liked posts.
- **Comments**: Create and delete comments (by creator) with threaded replies (up to depth 5).
- **Categories**: Create and assign categories to posts for filtering.
- **Likes/Dislikes**: Registered users can like or dislike posts/comments (one vote per user per item).
- **Security**: Input validation, secure cookies (`HttpOnly`, `Secure`, `SameSite=Strict`), and SQLite constraints.
- **Database**: SQLite with migrations for users, sessions, posts, comments, categories, and likes.

## Setup Instructions

### Prerequisites
- Go 1.21+
- SQLite3
- Git
- Docker 

### Installation
1. Clone the repository:
   ```bash
   git clone https://01.tomorrow-school.ai/git/dkyzyr/forum.git
   cd forum
   ```
2. Install dependencies:
   ```bash
   go mod tidy
   ```
3. Run the application:
   ```bash
   go run cmd/server/main.go
   ```
   - Creates `internal/databse/src.db` automatically via migrations.
4. Access at `http://localhost:8080` (use HTTPS in production).

### Docker
1. Build the Docker image:
   ```bash
   docker build -t forum .
   ```
2. Run the container:
   ```bash
   docker run -p 8080:8080 forum
   ```

## Usage
- **Register**: `/register` to create an account.
- **Login**: `/login` to access authenticated features.
- **Posts**: View all posts at `/posts`, create at `/posts/create`, view single post at `/posts/<id>`.
- **Comments**: Add/delete comments on post pages (`/posts/<id>`).
- **Categories**: View at `/categories`, create at `/categories/create`, filter posts by category via `/posts?category=<id>`.
- **Likes/Dislikes**: Like/dislike posts/comments on post list or detail pages.
- **Logout**: `/logout` to end session.

## Security
- **Password Encryption**: Uses `golang.org/x/crypto/bcrypt`.
- **Cookies**: Secure session cookies with `HttpOnly`, `Secure` (HTTPS only), and `SameSite=Strict`.
- **Input Validation**: Enforced via `errormsg.go` for email, username, password, and content lengths.
- **Database Constraints**: Unique indexes on email/username, foreign keys, and checks in `schema.sql`.

## Dependencies
- `github.com/mattn/go-sqlite3`: SQLite driver
- `golang.org/x/crypto/bcrypt`: Password hashing
- Standard Go libraries: `net/http`, `html/template`, etc.

## Notes
- HTTPS is recommended in production for secure cookies.
- Database migrations run automatically on startup (`schema.sql`).
- Logs are written to stderr for errors (database, sessions, etc.).
- No frontend frameworks used; pure HTML/CSS.
- Unit tests are recommended (e.g., `posts_test.go`) but not included.
