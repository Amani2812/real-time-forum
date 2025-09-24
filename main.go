 .
 ddpackage main


import (
"crypto/rand"
"database/sql"
"encoding/hex"
"encoding/json"
"fmt"
"log"
"net/http"
"os"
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

// Sessions map and Session struct for session management
type Session struct {
	ID     string
	UserID string
	Expiry time.Time
}

var sessions = make(map[string]Session)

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

var hub = &Hub{
	clients:    make(map[*Client]bool),
	broadcast:  make(chan []byte),
	register:   make(chan *Client),
	unregister: make(chan *Client),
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
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			from_user_id TEXT NOT NULL,
			to_user_id TEXT NOT NULL,
			content TEXT NOT NULL,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (from_user_id) REFERENCES users (id),
			FOREIGN KEY (to_user_id) REFERENCES users (id)
		)`,
	}

	for _, query := range createTables {
		_, err := db.Exec(query)
		if err != nil {
			log.Fatal(err)
		}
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

func getCurrentUser(r *http.Request) (*User, error) {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return nil, err
	}

	session, exists := sessions[cookie.Value]
	if !exists || session.Expiry.Before(time.Now()) {
		return nil, fmt.Errorf("invalid session")
	}

	var user User
	err = db.QueryRow("SELECT id, nickname, email, first_name, last_name, age, gender, is_admin, created_at FROM users WHERE id = ?", session.UserID).
		Scan(&user.ID, &user.Nickname, &user.Email, &user.FirstName, &user.LastName, &user.Age, &user.Gender, &user.IsAdmin, &user.CreatedAt)
	
	return &user, err
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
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
	sessionID := generateSessionID()
	sessions[sessionID] = Session{
		ID:     sessionID,
		UserID: userID,
		Expiry: time.Now().Add(24 * time.Hour),
	}

	// Set cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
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
	sessionID := generateSessionID()
	sessions[sessionID] = Session{
		ID:     sessionID,
		UserID: user.ID,
		Expiry: time.Now().Add(24 * time.Hour),
	}

	// Set cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
	})
 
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
		delete(sessions, cookie.Value)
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
		rows, err := db.Query("SELECT id, user_id, title, content, category, author_nickname, author_name, created_at FROM posts ORDER BY created_at DESC LIMIT 50")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var posts []Post
		for rows.Next() {
			var post Post
			err := rows.Scan(&post.ID, &post.UserID, &post.Title, &post.Content, &post.Category, &post.AuthorNickname, &post.AuthorName, &post.CreatedAt)
			if err != nil {
				continue
			}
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
		}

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

	var post Post
	err := db.QueryRow("SELECT id, user_id, title, content, category, author_nickname, author_name, created_at FROM posts WHERE id = ?", postID).
		Scan(&post.ID, &post.UserID, &post.Title, &post.Content, &post.Category, &post.AuthorNickname, &post.AuthorName, &post.CreatedAt)
	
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

	rows, err := db.Query("SELECT id, nickname, first_name, last_name FROM users WHERE id != ?", currentUser.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var users []map[string]interface{}
	for rows.Next() {
		var user User
		err := rows.Scan(&user.ID, &user.Nickname, &user.FirstName, &user.LastName)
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
			"user":      user,
			"is_online": isOnline,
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

	// Send real-time message
	wsMessage := Message{
		Type: "new_message",
		Data: map[string]interface{}{
			"message": message,
			"from_user": map[string]string{
				"id":         currentUser.ID,
				"nickname":   currentUser.Nickname,
				"first_name": currentUser.FirstName,
				"last_name":  currentUser.LastName,
			},
		},
	}

	msgBytes, _ := json.Marshal(wsMessage)
	for client := range hub.clients {
		if client.userID == req.ToUserID {
			select {
			case client.send <- msgBytes:
			default:
				close(client.send)
				delete(hub.clients, client)
			}
		}
	}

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
		"total_users":      totalUsers,
		"total_posts":      totalPosts,
		"total_comments":   totalComments,
		"total_messages":   totalMessages,
		"recent_users":     recentUsers,
		"recent_posts":     recentPosts,
		"recent_comments":  recentComments,
		"recent_messages":  recentMessages,
		"active_users":     activeUsers,
		"categories":       []map[string]interface{}{},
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
			"id":            u.ID,
			"nickname":      u.Nickname,
			"email":         u.Email,
			"first_name":    u.FirstName,
			"last_name":     u.LastName,
			"age":           u.Age,
			"gender":        u.Gender,
			"is_admin":      u.IsAdmin,
			"created_at":    u.CreatedAt,
			"posts_count":   postsCount,
			"comments_count": commentsCount,
			"messages_sent": messagesCount,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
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
// Allow cross-origin + credentials
w.Header().Set("Access-Control-Allow-Origin", "*")
w.Header().Set("Access-Control-Allow-Credentials", "true")


// Authenticate user
user, err := getCurrentUser(r)
if err != nil {
log.Printf("WebSocket auth failed: %v", err)
http.Error(w, "Unauthorized", http.StatusUnauthorized)
return
}

// Upgrade HTTP request to WebSocket
log.Printf("WebSocket connection attempt from user: %s", user.Nickname)
conn, err := upgrader.Upgrade(w, r, nil)
if err != nil {
log.Printf("WebSocket upgrade failed: %v", err)
return
}

client := &Client{
hub: hub,
conn: conn,
send: make(chan []byte, 256),
userID: user.ID,
	}

	client.hub.register <- client

go client.writePump()
go client.readPump()
}

func (h *Hub) run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			log.Printf("User %s connected", client.userID)

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				log.Printf("User %s disconnected", client.userID)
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

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			c.conn.WriteMessage(websocket.TextMessage, message)
		}
	}
}

func adminUserDeleteHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "DELETE" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, err := getCurrentUser(r)
	if err != nil || !user.IsAdmin {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	if id == "" {
		http.Error(w, "User ID required", http.StatusBadRequest)
		return
	}

	// Delete related data first to avoid FK issues
	_, _ = db.Exec("DELETE FROM messages WHERE from_user_id = ? OR to_user_id = ?", id, id)
	_, _ = db.Exec("DELETE FROM comments WHERE user_id = ?", id)
	_, _ = db.Exec("DELETE FROM posts WHERE user_id = ?", id)

	_, err = db.Exec("DELETE FROM users WHERE id = ?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "User deleted"})
}

func main() {
	initDB()
	defer db.Close()

	go hub.run()

	// Static home
	http.HandleFunc("/", serveHome)

	// Auth
	http.HandleFunc("/api/auth/register", registerHandler)
	http.HandleFunc("/api/auth/login", loginHandler)
	http.HandleFunc("/api/auth/logout", logoutHandler)
	http.HandleFunc("/api/auth/me", meHandler)

	// Posts and comments
	http.HandleFunc("/api/posts", postsHandler)
	http.HandleFunc("/api/posts/", postDetailHandler)
	http.HandleFunc("/api/comments", commentsHandler)

	// Users
	http.HandleFunc("/api/users/online", onlineUsersHandler)

	// Chat
	http.HandleFunc("/api/chat/send", sendMessageHandler)
	http.HandleFunc("/api/chat/", chatHandler)

	// Admin
	http.HandleFunc("/api/admin/stats", adminStatsHandler)
	http.HandleFunc("/api/admin/users", adminUsersHandler)
	http.HandleFunc("/api/admin/users/", adminUserDeleteHandler)
	http.HandleFunc("/api/admin/export/", exportHandler)

	// WebSocket
	http.HandleFunc("/ws", wsHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Println("Server starting on https://localhost" + addr)
	if err := http.ListenAndServeTLS(addr, "server.crt", "server.key", nil); err != nil {
		log.Fatal(err)
	}
}
