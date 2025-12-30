# FORUM

A powerful, **Hacker News inspired** web forum built with Go. This platform facilitates deep user engagement through tiered content moderation, nested discussions, and a robust role-based access control system, all wrapped in a sleek, vintage-modern aesthetic.

---

## 🚀 Technologies Used

* **Core Engine:** Go (Golang) 1.22+
* **Framework:** Standard Library (`net/http`) — zero external web frameworks for maximum performance.
* **Storage:** SQLite3 with sophisticated schema constraints.
* **Architecture:** Clean Repository Pattern for decoupled database and handler logic.
* **Security:** 
    * Industry-standard `bcrypt` for cryptographic password hashing.
    * Database-backed session management with UTC-accurate expiration.
    * Role-Based Access Control (RBAC) for Admins, Moderators, and Users.
    * **OAuth2 Integration:** Seamless login via Google and GitHub.

---

## 📂 Project Architecture

The codebase follows a modular, package-based architecture designed for scalability and maintainability.

```text
forum/
└── src/
    ├── cmd/server/             # Application entrypoint
    ├── internal/               # Core business logic
    │   ├── admin/              # Dashboard for promotion and report management
    │   ├── auth/               # RBAC, Session handling, and OAuth logic
    │   ├── categories/         # Taxonomic content organization
    │   ├── comments/           # Hierarchical discussion engine
    │   ├── middleware/         # Security and role-verification layers
    │   ├── moderator/          # Content reporting and moderation workflows
    │   ├── posts/              # Main content lifecycle and voting systems
    │   ├── sessions/           # Robust session lifecycle manager
    │   ├── utils/              # Environment and context helpers
    │   └── web/                # High-performance template rendering engine
    ├── assets/
    │   ├── static/             # Optimized CSS & static assets
    │   ├── database/           # SQLite DB and automated schema migrations
    │   └── templates/          # Role-aware HTML components
    └── go.mod                  # Dependency management
```

---

## 📊 Database Topology

Our database schema is engineered for integrity, featuring cascading deletes and complex unique constraints to ensure data consistency.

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
        string target_type "post | comment"
        int value "1 | -1"
    }
    MODERATOR_REQUESTS {
        int id PK
        int user_id FK
    }
    REPORTS {
        int id PK
        int reporter_id FK
        string target_type
        int target_id
        string reason
        string status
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

## 🛠️ Installation & Setup

### 1. Environment Configuration
Create a `.env` file in the `src/` directory:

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

### 2. Standard Execution
```bash
cd src
go mod tidy
go run cmd/server/main.go
```

### 3. Docker Deployment (Recommended)
```bash
cd src
chmod +x runserver.sh
./runserver.sh 127.0.0.1:8080
```

---

## ✨ Features

### 🔐 Multi-Role Access Control
*   **Users:** Create posts, participate in nested discussions, and vote on content.
*   **Moderators:** Review reported content and manage community quality.
*   **Administrators:** Promote users, manage categories, and oversee the entire dashboard.

### 🗨️ Discussion & Networking
*   **Nested Comments:** Deep-threading support with visual indentation.
*   **Categorization:** Multi-tag support for organizing posts.
*   **Dynamic Voting:** Real-time point tracking for posts and comments.

### 🛡️ Security First
*   **CSRF Protection:** Secure cookie handling with `SameSite=Lax` for seamless OAuth flow.
*   **Data Integrity:** Automated migrations via `schema.sql` ensure structural consistency.
*   **Strict Validation:** Server-side verification for all user inputs and image uploads.

---

## ⚖️ License
Distributed under the MIT License. See `LICENSE` for more information.

---
*Built with precision for Tomorrow School.*
