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
        string passwordHash
    }

    Sessions {
        string id PK
        int userID FK
        datetime expiresAt
        string ipAddress
        string userAgent
    }

    Posts {
        int id PK
        int userID FK
        string title
        string content
        datetime createdAt
    }

    Comments {
        int id PK
        int userID FK
        int postID FK
        string content
        datetime createdAt
    }

    Categories {
        int id PK
        string name
    }

    PostCategories {
        int postID FK
        int categoryID FK
    }

    Likes {
        int id PK
        int userID FK
        int targetID
        string targetType
        int value
    }

    %% Relations
    Users ||--o{ Sessions : has
    Users ||--o{ Posts : writes
    Users ||--o{ Comments : writes
    Posts ||--o{ Comments : has
    Posts ||--o{ PostCategories : categorized
    Categories ||--o{ PostCategories : used_in
    Users ||--o{ Likes : reacts
    Posts ||--o{ Likes : receives
    Comments ||--o{ Likes : receives
