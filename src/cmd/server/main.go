package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	_ "modernc.org/sqlite"

	"src/internal/auth"
	"src/internal/db"
	"src/internal/filter"
	"src/internal/forum"
)

//--------------------------------------------------------------------------------------|

func main() {

	database, err := sql.Open("sqlite", "./src.db")
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := database.Ping(); err != nil {
		log.Fatal(err)
	}

	if err := db.Migrate(database); err != nil {
		log.Fatal(err)
	}

	repo := auth.NewDBRepo(database)
	sessionRepo := auth.NewSessionRepo(database)

	mux := http.NewServeMux()

	mux.HandleFunc("/register", auth.RegisterHandler(repo))
	mux.HandleFunc("/login", auth.LoginHandler(repo, sessionRepo))
	mux.HandleFunc("/logout", auth.LogoutHandler(sessionRepo))

	mux.Handle("/posts", auth.RequireAuthMiddleware(http.HandlerFunc(filter.GetPostsHandler(database)), sessionRepo))
	mux.Handle("/posts/", auth.RequireAuthMiddleware(http.HandlerFunc(forum.GetPostByIDHandler(database)), sessionRepo))
	mux.Handle("/posts/create", auth.RequireAuthMiddleware(http.HandlerFunc(forum.CreatePostHandler(database)), sessionRepo))
	mux.Handle("/comments/create", auth.RequireAuthMiddleware(http.HandlerFunc(forum.CreateCommentHandler(database)), sessionRepo))
	mux.Handle("/categories", auth.RequireAuthMiddleware(http.HandlerFunc(forum.GetCategoriesHandler(database)), sessionRepo))
	mux.Handle("/categories/create", auth.RequireAuthMiddleware(http.HandlerFunc(forum.CreateCategoryHandler(database)), sessionRepo))
	mux.Handle("/likes", auth.RequireAuthMiddleware(http.HandlerFunc(forum.ToggleLikeHandler(database)), sessionRepo))

	ip := ""
	port := 8080
	var addr string
	var listener net.Listener
	for i := port; i < 0xFFFF; i++ {
		addr = fmt.Sprintf("%s:%d", ip, i)
		listener, err = net.Listen("tcp", addr)
		if err == nil {
			hostPort := listener.Addr().String()
			url := fmt.Sprintf("http://localhost:%s", hostPort[strings.LastIndex(hostPort, ":")+1:])
			fmt.Printf("Server running at %s\n", url)
			break
		}
		fmt.Fprintf(os.Stderr, "Port %d unavailable: %v\n", i, err)
	}
	if listener == nil {
		fmt.Println("No available port found")
		os.Exit(1)
	}

	log.Fatal(http.Serve(listener, mux))
}
