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
│   │   ├── repo.go              # 
│   │   └── rate_limit.go        # login attempt limiting
│   ├── forum/
│   │   ├── posts.go             # post handlers & logic
│   │   ├── comments.go          # comment handlers & logic
│   │   ├── categories.go        # categories handling
│   │   └── likes.go             # likes/dislikes handling
│   ├── filter/
│   │   └── filter.go            # filtering posts by category/created/liked
│   ├── ui/
│   │   ├── templates/
│   │   │   ├── css/
│   │   │   └── html/
│   │   ├── csrf.go              # CSRF token generation & validation
|   |   ├── render.go            # render template
│   │   └── sanitize.go          # sanitize user inputs
│   └── errors/
│       ├── http.go              # http error handling
│       └── validation.go        # form validation errors
├── pkg/
│   └── models/
│       └── models.go            # Structs
├── go.mod                       # module definition
└── go.sum                       # dependencies
```

```mermaid
erDiagram

    Users {
        int id PK
        string email
        string username
        string password_hash
    }

    Sessions {
        string id PK
        int user_id FK
        string ip_address
        string user_agent
        datetime created_at
        datetime expires_at
    }

    Posts {
        int id PK
        int user_id FK
        string title
        string body
        datetime created_at
    }

    Comments {
        int id PK
        int user_id FK
        int post_id FK
        string content
        datetime created_at
    }

    Categories {
        int id PK
        string name
    }

    PostCategories {
        int post_id FK
        int category_id FK
    }

    Likes {
        int id PK
        int user_id FK
        int target_id
        string target_type
        int value
    }

    %% Relations
    Users ||--o{ Sessions : has
    Users ||--o{ Posts : writes
    Users ||--o{ Comments : writes
    Users ||--o{ Likes : reacts

    Posts ||--o{ Comments : has
    Posts ||--o{ PostCategories : categorized
    Posts ||--o{ Likes : receives

    Comments ||--o{ Likes : receives

    Categories ||--o{ PostCategories : used_in
