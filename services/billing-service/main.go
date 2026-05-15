package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Invoice struct {
	ID            string    `json:"id"`
	CustomerID    string    `json:"customer_id"`
	InvoiceNumber string    `json:"invoice_number"`
	Amount        float64   `json:"amount"`
	DueDate       time.Time `json:"due_date"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type Plan struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Code            string  `json:"code"`
	DownloadSpeed   int     `json:"download_speed"`
	UploadSpeed     int     `json:"upload_speed"`
	MonthlyPrice    float64 `json:"monthly_price"`
}

type UsageRecord struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customer_id"`
	BytesIn    int64     `json:"bytes_in"`
	BytesOut   int64     `json:"bytes_out"`
	SessionTime int64    `json:"session_time"`
	Timestamp  time.Time `json:"timestamp"`
}

var (
	db    *pgxpool.Pool
	cache *redis.Client
	ctx   = context.Background()
)

func main() {
	port := getEnv("PORT", "8080")
	logLevel := getEnv("LOG_LEVEL", "info")

	log.Printf("Starting Billing Service on port %s", port)

	// Initialize database
	dbURL := getEnv("DATABASE_URL", "postgres://isp_user:isp_secret_pass@localhost:5432/isp_billing?sslmode=disable")
	initDB(dbURL)

	// Initialize Redis
	redisURL := getEnv("REDIS_URL", "redis://:redis_secret_pass@localhost:6379")
	initCache(redisURL)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// Health endpoints
	router.GET("/health", healthHandler)
	router.GET("/ready", readinessHandler)

	// Invoice routes
	router.GET("/api/v1/invoices", listInvoices)
	router.GET("/api/v1/invoices/:id", getInvoice)
	router.POST("/api/v1/invoices", createInvoice)
	router.GET("/api/v1/invoices/customer/:customerID", getCustomerInvoices)

	// Plan routes
	router.GET("/api/v1/plans", listPlans)
	router.GET("/api/v1/plans/:id", getPlan)

	// Usage routes
	router.POST("/api/v1/usage/record", recordUsage)
	router.GET("/api/v1/usage/:customerID", getUsage)

	// Payment routes
	router.POST("/api/v1/payments", processPayment)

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

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "billing"})
}

func readinessHandler(c *gin.Context) {
	if db != nil && db.Ping(ctx) == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
		return
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
}

// Invoice handlers
func listInvoices(c *gin.Context) {
	limit := c.DefaultQuery("limit", "50")
	offset := c.DefaultQuery("offset", "0")

	query := `SELECT id, customer_id, invoice_number, amount, due_date, status, created_at 
			  FROM invoices ORDER BY created_at DESC LIMIT $1 OFFSET $2`

	rows, err := db.Query(ctx, query, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var invoices []Invoice
	for rows.Next() {
		var inv Invoice
		if err := rows.Scan(&inv.ID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Amount, &inv.DueDate, &inv.Status, &inv.CreatedAt); err != nil {
			continue
		}
		invoices = append(invoices, inv)
	}

	c.JSON(http.StatusOK, gin.H{"invoices": invoices})
}

func getInvoice(c *gin.Context) {
	id := c.Param("id")
	
	// Try cache first
	cacheKey := fmt.Sprintf("invoice:%s", id)
	if cache != nil {
		if data, err := cache.Get(ctx, cacheKey).Result(); err == nil {
			var invoice Invoice
			if json.Unmarshal([]byte(data), &invoice) == nil {
				c.JSON(http.StatusOK, invoice)
				return
			}
		}
	}

	query := `SELECT id, customer_id, invoice_number, amount, due_date, status, created_at 
			  FROM invoices WHERE id = $1`
	
	var invoice Invoice
	err := db.QueryRow(ctx, query, id).Scan(
		&invoice.ID, &invoice.CustomerID, &invoice.InvoiceNumber, &invoice.Amount,
		&invoice.DueDate, &invoice.Status, &invoice.CreatedAt,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Invoice not found"})
		return
	}

	// Cache for 5 minutes
	if cache != nil {
		if data, _ := json.Marshal(invoice); err == nil {
			cache.Set(ctx, cacheKey, data, 5*time.Minute)
		}
	}

	c.JSON(http.StatusOK, invoice)
}

func createInvoice(c *gin.Context) {
	var req struct {
		CustomerID string  `json:"customer_id"`
		Amount     float64 `json:"amount"`
		DueDate    string  `json:"due_date"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dueDate, _ := time.Parse("2006-01-02", req.DueDate)
	invoice := Invoice{
		ID:            uuid.New().String(),
		CustomerID:    req.CustomerID,
		InvoiceNumber: fmt.Sprintf("INV-%d", time.Now().Unix()),
		Amount:        req.Amount,
		DueDate:       dueDate,
		Status:        "pending",
		CreatedAt:     time.Now(),
	}

	query := `INSERT INTO invoices (id, customer_id, invoice_number, amount, due_date, status, created_at)
			  VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := db.Exec(ctx, query, invoice.ID, invoice.CustomerID, invoice.InvoiceNumber,
		invoice.Amount, invoice.DueDate, invoice.Status, invoice.CreatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, invoice)
}

func getCustomerInvoices(c *gin.Context) {
	customerID := c.Param("customerID")
	
	query := `SELECT id, customer_id, invoice_number, amount, due_date, status, created_at 
			  FROM invoices WHERE customer_id = $1 ORDER BY created_at DESC`

	rows, err := db.Query(ctx, query, customerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var invoices []Invoice
	for rows.Next() {
		var inv Invoice
		if err := rows.Scan(&inv.ID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Amount, &inv.DueDate, &inv.Status, &inv.CreatedAt); err != nil {
			continue
		}
		invoices = append(invoices, inv)
	}

	c.JSON(http.StatusOK, gin.H{"invoices": invoices})
}

// Plan handlers
func listPlans(c *gin.Context) {
	plans := []Plan{
		{ID: uuid.New().String(), Name: "Bronze 10 Mbps", Code: "BRONZE-10", DownloadSpeed: 10, UploadSpeed: 5, MonthlyPrice: 19.99},
		{ID: uuid.New().String(), Name: "Silver 25 Mbps", Code: "SILVER-25", DownloadSpeed: 25, UploadSpeed: 10, MonthlyPrice: 29.99},
		{ID: uuid.New().String(), Name: "Gold 50 Mbps", Code: "GOLD-50", DownloadSpeed: 50, UploadSpeed: 25, MonthlyPrice: 49.99},
		{ID: uuid.New().String(), Name: "Platinum 100 Mbps", Code: "PLATINUM-100", DownloadSpeed: 100, UploadSpeed: 50, MonthlyPrice: 79.99},
	}
	c.JSON(http.StatusOK, gin.H{"plans": plans})
}

func getPlan(c *gin.Context) {
	code := c.Param("id")
	plans := map[string]Plan{
		"BRONZE-10":     {ID: "1", Name: "Bronze 10 Mbps", Code: "BRONZE-10", DownloadSpeed: 10, UploadSpeed: 5, MonthlyPrice: 19.99},
		"SILVER-25":     {ID: "2", Name: "Silver 25 Mbps", Code: "SILVER-25", DownloadSpeed: 25, UploadSpeed: 10, MonthlyPrice: 29.99},
		"GOLD-50":       {ID: "3", Name: "Gold 50 Mbps", Code: "GOLD-50", DownloadSpeed: 50, UploadSpeed: 25, MonthlyPrice: 49.99},
		"PLATINUM-100":  {ID: "4", Name: "Platinum 100 Mbps", Code: "PLATINUM-100", DownloadSpeed: 100, UploadSpeed: 50, MonthlyPrice: 79.99},
	}

	if plan, ok := plans[code]; ok {
		c.JSON(http.StatusOK, plan)
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "Plan not found"})
}

// Usage handlers
func recordUsage(c *gin.Context) {
	var req UsageRecord
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	req.Timestamp = time.Now()

	// Store in ClickHouse via Kafka (simplified - direct insert for demo)
	query := `INSERT INTO usage_records (id, customer_id, bytes_in, bytes_out, session_time, timestamp)
			  VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := db.Exec(ctx, query, req.ID, req.CustomerID, req.BytesIn, req.BytesOut, req.SessionTime, req.Timestamp)
	if err != nil {
		// Log but don't fail - table might not exist
		log.Printf("Usage record insert (expected to go to ClickHouse): %v", err)
	}

	c.JSON(http.StatusCreated, req)
}

func getUsage(c *gin.Context) {
	customerID := c.Param("customerID")
	
	// Return sample data (in production, query ClickHouse)
	c.JSON(http.StatusOK, gin.H{
		"customer_id": customerID,
		"usage": []map[string]interface{}{
			{"date": "2026-05-01", "bytes_in": 10737418240, "bytes_out": 5368709120},
			{"date": "2026-05-02", "bytes_in": 8589934592, "bytes_out": 4294967296},
		},
	})
}

// Payment handler
func processPayment(c *gin.Context) {
	var req struct {
		InvoiceID   string  `json:"invoice_id"`
		Amount      float64 `json:"amount"`
		PaymentMethod string `json:"payment_method"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Simulate payment processing
	payment := map[string]interface{}{
		"id": uuid.New().String(),
		"invoice_id": req.InvoiceID,
		"amount": req.Amount,
		"status": "completed",
		"timestamp": time.Now(),
	}

	// Update invoice status
	updateQuery := `UPDATE invoices SET status = 'paid' WHERE id = $1`
	db.Exec(ctx, updateQuery, req.InvoiceID)

	// Invalidate cache
	if cache != nil {
		cache.Del(ctx, fmt.Sprintf("invoice:%s", req.InvoiceID))
	}

	c.JSON(http.StatusOK, payment)
}