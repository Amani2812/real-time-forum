package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/gorilla/websocket"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

// Database
var db *sql.DB

// WebSocket upgrader
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow connections from any origin
	},
}

// WebSocket connection manager
type Hub struct {
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
}

type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	userID string
}

type Message struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

// Models
type User struct {
	ID        string    `json:"id"`
	Nickname  string    `json:"nickname"`
	Email     string    `json:"email"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Age       int       `json:"age"`
	Gender    string    `json:"gender"`
	IsAdmin   bool      `json:"is_admin"`
	CreatedAt time.Time `json:"created_at"`
}

type Post struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	Title          string    `json:"title"`
	Content        string    `json:"content"`
	Category       string    `json:"category"`
	AuthorNickname string    `json:"author_nickname"`
	AuthorName     string    `json:"author_name"`
	CreatedAt      time.Time `json:"created_at"`
	CommentCount   int       `json:"comment_count"`
	LikeCount      int       `json:"like_count"`
	IsLiked        bool      `json:"is_liked"`
}

type Comment struct {
	ID             string    `json:"id"`
	PostID         string    `json:"post_id"`
	UserID         string    `json:"user_id"`
	Content        string    `json:"content"`
	AuthorNickname string    `json:"author_nickname"`
	AuthorName     string    `json:"author_name"`
	CreatedAt      time.Time `json:"created_at"`
}

type ChatMessage struct {
	ID        string    `json:"id"`
	FromUser  string    `json:"from_user_id"`
	ToUser    string    `json:"to_user_id"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

type Like struct {
	ID        string    `json:"id"`
	PostID    string    `json:"post_id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID     string    `json:"id"`
	UserID string    `json:"user_id"`
	Expiry time.Time `json:"expiry"`
}

// Global variables
var hub *Hub

func main() {
	// Initialize database
	initDB()

	// Initialize WebSocket hub
	hub = &Hub{
		broadcast:  make(chan []byte),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		clients:    make(map[*Client]bool),
	}
	go hub.run()

	// Routes
	http.HandleFunc("/", serveHome)
	http.HandleFunc("/api/auth/register", registerHandler)
	http.HandleFunc("/api/auth/login", loginHandler)
	http.HandleFunc("/api/auth/logout", logoutHandler)
	http.HandleFunc("/api/auth/me", meHandler)
	http.HandleFunc("/api/posts", postsHandler)
	http.HandleFunc("/api/posts/", postDetailHandler)
	http.HandleFunc("/api/comments", commentsHandler)
	http.HandleFunc("/api/likes/", likesHandler)
	http.HandleFunc("/api/users/online", onlineUsersHandler)
	http.HandleFunc("/api/chat/", chatHandler)
	http.HandleFunc("/api/chat/send", sendMessageHandler)
	http.HandleFunc("/api/admin/stats", adminStatsHandler)
	http.HandleFunc("/api/admin/users", adminUsersHandler)
	http.HandleFunc("/api/admin/export/", exportHandler)
	http.HandleFunc("/ws", wsHandler)

	fmt.Println("Server starting on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func initDB() {
	var err error
	db, err = sql.Open("sqlite3", "./forum.db")
	if err != nil {
		log.Fatal(err)
	}

	// Create tables
	createTables := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			nickname TEXT UNIQUE NOT NULL,
			email TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			first_name TEXT NOT NULL,
			last_name TEXT NOT NULL,
			age INTEGER NOT NULL,
			gender TEXT NOT NULL,
			is_admin BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS posts (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			category TEXT NOT NULL,
			author_nickname TEXT NOT NULL,
			author_name TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users (id)
		)`,
		`CREATE TABLE IF NOT EXISTS comments (
			id TEXT PRIMARY KEY,
			post_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			content TEXT NOT NULL,
			author_nickname TEXT NOT NULL,
			author_name TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (post_id) REFERENCES posts (id),
			FOREIGN KEY (user_id) REFERENCES users (id)
		)`,
		`CREATE TABLE IF NOT EXISTS likes (
			id TEXT PRIMARY KEY,
			post_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (post_id) REFERENCES posts (id),
			FOREIGN KEY (user_id) REFERENCES users (id),
			UNIQUE(post_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			from_user_id TEXT NOT NULL,
			to_user_id TEXT NOT NULL,
			content TEXT NOT NULL,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (from_user_id) REFERENCES users (id),
			FOREIGN KEY (to_user_id) REFERENCES users (id)
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expiry DATETIME NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users (id)
		)`,
	}

	for _, query := range createTables {
		_, err := db.Exec(query)
		if err != nil {
			log.Fatal(err)
		}
	}

	// Clean up expired sessions on startup
	_, err = db.Exec("DELETE FROM sessions WHERE expiry < datetime('now')")
	if err != nil {
		log.Printf("Failed to clean up expired sessions: %v", err)
	}
}

func serveHome(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "index.html")
}

func generateSessionID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

func checkPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func createSession(userID string) (string, error) {
	sessionID := generateSessionID()
	expiry := time.Now().Add(24 * time.Hour)

	_, err := db.Exec("INSERT INTO sessions (id, user_id, expiry) VALUES (?, ?, ?)", sessionID, userID, expiry)
	if err != nil {
		return "", err
	}

	return sessionID, nil
}

func deleteSession(sessionID string) error {
	_, err := db.Exec("DELETE FROM sessions WHERE id = ?", sessionID)
	return err
}

func getSessionUser(sessionID string) (*User, error) {
	var session Session
	err := db.QueryRow("SELECT id, user_id, expiry FROM sessions WHERE id = ?", sessionID).
		Scan(&session.ID, &session.UserID, &session.Expiry)

	if err != nil {
		return nil, err
	}

	if session.Expiry.Before(time.Now()) {
		deleteSession(sessionID) // Clean up expired session
		return nil, fmt.Errorf("session expired")
	}

	var user User
	err = db.QueryRow("SELECT id, nickname, email, first_name, last_name, age, gender, is_admin, created_at FROM users WHERE id = ?", session.UserID).
		Scan(&user.ID, &user.Nickname, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Gender, &user.IsAdmin, &user.CreatedAt)

	return &user, err
}

func getCurrentUser(r *http.Request) (*User, error) {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return nil, err
	}

	return getSessionUser(cookie.Value)
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	w.Header().Set("Access-Control-Allow-Credentials", "true")
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Nickname  string `json:"nickname"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Age       int    `json:"age"`
		Gender    string `json:"gender"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Check if user exists
	var exists bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE email = ? OR nickname = ?)", req.Email, req.Nickname).Scan(&exists)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if exists {
		http.Error(w, "User already exists", http.StatusBadRequest)
		return
	}

	// Hash password
	hashedPassword, err := hashPassword(req.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Generate user ID
	userID := uuid.Must(uuid.NewV4()).String()

	// Check if this is the first user (make admin)
	var userCount int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&userCount)
	isAdmin := userCount == 0

	// Insert user
	_, err = db.Exec("INSERT INTO users (id, nickname, email, password_hash, first_name, last_name, age, gender, is_admin) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		userID, req.Nickname, req.Email, hashedPassword, req.FirstName, req.LastName, req.Age, req.Gender, isAdmin)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Create session
	sessionID, err := createSession(userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Set cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		Path:     "/",
	})

	user := User{
		ID:        userID,
		Nickname:  req.Nickname,
		Email:     req.Email,
		FirstName: req.FirstName,
		LastName:  req.LastName,
		Age:       req.Age,
		Gender:    req.Gender,
		IsAdmin:   isAdmin,
		CreatedAt: time.Now(),
	}

	log.Printf("User registered: %s (%s)", req.Nickname, req.Email)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Registration successful",
		"user":    user,
	})
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		EmailOrNickname string `json:"email_or_nickname"`
		Password        string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var user User
	var passwordHash string
	err := db.QueryRow("SELECT id, nickname, email, first_name, last_name, age, gender, is_admin, created_at, password_hash FROM users WHERE email = ? OR nickname = ?",
		req.EmailOrNickname, req.EmailOrNickname).
		Scan(&user.ID, &user.Nickname, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Gender, &user.IsAdmin, &user.CreatedAt, &passwordHash)

	if err != nil || !checkPassword(req.Password, passwordHash) {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Create session
	sessionID, err := createSession(user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Set cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		Path:     "/",
	})

	log.Printf("User logged in: %s", user.Nickname)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Login successful",
		"user":    user,
	})
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	cookie, err := r.Cookie("session_id")
	if err == nil {
		deleteSession(cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Path:     "/",
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Logout successful"})
}

func meHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	user, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

func postsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	switch r.Method {
	case "GET":
		// Get current user to check if they liked posts
		currentUser, err := getCurrentUser(r)
		userID := ""
		if err == nil {
			userID = currentUser.ID
		}

		query := `
			SELECT p.id, p.user_id, p.title, p.content, p.category, p.author_nickname, p.author_name, p.created_at,
			(SELECT COUNT(*) FROM comments c WHERE c.post_id = p.id) AS comment_count,
			(SELECT COUNT(*) FROM likes l WHERE l.post_id = p.id) AS like_count,
			CASE WHEN ? != '' AND EXISTS(SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = ?) THEN 1 ELSE 0 END AS is_liked
			FROM posts p 
			ORDER BY p.created_at DESC LIMIT 50`

		rows, err := db.Query(query, userID, userID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var posts []Post
		for rows.Next() {
			var post Post
			var isLikedInt int
			err := rows.Scan(&post.ID, &post.UserID, &post.Title, &post.Content, &post.Category, &post.AuthorNickname, &post.AuthorName, &post.CreatedAt, &post.CommentCount, &post.LikeCount, &isLikedInt)
			if err != nil {
				continue
			}
			post.IsLiked = isLikedInt == 1
			posts = append(posts, post)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(posts)

	case "POST":
		user, err := getCurrentUser(r)
		if err != nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		var req struct {
			Title    string `json:"title"`
			Content  string `json:"content"`
			Category string `json:"category"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		postID := uuid.Must(uuid.NewV4()).String()
		authorName := user.FirstName + " " + user.LastName

		_, err = db.Exec("INSERT INTO posts (id, user_id, title, content, category, author_nickname, author_name) VALUES (?, ?, ?, ?, ?, ?, ?)",
			postID, user.ID, req.Title, req.Content, req.Category, user.Nickname, authorName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		post := Post{
			ID:             postID,
			UserID:         user.ID,
			Title:          req.Title,
			Content:        req.Content,
			Category:       req.Category,
			AuthorNickname: user.Nickname,
			AuthorName:     authorName,
			CreatedAt:      time.Now(),
			CommentCount:   0,
			LikeCount:      0,
			IsLiked:        false,
		}

		// Broadcast new post to all connected clients
		wsMessage := Message{
			Type: "new_post",
			Data: post,
		}
		msgBytes, _ := json.Marshal(wsMessage)
		hub.broadcast <- msgBytes

		log.Printf("Post created by %s: %s", user.Nickname, req.Title)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(post)
	}
}

func postDetailHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	postID := strings.TrimPrefix(r.URL.Path, "/api/posts/")

	if strings.Contains(postID, "/comments") {
		postID = strings.Replace(postID, "/comments", "", 1)

		rows, err := db.Query("SELECT id, post_id, user_id, content, author_nickname, author_name, created_at FROM comments WHERE post_id = ? ORDER BY created_at ASC", postID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var comments []Comment
		for rows.Next() {
			var comment Comment
			err := rows.Scan(&comment.ID, &comment.PostID, &comment.UserID, &comment.Content, &comment.AuthorNickname, &comment.AuthorName, &comment.CreatedAt)
			if err != nil {
				continue
			}
			comments = append(comments, comment)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(comments)
		return
	}

	// Get current user to check if they liked the post
	currentUser, err := getCurrentUser(r)
	userID := ""
	if err == nil {
		userID = currentUser.ID
	}

	var post Post
	var isLikedInt int
	query := `
		SELECT p.id, p.user_id, p.title, p.content, p.category, p.author_nickname, p.author_name, p.created_at,
		(SELECT COUNT(*) FROM comments c WHERE c.post_id = p.id) AS comment_count,
		(SELECT COUNT(*) FROM likes l WHERE l.post_id = p.id) AS like_count,
		CASE WHEN ? != '' AND EXISTS(SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = ?) THEN 1 ELSE 0 END AS is_liked
		FROM posts p WHERE p.id = ?`

	err = db.QueryRow(query, userID, userID, postID).
		Scan(&post.ID, &post.UserID, &post.Title, &post.Content, &post.Category, &post.AuthorNickname, &post.AuthorName, &post.CreatedAt, &post.CommentCount, &post.LikeCount, &isLikedInt)
	post.IsLiked = isLikedInt == 1

	if err != nil {
		http.Error(w, "Post not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(post)
}

func commentsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		PostID  string `json:"post_id"`
		Content string `json:"content"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	commentID := uuid.Must(uuid.NewV4()).String()
	authorName := user.FirstName + " " + user.LastName

	_, err = db.Exec("INSERT INTO comments (id, post_id, user_id, content, author_nickname, author_name) VALUES (?, ?, ?, ?, ?, ?)",
		commentID, req.PostID, user.ID, req.Content, user.Nickname, authorName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	comment := Comment{
		ID:             commentID,
		PostID:         req.PostID,
		UserID:         user.ID,
		Content:        req.Content,
		AuthorNickname: user.Nickname,
		AuthorName:     authorName,
		CreatedAt:      time.Now(),
	}

	// Broadcast new comment to all connected clients
	wsMessage := Message{
		Type: "new_comment",
		Data: comment,
	}
	msgBytes, _ := json.Marshal(wsMessage)
	hub.broadcast <- msgBytes

	log.Printf("Comment added by %s to post %s", user.Nickname, req.PostID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(comment)
}

func onlineUsersHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	currentUser, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Query users with last message timestamp for Discord-like ordering
	query := `
		SELECT DISTINCT u.id, u.nickname, u.first_name, u.last_name, 
		       COALESCE(MAX(m.timestamp), '1900-01-01') as last_message_time
		FROM users u 
		LEFT JOIN messages m ON (
			(m.from_user_id = ? AND m.to_user_id = u.id) OR 
			(m.from_user_id = u.id AND m.to_user_id = ?)
		)
		WHERE u.id != ?
		GROUP BY u.id, u.nickname, u.first_name, u.last_name
		ORDER BY last_message_time DESC, u.first_name ASC, u.last_name ASC`

	rows, err := db.Query(query, currentUser.ID, currentUser.ID, currentUser.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var users []map[string]interface{}
	for rows.Next() {
		var user User
		var lastMessageTime string
		err := rows.Scan(&user.ID, &user.Nickname, &user.FirstName, &user.LastName, &lastMessageTime)
		if err != nil {
			continue
		}

		isOnline := false
		for client := range hub.clients {
			if client.userID == user.ID {
				isOnline = true
				break
			}
		}

		users = append(users, map[string]interface{}{
			"user":              user,
			"is_online":         isOnline,
			"last_message_time": lastMessageTime,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

func chatHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	currentUser, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	userID := strings.TrimPrefix(r.URL.Path, "/api/chat/")

	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		page, _ = strconv.Atoi(p)
	}
	// Clamp page to minimum 1
	if page < 1 {
		page = 1
	}

	limit := 10
	if l := r.URL.Query().Get("limit"); l != "" {
		limit, _ = strconv.Atoi(l)
	}
	// Clamp limit to [1, 10]
	if limit < 1 {
		limit = 1
	}
	if limit > 10 {
		limit = 10
	}

	offset := (page - 1) * limit

	rows, err := db.Query(`
		SELECT id, from_user_id, to_user_id, content, timestamp 
		FROM messages 
		WHERE (from_user_id = ? AND to_user_id = ?) OR (from_user_id = ? AND to_user_id = ?)
		ORDER BY timestamp DESC 
		LIMIT ? OFFSET ?`,
		currentUser.ID, userID, userID, currentUser.ID, limit+1, offset)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var messages []ChatMessage
	for rows.Next() {
		var msg ChatMessage
		err := rows.Scan(&msg.ID, &msg.FromUser, &msg.ToUser, &msg.Content, &msg.Timestamp)
		if err != nil {
			continue
		}
		messages = append(messages, msg)
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	// Reverse messages (oldest first)
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}

	result := map[string]interface{}{
		"messages": messages,
		"has_more": hasMore,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func sendMessageHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	currentUser, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		ToUserID string `json:"to_user_id"`
		Content  string `json:"content"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	messageID := uuid.Must(uuid.NewV4()).String()

	_, err = db.Exec("INSERT INTO messages (id, from_user_id, to_user_id, content) VALUES (?, ?, ?, ?)",
		messageID, currentUser.ID, req.ToUserID, req.Content)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	message := ChatMessage{
		ID:        messageID,
		FromUser:  currentUser.ID,
		ToUser:    req.ToUserID,
		Content:   req.Content,
		Timestamp: time.Now(),
	}

	// Send real-time message with improved format
	wsMessage := Message{
		Type: "new_message",
		Data: map[string]interface{}{
			"message": map[string]interface{}{
				"id":           message.ID,
				"from_user_id": message.FromUser,
				"to_user_id":   message.ToUser,
				"content":      message.Content,
				"timestamp":    message.Timestamp.Format(time.RFC3339),
			},
			"from_user": map[string]interface{}{
				"id":         currentUser.ID,
				"nickname":   currentUser.Nickname,
				"first_name": currentUser.FirstName,
				"last_name":  currentUser.LastName,
				"full_name":  currentUser.FirstName + " " + currentUser.LastName,
			},
		},
	}

	msgBytes, _ := json.Marshal(wsMessage)
	for client := range hub.clients {
		if client.userID == req.ToUserID || client.userID == currentUser.ID {
			select {
			case client.send <- msgBytes:
				log.Printf("Message sent to %s via WebSocket", client.userID)
			default:
				close(client.send)
				delete(hub.clients, client)
			}
		}
	}

	log.Printf("Message sent from %s to %s: %s", currentUser.Nickname, req.ToUserID, req.Content)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(message)
}

func adminStatsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	user, err := getCurrentUser(r)
	if err != nil || !user.IsAdmin {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var totalUsers, totalPosts, totalComments, totalMessages int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&totalUsers)
	db.QueryRow("SELECT COUNT(*) FROM posts").Scan(&totalPosts)
	db.QueryRow("SELECT COUNT(*) FROM comments").Scan(&totalComments)
	db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&totalMessages)

	weekAgo := time.Now().AddDate(0, 0, -7)
	var recentUsers, recentPosts, recentComments, recentMessages int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE created_at > ?", weekAgo).Scan(&recentUsers)
	db.QueryRow("SELECT COUNT(*) FROM posts WHERE created_at > ?", weekAgo).Scan(&recentPosts)
	db.QueryRow("SELECT COUNT(*) FROM comments WHERE created_at > ?", weekAgo).Scan(&recentComments)
	db.QueryRow("SELECT COUNT(*) FROM messages WHERE timestamp > ?", weekAgo).Scan(&recentMessages)

	activeUsers := len(hub.clients)

	stats := map[string]interface{}{
		"total_users":     totalUsers,
		"total_posts":     totalPosts,
		"total_comments":  totalComments,
		"total_messages":  totalMessages,
		"recent_users":    recentUsers,
		"recent_posts":    recentPosts,
		"recent_comments": recentComments,
		"recent_messages": recentMessages,
		"active_users":    activeUsers,
		"categories":      []map[string]interface{}{},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	user, err := getCurrentUser(r)
	if err != nil || !user.IsAdmin {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	rows, err := db.Query("SELECT id, nickname, email, first_name, last_name, age, gender, is_admin, created_at FROM users ORDER BY created_at DESC LIMIT 50")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var users []map[string]interface{}
	for rows.Next() {
		var u User
		err := rows.Scan(&u.ID, &u.Nickname, &u.Email, &u.FirstName, &u.LastName, &u.Age, &u.Gender, &u.IsAdmin, &u.CreatedAt)
		if err != nil {
			continue
		}

		var postsCount, commentsCount, messagesCount int
		db.QueryRow("SELECT COUNT(*) FROM posts WHERE user_id = ?", u.ID).Scan(&postsCount)
		db.QueryRow("SELECT COUNT(*) FROM comments WHERE user_id = ?", u.ID).Scan(&commentsCount)
		db.QueryRow("SELECT COUNT(*) FROM messages WHERE from_user_id = ?", u.ID).Scan(&messagesCount)

		users = append(users, map[string]interface{}{
			"id":             u.ID,
			"nickname":       u.Nickname,
			"email":          u.Email,
			"first_name":     u.FirstName,
			"last_name":      u.LastName,
			"age":            u.Age,
			"gender":         u.Gender,
			"is_admin":       u.IsAdmin,
			"created_at":     u.CreatedAt,
			"posts_count":    postsCount,
			"comments_count": commentsCount,
			"messages_sent":  messagesCount,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

func likesHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	user, err := getCurrentUser(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Extract post ID from URL path
	path := strings.TrimPrefix(r.URL.Path, "/api/likes/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	postID := parts[0]

	switch r.Method {
	case "POST":
		// Like a post
		likeID := uuid.Must(uuid.NewV4()).String()

		// Check if already liked
		var exists bool
		err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM likes WHERE post_id = ? AND user_id = ?)", postID, user.ID).Scan(&exists)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		if exists {
			http.Error(w, "Already liked", http.StatusBadRequest)
			return
		}

		_, err = db.Exec("INSERT INTO likes (id, post_id, user_id) VALUES (?, ?, ?)", likeID, postID, user.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// Get updated like count
		var likeCount int
		db.QueryRow("SELECT COUNT(*) FROM likes WHERE post_id = ?", postID).Scan(&likeCount)

		// Broadcast like update to all connected clients
		wsMessage := Message{
			Type: "new_like",
			Data: map[string]interface{}{
				"post_id":       postID,
				"user_id":       user.ID,
				"user_nickname": user.Nickname,
				"user_name":     user.FirstName + " " + user.LastName,
				"like_count":    likeCount,
			},
		}
		msgBytes, _ := json.Marshal(wsMessage)
		hub.broadcast <- msgBytes

		log.Printf("Post liked by %s: %s", user.Nickname, postID)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":    "Post liked",
			"like_count": likeCount,
		})

	case "DELETE":
		// Unlike a post
		result, err := db.Exec("DELETE FROM likes WHERE post_id = ? AND user_id = ?", postID, user.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			http.Error(w, "Like not found", http.StatusNotFound)
			return
		}

		// Get updated like count
		var likeCount int
		db.QueryRow("SELECT COUNT(*) FROM likes WHERE post_id = ?", postID).Scan(&likeCount)

		// Broadcast unlike update to all connected clients
		wsMessage := Message{
			Type: "remove_like",
			Data: map[string]interface{}{
				"post_id":    postID,
				"user_id":    user.ID,
				"like_count": likeCount,
			},
		}
		msgBytes, _ := json.Marshal(wsMessage)
		hub.broadcast <- msgBytes

		log.Printf("Post unliked by %s: %s", user.Nickname, postID)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":    "Post unliked",
			"like_count": likeCount,
		})

	case "GET":
		// Get list of users who liked the post
		if len(parts) > 1 && parts[1] == "users" {
			rows, err := db.Query(`
				SELECT l.id, l.post_id, l.user_id, u.nickname, u.first_name, u.last_name, l.created_at 
				FROM likes l 
				JOIN users u ON l.user_id = u.id 
				WHERE l.post_id = ? 
				ORDER BY l.created_at DESC`, postID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			defer rows.Close()

			var likes []Like
			for rows.Next() {
				var like Like
				var firstName, lastName string
				err := rows.Scan(&like.ID, &like.PostID, &like.UserID, &like.Username, &firstName, &lastName, &like.CreatedAt)
				if err != nil {
					continue
				}
				like.Name = firstName + " " + lastName
				likes = append(likes, like)
			}

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(likes)
		} else {
			http.Error(w, "Invalid endpoint", http.StatusBadRequest)
		}
	}
}

func exportHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	user, err := getCurrentUser(r)
	if err != nil || !user.IsAdmin {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	dataType := strings.TrimPrefix(r.URL.Path, "/api/admin/export/")

	var rows *sql.Rows
	switch dataType {
	case "users":
		rows, err = db.Query("SELECT id, nickname, email, first_name, last_name, age, gender, is_admin, created_at FROM users")
	case "posts":
		rows, err = db.Query("SELECT id, user_id, title, content, category, author_nickname, author_name, created_at FROM posts")
	case "comments":
		rows, err = db.Query("SELECT id, post_id, user_id, content, author_nickname, author_name, created_at FROM comments")
	case "messages":
		rows, err = db.Query("SELECT id, from_user_id, to_user_id, content, timestamp FROM messages")
	default:
		http.Error(w, "Invalid data type", http.StatusBadRequest)
		return
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	columns, _ := rows.Columns()
	var results []map[string]interface{}

	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}

		rows.Scan(valuePtrs...)

		result := make(map[string]interface{})
		for i, col := range columns {
			result[col] = values[i]
		}
		results = append(results, result)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s-export.json", dataType))
	json.NewEncoder(w).Encode(results)
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)

	user, err := getCurrentUser(r)
	if err != nil {
		log.Printf("WebSocket auth failed: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	log.Printf("WebSocket connection attempt from user: %s", user.Nickname)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}

	client := &Client{
		hub:    hub,
		conn:   conn,
		send:   make(chan []byte, 256),
		userID: user.ID,
	}

	log.Printf("WebSocket client connected: %s", user.Nickname)
	client.hub.register <- client

	go client.writePump()
	go client.readPump()
}

func (h *Hub) run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			log.Printf("User connected via WebSocket (Total: %d)", len(h.clients))

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				log.Printf("User disconnected from WebSocket (Total: %d)", len(h.clients))
			}

		case message := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(h.clients, client)
				}
			}
		}
	}
}

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512
)

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			n := len(c.send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}