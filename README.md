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

---

## Project Architecture

The codebase follows a modular, package-based architecture designed for high maintainability and definitive separation of concerns.

```text
forum/
└── src/
    ├── cmd/server/             # Application entrypoint
    ├── internal/               # Core business logic (Internal-only)
    │   ├── admin/              # Management dashboard and promotion logic
    │   ├── auth/               # RBAC, Session handling, and OAuth logic
    │   ├── categories/         # Taxonomic content organization
    │   ├── comments/           # Hierarchical discussion engine
    │   ├── middleware/         # Security, recovery, and role-verification layers
    │   ├── models/             # Unified data structures and status constants
    │   ├── notifications/      # Real-time user notification engine
    │   ├── posts/              # Main content lifecycle and complex filtering
    │   ├── sessions/           # Robust session lifecycle manager
    │   ├── utils/              # Centralized permission and environment helpers
    │   └── web/                # High-performance, role-aware template engine
    ├── assets/
    │   ├── static/             # Scoped CSS modules (admin.css, components.css, etc.)
    │   ├── database/           # SQLite DB and automated schema migrations
    │   └── templates/          # Hierarchical, role-adaptive HTML components
    └── go.mod                  # Dependency management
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
        string role "user | moderator | admin"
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
        string approval_status "pending | approved | rejected"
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
        string approval_status "pending | approved | rejected"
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
        string target_type "post | comment"
        int value "1 | -1"
    }
    MODERATOR_REQUESTS {
        int id PK
        int user_id FK
        datetime requested_at
    }
    REPORTS {
        int id PK
        int reporter_id FK
        string target_type "post | comment"
        int target_id
        string reason
        string status "pending | resolved"
    }
    NOTIFICATIONS {
        int id PK
        int user_id FK
        int actor_id FK
        string target_type "post | comment"
        int target_id
        string notification_type "like | dislike | comment"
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
```

---

## Installation & Setup

### 1. Environment Configuration
Create a `.env` file in the `src/` directory to configure the platform:

```env
PORT=8080
DB_PATH=./assets/database/forum.db
FORCE_HTTPS=false

# OAuth Credentials
GOOGLE_CLIENT_ID=your_id
GOOGLE_CLIENT_SECRET=your_secret
GOOGLE_REDIRECT_URI=http://localhost:8080/auth/google/callback

GITHUB_CLIENT_ID=your_id
GITHUB_CLIENT_SECRET=your_secret
```

### 2. Execution
```bash
# Clone and enter directory
cd forum/src

# Install dependencies and start the engine
go run cmd/server/main.go
```

---

## Features

### Secure Permission Engine
*   **Role-Adaptive Dashboards:** A centralized management interface that dynamically adjusts features based on the user's role (Moderator vs. Admin).
*   **Global Deletion Synergy:** Staff (Moderators/Admins) have the authority to remove any content, while regular users retain control over their own contributions.
*   **Centralized Authorization:** A dedicated `CanManageContent` engine ensures consistent permission enforcement across lahat handlers.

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

