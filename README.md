# FORUM

A powerful, **Hacker News inspired** web forum built with Go. This platform facilitates deep user engagement through tiered content moderation, nested discussions, and a robust role-based access control system, all wrapped in a sleek, vintage-modern aesthetic.

---

## Technologies Used

*   **Core Engine:** Go (Golang) 1.22+
*   **Framework:** Standard Library (`net/http`) — zero external web frameworks for maximum performance.
*   **Storage:** SQLite3 with sophisticated schema constraints and CGO-enabled drivers.
*   **Architecture:** **Clean Architecture** with a strict Repository Pattern to decouple database operations from HTTP handlers.
*   **UI/UX:** Vanilla CSS with a modular design system (Reset, Typography, Components, Forms).
*   **Security:** 
    *   Industry-standard `bcrypt` for cryptographic password hashing.
    *   Database-backed session management with UTC-accurate expiration.
    *   **Tiered RBAC (Role-Based Access Control):** Granular permissions for Admins, Moderators, and Users.
    *   **OAuth2 Integration:** Seamless login via Google and GitHub.
    *   **Hardened HTTPS:** Mandatory TLS/SSL with HSTS (Strict-Transport-Security).
    *   **Rate Limiting:** Sliding-window rate limiter to prevent brute-force and DoS attacks.
    *   **Secure Headers:** CSP, XSS-Protection, and X-Frame-Options enforced.

---

## Project Architecture

The codebase follows a modular, package-based architecture designed for high maintainability and definitive separation of concerns.

```text
forum/
├── assets/          # Templates, Static files, Database
├── bin/             # External tools (mkcert, etc.)
├── certs/           # SSL Certificates
├── cmd/             # Application entrypoints (main.go)
├── internal/        # Private application code (business logic)
├── .env             # Environment configuration
├── go.mod           # Go module definition
├── Dockerfile       # Containerization setup
├── runserver.sh     # Development automation script
└── README.md        # Documentation
```

---

## Database Topology

Our database schema is engineered for integrity, featuring cascading deletes, complex unique constraints, and status-driven content visibility.

```mermaid
erDiagram
    USERS {
        int id PK
        string username UNIQUE
        string email UNIQUE
        string password_hash
        string role
        string google_id
        string github_id
        datetime created_at
    }
    SESSIONS {
        string id PK
        int user_id FK
        datetime created_at
        datetime expires_at
    }
    POSTS {
        int id PK
        int user_id FK
        string title
        string body
        string image_url
        string approval_status
        boolean approved
        datetime created_at
    }
    COMMENTS {
        int id PK
        int user_id FK
        int post_id FK
        int parent_id FK
        string body
        int depth
        string approval_status
        boolean approved
        datetime created_at
    }
    CATEGORIES {
        int id PK
        string name UNIQUE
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
    MODERATOR_REQUESTS {
        int id PK
        int user_id FK
        datetime requested_at
    }
    REPORTS {
        int id PK
        int reporter_id FK
        string target_type
        int target_id
        string reason
        string status
    }
    NOTIFICATIONS {
        int id PK
        int user_id FK
        int actor_id FK
        string target_type
        int target_id
        string notification_type
        boolean is_read
        datetime created_at
    }

    USERS ||--o{ SESSIONS : "manages"
    USERS ||--o{ POSTS : "authors"
    USERS ||--o{ COMMENTS : "participates"
    USERS ||--o{ LIKES : "votes"
    POSTS ||--o{ COMMENTS : "contains"
    POSTS ||--o{ POST_CATEGORIES : "tagged"
    CATEGORIES ||--o{ POST_CATEGORIES : "defines"
    COMMENTS ||--o{ COMMENTS : "replies"
    REPORTS ||--|| USERS : "reported_by"
    NOTIFICATIONS ||--|| USERS : "received_by"
    NOTIFICATIONS ||--|| USERS : "sent_by"
    MODERATOR_REQUESTS ||--|| USERS : "requested_by"
    LIKES ||--|| USERS : "voted_by" ||--|| POSTS : "targets"
    LIKES ||--|| USERS : "voted_by" ||--|| COMMENTS : "targets"
    POSTS ||--|| CATEGORIES : "belongs_to"
    COMMENTS ||--|| POSTS : "belongs_to"
    COMMENTS ||--|| COMMENTS : "replies_to"
    REPORTS ||--|| POSTS : "targets"
    REPORTS ||--|| COMMENTS : "targets"
    NOTIFICATIONS ||--|| POSTS : "targets"
    NOTIFICATIONS ||--|| COMMENTS : "targets"
    MODERATOR_REQUESTS ||--|| USERS : "requested_by"
```

---

## Installation & Setup

### 1. Environment Configuration
Create a `.env` file in the project root:

```env
PORT=8443
DB_PATH=./assets/database/forum.db
FORCE_HTTPS=true

# TLS/SSL Certificates
CERT_FILE=./certs/cert.pem
KEY_FILE=./certs/key.pem

# OAuth Credentials
GOOGLE_CLIENT_ID=your_google_id
GOOGLE_CLIENT_SECRET=your_google_secret
GOOGLE_REDIRECT_URI=https://localhost:8443/auth/google/callback

GITHUB_CLIENT_ID=your_github_id
GITHUB_CLIENT_SECRET=your_github_secret
GITHUB_REDIRECT_URI=https://localhost:8443/auth/github/callback
```

### 2. SSL Certificate Generation
For local development, you need self-signed certificates in the `certs/` folder:
```bash
mkdir -p certs
openssl req -x509 -newkey rsa:4096 -keyout certs/key.pem -out certs/cert.pem -sha256 -days 365 -nodes
```

### 3. Execution
```bash
# Clone and enter root directory
cd forum

# Start the engine from root
go run cmd/server/main.go
```

> **Note:** Since the application enforces HSTS and uses self-signed certificates, your browser will show a security warning. Click **"Advanced"** -> **"Proceed to localhost"**. Always access the site via **`https://localhost:8443`**.

---

## Features

### Secure Permission Engine
*   **Tiered RBAC (Role-Based Access Control):** Granular permissions for Admins, Moderators, and Users.
*   **Centralized Authorization:** A dedicated `CanManageContent` engine ensures consistent permission enforcement.
*   **Rate Limiting:** Intelligent IP-based rate limiting with automatic cleanup of stale visitor data.
*   **HTTP Method Enforcement:** Strict validation of HTTP methods (GET/POST) at the middleware layer.

### Sophisticated Content Lifecycle
*   **Approval Workflow:** Highly regulated content submission process where new posts/comments enter a `pending` state for staff review.
*   **Nested Discussions:** Deeply recursive comment engine with visual threading and depth limitations.
*   **Intelligent Filtering:** Sort posts by popularity, freshness, category, or participation status.

### Modern Minimalist Aesthetic
*   **Scoped Styling:** Separation of concerns between component-level CSS and template structure.
*   **Responsive Media:** Built-in image upload handling with server-side compression and class-based reactive scaling.
*   **User Feedback:** Dynamic error handling and standardized layout data passing for a smooth, single-page-style experience.

### Advanced User Engagement
*   **Real-time Notifications:** Users are instantly notified when their posts receive likes, dislikes, or comments.
*   **Activity Tracking:** Dedicated views for users to track their own posts and liked content.
*   **Self-Correction:** Users can edit or delete their own posts and comments to correct mistakes or retracted statements.
*   **Notification Center:** A central hub to manage unread notifications with quick navigation to the relevant discussion.

