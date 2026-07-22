Real-Time Forum
A real-time forum application written in Go using WebSockets and SQLite.

GitHub starsGitHub forksGitHub issuesLast commit

📑 Table of Contents
Description
Key Features
Use Cases
Tech Stack
Quick Start
Key Dependencies
Available Scripts
Project Structure
Development Setup
Contributors
Contributing
📝 Description
real-time-forum is a web application built in Go that provides interactive forum capabilities with real-time updates. It eliminates the need for manual page refreshes when users post or interact within discussions by broadcasting updates over persistent WebSocket connections.

The backend is implemented in Go using net/http for HTTP routing and gorilla/websocket to manage persistent client connections through a centralized Hub architecture. Data persistence is handled via SQLite (forum.db), user authentication leverages bcrypt for credential security, and transport layer security is supported using TLS certificate pairs.

This project serves as a lightweight reference or starter foundation for developers seeking to build real-time multi-user discussion platforms or chat applications using Go.

✨ Key Features
⚡ Real-Time WebSocket Communication — Manages active client connections using gorilla/websocket and a Hub architecture for broadcasting messages.
🗄️ SQLite Database Persistence — Persists forum data locally using the mattn/go-sqlite3 driver and a forum.db database file.
🔒 Bcrypt Password Hashing — Hashes user credentials using golang.org/x/crypto/bcrypt before database storage.
🔑 TLS Transport Encryption — Supports HTTPS and WSS connections configured via server.crt and server.key files.
🆔 UUID Generation — Generates unique entity and session identifiers using the gofrs/uuid package.
🎯 Use Cases
Hosting a lightweight self-contained web forum with real-time message broadcasting.
Building a starter implementation for WebSocket connection hub management in Go.
Studying user authentication and database persistence patterns in Go web services.
🛠️ Tech Stack
Go

⚡ Quick Start

# 1. Clone the repository
git clone https://github.com/Amani2812/real-time-forum.git

# Run the project
go run .
📦 Key Dependencies
github.com/gofrs/uuid: v4.4.0+incompatible
github.com/gorilla/websocket: v1.5.3
github.com/mattn/go-sqlite3: v1.14.32
golang.org/x/crypto: v0.42.0
🚀 Available Scripts
run — go run .
build — go build
test — go test ./...
📁 Project Structure
.
├── forum.db
├── go.mod
├── go.sum
├── index.html
├── inspector-image-1
│   ├── image.jpeg
│   ├── image.py
│   └── requirements_steganography.txt
├── main.go
├── server.crt
└── server.key
🛠️ Development Setup
Go
Install Go (v1.21+ recommended)
go mod download && go run .
👥 Contributors
Thanks to everyone who has contributed to this project:

Amani2812

See the full list of contributors →

👥 Contributing
Contributions are welcome! Here's the standard flow:

Fork the repository
Clone your fork: git clone https://github.com/Amani2812/real-time-forum.git
Branch: git checkout -b feature/your-feature
Commit: git commit -m 'feat: add some feature'
Push: git push origin feature/your-feature
Open a pull request
Please follow the existing code style and include tests for new behavior where applicable.
