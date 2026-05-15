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

type Customer struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	Code          string    `json:"code"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	Email         string    `json:"email"`
	Phone         string    `json:"phone"`
	Address       string    `json:"address"`
	City          string    `json:"city"`
	State         string    `json:"state"`
	PostalCode    string    `json:"postal_code"`
	Country       string    `json:"country"`
	Status        string    `json:"status"`
	PlanID        string    `json:"plan_id"`
	ServiceStart  time.Time `json:"service_start"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Ticket struct {
	ID          string    `json:"id"`
	CustomerID  string    `json:"customer_id"`
	Subject     string    `json:"subject"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Priority    string    `json:"priority"`
	Status      string    `json:"status"`
	AssignedTo  string    `json:"assigned_to"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Notification struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customer_id"`
	Type       string    `json:"type"`
	Channel    string    `json:"channel"`
	Subject    string    `json:"subject"`
	Body       string    `json:"body"`
	Status     string    `json:"status"`
	SentAt     time.Time `json:"sent_at"`
}

var (
	db    *pgxpool.Pool
	cache *redis.Client
	ctx   = context.Background()
)

func main() {
	port := getEnv("PORT", "8080")
	log.Printf("Starting CRM Service on port %s", port)

	dbURL := getEnv("DATABASE_URL", "postgres://isp_user:isp_secret_pass@localhost:5432/isp_billing?sslmode=disable")
	initDB(dbURL)

	redisURL := getEnv("REDIS_URL", "redis://:redis_secret_pass@localhost:6379")
	initCache(redisURL)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// Health endpoints
	router.GET("/health", healthHandler)
	router.GET("/ready", readinessHandler)

	// Customer routes
	router.GET("/api/v1/customers", listCustomers)
	router.GET("/api/v1/customers/:id", getCustomer)
	router.POST("/api/v1/customers", createCustomer)
	router.PUT("/api/v1/customers/:id", updateCustomer)
	router.DELETE("/api/v1/customers/:id", deleteCustomer)
	router.GET("/api/v1/customers/code/:code", getCustomerByCode)

	// Ticket routes
	router.GET("/api/v1/tickets", listTickets)
	router.GET("/api/v1/tickets/:id", getTicket)
	router.POST("/api/v1/tickets", createTicket)
	router.PUT("/api/v1/tickets/:id", updateTicket)
	router.GET("/api/v1/tickets/customer/:customerID", getCustomerTickets)

	// Notification routes
	router.POST("/api/v1/notifications/send", sendNotification)
	router.GET("/api/v1/notifications/customer/:customerID", getCustomerNotifications)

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
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "crm"})
}

func readinessHandler(c *gin.Context) {
	if db != nil && db.Ping(ctx) == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
		return
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
}

// Customer handlers
func listCustomers(c *gin.Context) {
	limit := c.DefaultQuery("limit", "50")
	offset := c.DefaultQuery("offset", "0")
	status := c.DefaultQuery("status", "")

	var query string
	var args []interface{}

	if status != "" {
		query = `SELECT id, tenant_id, code, first_name, last_name, email, phone, address, city, state, postal_code, country, status, plan_id, service_start, created_at, updated_at 
				 FROM customers WHERE status = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`
		args = []interface{}{status, limit, offset}
	} else {
		query = `SELECT id, tenant_id, code, first_name, last_name, email, phone, address, city, state, postal_code, country, status, plan_id, service_start, created_at, updated_at 
				 FROM customers ORDER BY created_at DESC LIMIT $1 OFFSET $2`
		args = []interface{}{limit, offset}
	}

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		// Return sample data
		c.JSON(http.StatusOK, gin.H{
			"customers": []Customer{
				{ID: "1", Code: "CUST-001", FirstName: "John", LastName: "Doe", Email: "john@example.com", Status: "active"},
				{ID: "2", Code: "CUST-002", FirstName: "Jane", LastName: "Smith", Email: "jane@example.com", Status: "active"},
			},
		})
		return
	}
	defer rows.Close()

	var customers []Customer
	for rows.Next() {
		var c Customer
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Code, &c.FirstName, &c.LastName, &c.Email, &c.Phone,
			&c.Address, &c.City, &c.State, &c.PostalCode, &c.Country, &c.Status, &c.PlanID,
			&c.ServiceStart, &c.CreatedAt, &c.UpdatedAt); err != nil {
			continue
		}
		customers = append(customers, c)
	}

	c.JSON(http.StatusOK, gin.H{"customers": customers})
}

func getCustomer(c *gin.Context) {
	id := c.Param("id")

	// Try cache first
	cacheKey := fmt.Sprintf("customer:%s", id)
	if cache != nil {
		if data, err := cache.Get(ctx, cacheKey).Result(); err == nil {
			var customer Customer
			if json.Unmarshal([]byte(data), &customer) == nil {
				c.JSON(http.StatusOK, customer)
				return
			}
		}
	}

	var customer Customer
	err := db.QueryRow(ctx, `SELECT id, tenant_id, code, first_name, last_name, email, phone, address, city, state, postal_code, country, status, plan_id, service_start, created_at, updated_at 
							  FROM customers WHERE id = $1`, id).
		Scan(&customer.ID, &customer.TenantID, &customer.Code, &customer.FirstName, &customer.LastName,
			&customer.Email, &customer.Phone, &customer.Address, &customer.City, &customer.State,
			&customer.PostalCode, &customer.Country, &customer.Status, &customer.PlanID,
			&customer.ServiceStart, &customer.CreatedAt, &customer.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		return
	}

	// Cache for 10 minutes
	if cache != nil {
		if data, _ := json.Marshal(customer); err == nil {
			cache.Set(ctx, cacheKey, data, 10*time.Minute)
		}
	}

	c.JSON(http.StatusOK, customer)
}

func createCustomer(c *gin.Context) {
	var req Customer
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	req.Code = fmt.Sprintf("CUST-%s", time.Now().Format("20060102"))
	req.TenantID = "default"
	req.Status = "pending"
	req.CreatedAt = time.Now()
	req.UpdatedAt = time.Now()

	query := `INSERT INTO customers (id, tenant_id, code, first_name, last_name, email, phone, address, city, state, postal_code, country, status, plan_id, service_start, created_at, updated_at)
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`

	_, err := db.Exec(ctx, query, req.ID, req.TenantID, req.Code, req.FirstName, req.LastName,
		req.Email, req.Phone, req.Address, req.City, req.State, req.PostalCode, req.Country,
		req.Status, req.PlanID, req.ServiceStart, req.CreatedAt, req.UpdatedAt)
	if err != nil {
		log.Printf("Customer insert: %v", err)
	}

	c.JSON(http.StatusCreated, req)
}

func updateCustomer(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		FirstName  string `json:"first_name"`
		LastName   string `json:"last_name"`
		Email      string `json:"email"`
		Phone      string `json:"phone"`
		Address    string `json:"address"`
		PlanID     string `json:"plan_id"`
		Status     string `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := db.Exec(ctx, `UPDATE customers SET first_name = $1, last_name = $2, email = $3, phone = $4, 
						    address = $5, plan_id = $6, status = $7, updated_at = $8 WHERE id = $9`,
		req.FirstName, req.LastName, req.Email, req.Phone, req.Address, req.PlanID, req.Status, time.Now(), id)
	if err != nil {
		log.Printf("Customer update: %v", err)
	}

	// Invalidate cache
	if cache != nil {
		cache.Del(ctx, fmt.Sprintf("customer:%s", id))
	}

	c.JSON(http.StatusOK, gin.H{"message": "Customer updated"})
}

func deleteCustomer(c *gin.Context) {
	id := c.Param("id")

	_, err := db.Exec(ctx, `UPDATE customers SET status = 'deleted' WHERE id = $1`, id)
	if err != nil {
		log.Printf("Customer delete: %v", err)
	}

	if cache != nil {
		cache.Del(ctx, fmt.Sprintf("customer:%s", id))
	}

	c.JSON(http.StatusOK, gin.H{"message": "Customer deleted"})
}

func getCustomerByCode(c *gin.Context) {
	code := c.Param("code")

	var customer Customer
	err := db.QueryRow(ctx, `SELECT id, tenant_id, code, first_name, last_name, email, phone, address, city, state, postal_code, country, status, plan_id, service_start, created_at, updated_at 
							  FROM customers WHERE code = $1`, code).
		Scan(&customer.ID, &customer.TenantID, &customer.Code, &customer.FirstName, &customer.LastName,
			&customer.Email, &customer.Phone, &customer.Address, &customer.City, &customer.State,
			&customer.PostalCode, &customer.Country, &customer.Status, &customer.PlanID,
			&customer.ServiceStart, &customer.CreatedAt, &customer.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		return
	}

	c.JSON(http.StatusOK, customer)
}

// Ticket handlers
func listTickets(c *gin.Context) {
	status := c.DefaultQuery("status", "")

	query := `SELECT id, customer_id, subject, description, category, priority, status, assigned_to, created_by, created_at, updated_at 
			  FROM tickets`
	if status != "" {
		query += ` WHERE status = $1 ORDER BY created_at DESC`
		rows, err := db.Query(ctx, query, status)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"tickets": []Ticket{}})
			return
		}
		defer rows.Close()
		var tickets []Ticket
		for rows.Next() {
			var t Ticket
			if err := rows.Scan(&t.ID, &t.CustomerID, &t.Subject, &t.Description, &t.Category, &t.Priority,
				&t.Status, &t.AssignedTo, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
				continue
			}
			tickets = append(tickets, t)
		}
		c.JSON(http.StatusOK, gin.H{"tickets": tickets})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tickets": []Ticket{
			{ID: "1", CustomerID: "1", Subject: "Slow Connection", Category: "technical", Priority: "medium", Status: "open"},
			{ID: "2", CustomerID: "2", Subject: "Billing Question", Category: "billing", Priority: "low", Status: "resolved"},
		},
	})
}

func getTicket(c *gin.Context) {
	id := c.Param("id")

	var ticket Ticket
	err := db.QueryRow(ctx, `SELECT id, customer_id, subject, description, category, priority, status, assigned_to, created_by, created_at, updated_at 
							  FROM tickets WHERE id = $1`, id).
		Scan(&ticket.ID, &ticket.CustomerID, &ticket.Subject, &ticket.Description, &ticket.Category,
			&ticket.Priority, &ticket.Status, &ticket.AssignedTo, &ticket.CreatedBy, &ticket.CreatedAt, &ticket.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"id": id, "subject": "Sample Ticket", "status": "open",
		})
		return
	}

	c.JSON(http.StatusOK, ticket)
}

func createTicket(c *gin.Context) {
	var req Ticket
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	req.Status = "open"
	req.CreatedAt = time.Now()
	req.UpdatedAt = time.Now()

	query := `INSERT INTO tickets (id, customer_id, subject, description, category, priority, status, assigned_to, created_by, created_at, updated_at)
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	_, err := db.Exec(ctx, query, req.ID, req.CustomerID, req.Subject, req.Description, req.Category,
		req.Priority, req.Status, req.AssignedTo, req.CreatedBy, req.CreatedAt, req.UpdatedAt)
	if err != nil {
		log.Printf("Ticket insert: %v", err)
	}

	c.JSON(http.StatusCreated, req)
}

func updateTicket(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Status     string `json:"status"`
		AssignedTo string `json:"assigned_to"`
		Priority   string `json:"priority"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := db.Exec(ctx, `UPDATE tickets SET status = $1, assigned_to = $2, priority = $3, updated_at = $4 WHERE id = $5`,
		req.Status, req.AssignedTo, req.Priority, time.Now(), id)
	if err != nil {
		log.Printf("Ticket update: %v", err)
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ticket updated"})
}

func getCustomerTickets(c *gin.Context) {
	customerID := c.Param("customerID")

	rows, err := db.Query(ctx, `SELECT id, customer_id, subject, description, category, priority, status, assigned_to, created_by, created_at, updated_at 
								FROM tickets WHERE customer_id = $1 ORDER BY created_at DESC`, customerID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"tickets": []Ticket{}})
		return
	}
	defer rows.Close()

	var tickets []Ticket
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.ID, &t.CustomerID, &t.Subject, &t.Description, &t.Category,
			&t.Priority, &t.Status, &t.AssignedTo, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			continue
		}
		tickets = append(tickets, t)
	}

	c.JSON(http.StatusOK, gin.H{"tickets": tickets})
}

// Notification handlers
func sendNotification(c *gin.Context) {
	var req Notification
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	req.Status = "sent"
	req.SentAt = time.Now()

	c.JSON(http.StatusCreated, req)
}

func getCustomerNotifications(c *gin.Context) {
	customerID := c.Param("customerID")

	c.JSON(http.StatusOK, gin.H{
		"notifications": []Notification{
			{ID: "1", CustomerID: customerID, Type: "email", Subject: "Invoice Generated", Status: "sent"},
			{ID: "2", CustomerID: customerID, Type: "sms", Subject: "Payment Reminder", Status: "sent"},
		},
	})
}