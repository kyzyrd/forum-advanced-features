```text
project/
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
│   │   │   ├── layout.html      # base template
│   │   │   ├── login.html       # login page
│   │   │   ├── register.html    # registration page
│   │   │   ├── posts.html       # list of posts
│   │   │   ├── post_detail.html # post with comments
│   │   │   └── create_post.html # create new post
│   │   ├── csrf.go              # CSRF token generation & validation
│   │   └── sanitize.go          # sanitize user inputs
│   └── errors/
│       ├── http.go              # http error handling
│       ├── validation.go        # form validation errors
│       └── security.go          # security-related error responses
├── pkg/
│   └── models/
│       ├── user.go              # User struct
│       ├── session.go           # Session struct with ipAddress & userAgent
│       ├── post.go              # Post struct
│       ├── comment.go           # Comment struct
│       ├── category.go          # Category struct
│       ├── post_category.go     # PostCategory struct
│       └── like.go              # Like struct
├── tests/
│   ├── auth_test.go             # unit tests for auth
│   ├── forum_test.go            # unit tests for forum logic
│   ├── db_test.go               # unit tests for database
│   └── security_test.go         # tests for csrf, sanitize, rate limit, session ip/userAgent
├── docker/
│   ├── Dockerfile               # build Go app image
│   └── docker-compose.yml       # compose with app + SQLite volume
├── scripts/
│   └── run.sh                   # script: build & run containers
├── Makefile                     # make commands for docker
├── go.mod                       # module definition
└── go.sum                       # dependencies
```

``` text
   +-------------------+
   |      Users        |
   |-------------------|
   | id (PK)           |
   | email             |
   | username          |
   | passwordHash      |
   +-------------------+
            |
     1      |      N
            v
   +-------------------+
   |    Sessions       |
   |-------------------|
   | id (UUID, PK)     |
   | userID (FK)       |
   | expiresAt         |
   | ipAddress         |
   | userAgent         |
   +-------------------+


   +-------------------+
   |      Posts        |
   |-------------------|
   | id (PK)           |
   | userID (FK)       |
   | title             |
   | content           |
   | createdAt         |
   +-------------------+
            |
     1      |      N
            v
   +-------------------+
   |    Comments       |
   |-------------------|
   | id (PK)           |
   | userID (FK)       |
   | postID (FK)       |
   | content           |
   | createdAt         |
   +-------------------+


   +-------------------+       +-------------------+
   |    Categories     |       |  PostCategories   |
   |-------------------|       |-------------------|
   | id (PK)           |<---+  | postID (FK)       |
   | name              |     +-| categoryID (FK)   |
   +-------------------+       +-------------------+
                                  ^
                                  |
                                  | N
                                  |
                                  | 1
   +-------------------+          |
   |      Posts        |----------+
   +-------------------+


   +-------------------+
   |      Likes        |
   |-------------------|
   | id (PK)           |
   | userID (FK)       |
   | targetID          |
   | targetType        |  ← "post" or "comment"
   | value (1 or -1)   |
   +-------------------+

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
        int postID FK
        int commentID FK
        int value  // 1=like, -1=dislike
    }

    %% Relations
    Users ||--o{ Sessions : "has"
    Users ||--o{ Posts : "writes"
    Users ||--o{ Comments : "writes"
    Posts ||--o{ Comments : "has"
    Posts ||--o{ PostCategories : "categorized"
    Categories ||--o{ PostCategories : "used_in"
    Users ||--o{ Likes : "reacts"
    Posts ||--o{ Likes : "receives"
    Comments ||--o{ Likes : "receives"
