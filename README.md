```text
src/
├── cmd/
│   └── server/
│       └── main.go              # entrypoint
├── internal/
│   ├── db/
│   │   ├── schema.sql           # database migrations
│   │   └── db.go                # database connection & queries
│   ├── auth/
│   │   ├── auth.go              # login, register, logout, session management
│   │   ├── middleware.go        # auth middleware
│   │   ├── session.go           # 
│   │   ├── user.go              # 
│   │   └── rate_limit.go        # login attempt limiting
│   ├── forum/
│   │   ├── posts.go             # post handlers & logic
│   │   ├── comments.go          # comment handlers & logic
│   │   ├── categories.go        # categories handling
│   │   └── likes.go             # likes/dislikes handling
│   ├── web/
│   │   ├── templates/
|   |   |── css/
│   │   ├── csrf.go              # CSRF token generation & validation
|   |   ├── render.go            # render template
│   │   └── sanitize.go          # sanitize user inputs
│   └── errors/
│       ├── http.go              # http error handling
│       └── validation.go        # form validation errors
├── internal/
│   └── models/
│       └── models.go            # Structs
├── go.mod                       # module definition
└── go.sum                       # dependencies
```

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

    TAGS {
        int id PK
        string name
    }

    post_categories {
        int post_id FK
        int tag_id FK
    }

    SESSIONS {
        string id PK
        int user_id FK
        string ip_address
        string user_agent
        datetime created_at
        datetime expires_at
    }

    %% -------------------- Relationships -------------------- %%

    USERS ||--o{ POSTS : "creates"
    USERS ||--o{ COMMENTS : "writes"
    USERS ||--o{ LIKES : "gives"
    USERS ||--o{ SESSIONS : "has"

    POSTS ||--o{ COMMENTS : "has"
    POSTS ||--o{ LIKES : "receives"
    POSTS ||--o{ post_categories : "tagged with"
    TAGS ||--o{ post_categories : "linked to"

    COMMENTS ||--o{ LIKES : "receives"

