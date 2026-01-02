# FORUM

A powerful, **Hacker News inspired** web forum built with Go. This platform facilitates deep user engagement through tiered content moderation, nested discussions, and a robust role-based access control system, all wrapped in a sleek, vintage-modern aesthetic.

---

## Technologies Used

*   **Core Engine:** Go (Golang) 1.24+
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
├── assets/          # Templates, Static files, Database & Schema
├── certs/           # SSL Certificates
├── cmd/             # Application entrypoints (main.go)
├── internal/        # Private application code (business logic)
├── .env             # Environment configuration
├── go.mod           # Go module definition
├── go.sum           # Go dependencies checksum
├── Dockerfile       # Containerization setup
├── runserver.sh     # Docker development automation script
└── README.md        # Documentation
```

---

## Database Topology

Our database schema is engineered for integrity, featuring cascading deletes, complex unique constraints, and status-driven content visibility.

```mermaid
erDiagram
    USERS {
        int id PK
        string username "UNIQUE"
        string email "UNIQUE"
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
        string name "UNIQUE"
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
        string description
        string status
        datetime created_at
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
    USERS ||--o{ REPORTS : "files"
    POSTS ||--o{ COMMENTS : "contains"
    POSTS ||--o{ POST_CATEGORIES : "tagged"
    CATEGORIES ||--o{ POST_CATEGORIES : "defines"
    COMMENTS ||--o{ COMMENTS : "replies"
    NOTIFICATIONS ||--|| USERS : "received_by"
    MODERATOR_REQUESTS ||--|| USERS : "requested_by"
    POSTS ||--o{ REPORTS : "has"
    COMMENTS ||--o{ REPORTS : "has"
```

---

## Installation & Setup

### 1. Environment Configuration
Create a `.env` file in the project root:

```env
PORT=8443
DB_PATH=./assets/database/forum.db
SCHEMA_PATH=./assets/database/schema.sql
STATIC_DIR=./assets/static/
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

#### Local Development
```bash
# Start the engine from root
go build -o forum ./cmd/server/main.go && ./forum
```

#### Using Docker
```bash
# Make the script executable
chmod +x runserver.sh

# Run with desired mapping (e.g., localhost:8443)
./runserver.sh 8443
```

> **Note:** Since the application enforces HSTS and uses self-signed certificates, your browser will show a security warning. Click **"Advanced"** -> **"Proceed to localhost"**. Always access the site via **`https://localhost:8443`**.

---

## Features

### Secure Permission Engine
*   **Tiered RBAC (Role-Based Access Control):** Granular permissions for Admins, Moderators, and Users.
*   **Centralized Authorization:** A dedicated `CanManageContent` engine ensures consistent permission enforcement.
*   **Hardened Rate Limiting:** Fixed-window IP-based rate limiting (300 req/min) with intelligent static-asset exemption.
*   **HTTP Method Enforcement:** Strict validation of HTTP methods (GET/POST) at the middleware layer.

### Sophisticated Content Lifecycle
*   **Approval Workflow:** Regulated content submission where new posts/comments enter a `pending` state for staff review.
*   **Community Reporting:** Integrated reporting system allowing users to flag inappropriate content for moderation.
*   **Staff Dashboard:** Centralized hub for admins and moderators to approve content, promote users, and resolve reports.
*   **Nested Discussions:** Deeply recursive comment engine with visual threading and depth limitations.

### Modern Minimalist Aesthetic
*   **Scoped Styling:** Separation of concerns between component-level CSS and template structure.
*   **Responsive Media:** Built-in image upload handling with server-side validation and reactive scaling.
*   **User Feedback:** Dynamic error handling and standardized layout data passing.

### Advanced User Engagement
*   **Engagement Notifications:** Users receive alerts for likes, dislikes, or comments on their content.
*   **Activity Tracking:** Dedicated views for users to track their own interaction history.
*   **Self-Correction:** Integrated editing and deletion tools for user-owned content.
*   **Notification Center:** A central hub for managing unread notifications and quick navigation.

