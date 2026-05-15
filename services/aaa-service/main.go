package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CustomerID   string    `json:"customer_id"`
	TenantID     string    `json:"tenant_id"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Token     string    `json:"token"`
	IPAddress string    `json:"ip_address"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	db    *pgxpool.Pool
	cache *redis.Client
	jwtSecret []byte
	ctx = context.Background()
)

func main() {
	port := getEnv("PORT", "8080")
	jwtSecret = []byte(getEnv("JWT_SECRET", "isp-billing-jwt-secret-key-change-in-production"))

	log.Printf("Starting AAA Service on port %s", port)

	dbURL := getEnv("DATABASE_URL", "postgres://isp_user:isp_secret_pass@localhost:5432/isp_billing?sslmode=disable")
	initDB(dbURL)

	redisURL := getEnv("REDIS_URL", "redis://:redis_secret_pass@localhost:6379")
	initCache(redisURL)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// CORS middleware
	router.Use(corsMiddleware())

	// Health endpoints
	router.GET("/health", healthHandler)
	router.GET("/ready", readinessHandler)

	// Auth routes (public)
	router.POST("/api/v1/auth/login", login)
	router.POST("/api/v1/auth/register", register)
	router.POST("/api/v1/auth/refresh", refreshToken)
	router.POST("/api/v1/auth/logout", logout)

	// User routes (protected)
	users := router.Group("/api/v1/users")
	users.Use(authMiddleware())
	{
		users.GET("", listUsers)
		users.GET("/:id", getUser)
		users.PUT("/:id", updateUser)
		users.DELETE("/:id", deleteUser)
		users.GET("/me", getCurrentUser)
	}

	// Session routes
	router.GET("/api/v1/sessions", authMiddleware(), listSessions)
	router.GET("/api/v1/sessions/:id", authMiddleware(), getSession)

	srv := &http.Server{Addr: ":" + port, Handler: router}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

func initDB(dbURL string) {
	var err error
	db, err = pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Printf("Warning: DB connection failed: %v", err)
		return
	}
	if err := db.Ping(ctx); err != nil {
		log.Printf("Warning: DB ping failed: %v", err)
	} else {
		log.Println("Database connected")
	}
}

func initCache(redisURL string) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("Warning: Redis parse failed: %v", err)
		return
	}
	cache = redis.NewClient(opt)
	if err := cache.Ping(ctx).Err(); err != nil {
		log.Printf("Warning: Redis connection failed: %v", err)
	} else {
		log.Println("Redis connected")
	}
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusOK)
			return
		}
		c.Next()
	}
}

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "aaa"})
}

func readinessHandler(c *gin.Context) {
	if db != nil && db.Ping(ctx) == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
		return
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
}

// Auth middleware
func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || len(authHeader) < 7 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing authorization header"})
			c.Abort()
			return
		}

		tokenString := authHeader[7:] // Remove "Bearer "
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return jwtSecret, nil
		})

		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		claims := token.Claims.(jwt.MapClaims)
		c.Set("user_id", claims["user_id"])
		c.Set("username", claims["username"])
		c.Set("role", claims["role"])

		c.Next()
	}
}

// Auth handlers
func login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	query := `SELECT id, username, email, password_hash, role, customer_id, tenant_id, status 
			  FROM users WHERE username = $1 AND status = 'active'`

	var user User
	err := db.QueryRow(ctx, query, req.Username).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash,
		&user.Role, &user.CustomerID, &user.TenantID, &user.Status,
	)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	// Generate tokens
	accessToken := generateJWT(user, 15*time.Minute)
	refreshToken := generateJWT(user, 24*time.Hour)

	// Store session in Redis
	session := Session{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		Token:     accessToken[:20],
		ExpiresAt: time.Now().Add(24 * time.Hour),
		CreatedAt: time.Now(),
	}
	if cache != nil {
		if data, _ := json.Marshal(session); err == nil {
			cache.Set(ctx, fmt.Sprintf("session:%s", user.ID), data, 24*time.Hour)
		}
	}

	c.JSON(http.StatusOK, TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    900,
		TokenType:    "Bearer",
	})
}

func register(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}

	user := User{
		ID:           uuid.New().String(),
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: string(hash),
		Role:         req.Role,
		TenantID:     "default",
		Status:       "active",
		CreatedAt:    time.Now(),
	}

	query := `INSERT INTO users (id, username, email, password_hash, role, tenant_id, status, created_at)
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err = db.Exec(ctx, query, user.ID, user.Username, user.Email, user.PasswordHash,
		user.Role, user.TenantID, user.Status, user.CreatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"user_id": user.ID, "message": "User created"})
}

func refreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	token, err := jwt.Parse(req.RefreshToken, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	})

	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid refresh token"})
		return
	}

	claims := token.Claims.(jwt.MapClaims)
	userID := claims["user_id"].(string)

	// Get user from DB
	var user User
	err = db.QueryRow(ctx, `SELECT id, username, email, role FROM users WHERE id = $1`, userID).
		Scan(&user.ID, &user.Username, &user.Email, &user.Role)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	accessToken := generateJWT(user, 15*time.Minute)
	c.JSON(http.StatusOK, gin.H{"access_token": accessToken, "expires_in": 900})
}

func logout(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if cache != nil {
		cache.Del(ctx, fmt.Sprintf("session:%s", userID))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Logged out"})
}

// User handlers
func listUsers(c *gin.Context) {
	limit := c.DefaultQuery("limit", "50")
	offset := c.DefaultQuery("offset", "0")

	rows, err := db.Query(ctx, `SELECT id, username, email, role, customer_id, tenant_id, status, created_at 
								 FROM users LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CustomerID, &u.TenantID, &u.Status, &u.CreatedAt); err != nil {
			continue
		}
		users = append(users, u)
	}

	c.JSON(http.StatusOK, gin.H{"users": users})
}

func getUser(c *gin.Context) {
	id := c.Param("id")

	var user User
	err := db.QueryRow(ctx, `SELECT id, username, email, role, customer_id, tenant_id, status, created_at 
							  FROM users WHERE id = $1`, id).
		Scan(&user.ID, &user.Username, &user.Email, &user.Role, &user.CustomerID, &user.TenantID, &user.Status, &user.CreatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, user)
}

func updateUser(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := db.Exec(ctx, `UPDATE users SET email = $1, role = $2 WHERE id = $3`, req.Email, req.Role, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User updated"})
}

func deleteUser(c *gin.Context) {
	id := c.Param("id")

	_, err := db.Exec(ctx, `UPDATE users SET status = 'deleted' WHERE id = $1`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User deleted"})
}

func getCurrentUser(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var user User
	err := db.QueryRow(ctx, `SELECT id, username, email, role, customer_id, tenant_id, status, created_at 
							  FROM users WHERE id = $1`, userID).
		Scan(&user.ID, &user.Username, &user.Email, &user.Role, &user.CustomerID, &user.TenantID, &user.Status, &user.CreatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, user)
}

// Session handlers
func listSessions(c *gin.Context) {
	userID, _ := c.Get("user_id")
	c.JSON(http.StatusOK, gin.H{"sessions": []Session{
		{ID: "1", UserID: userID.(string), Token: "demo", ExpiresAt: time.Now().Add(1 * time.Hour)},
	}})
}

func getSession(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, gin.H{"id": id, "status": "active"})
}

// JWT helpers
func generateJWT(user User, expiration time.Duration) string {
	claims := jwt.MapClaims{
		"user_id":  user.ID,
		"username": user.Username,
		"role":     user.Role,
		"exp":      time.Now().Add(expiration).Unix(),
		"iat":      time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, _ := token.SignedString(jwtSecret)
	return tokenString
}

func generateRandomToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}