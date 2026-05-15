package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

var (
	db    *pgxpool.Pool
	cache *redis.Client
)

func main() {
	// Configuration
	port := getEnv("PORT", "8080")
	logLevel := getEnv("LOG_LEVEL", "info")

	log.Printf("Starting API Gateway on port %s (log level: %s)", port, logLevel)

	// Initialize database connection
	dbURL := getEnv("DATABASE_URL", "postgres://isp_user:isp_secret_pass@localhost:5432/isp_billing?sslmode=disable")
	initDB(dbURL)

	// Initialize Redis cache
	redisURL := getEnv("REDIS_URL", "redis://:redis_secret_pass@localhost:6379")
	initCache(redisURL)

	// Setup Gin router
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// Health endpoints
	router.GET("/health", healthHandler)
	router.GET("/health/live", livenessHandler)
	router.GET("/health/ready", readinessHandler)

	// API routes
	api := router.Group("/api/v1")
	{
		// Customer routes (proxy to CRM)
		customers := api.Group("/customers")
		{
			customers.GET("", proxyToService("SERVICES_CRM", "/api/v1/customers"))
			customers.GET("/:id", proxyToService("SERVICES_CRM", "/api/v1/customers/:id"))
			customers.POST("", proxyToService("SERVICES_CRM", "/api/v1/customers"))
			customers.PUT("/:id", proxyToService("SERVICES_CRM", "/api/v1/customers/:id"))
			customers.DELETE("/:id", proxyToService("SERVICES_CRM", "/api/v1/customers/:id"))
		}

		// Billing routes (proxy to billing service)
		billing := api.Group("/billing")
		{
			billing.GET("/invoices", proxyToService("SERVICES_BILLING", "/api/v1/invoices"))
			billing.GET("/invoices/:id", proxyToService("SERVICES_BILLING", "/api/v1/invoices/:id"))
			billing.POST("/invoices", proxyToService("SERVICES_BILLING", "/api/v1/invoices"))
			billing.POST("/payments", proxyToService("SERVICES_BILLING", "/api/v1/payments"))
			billing.GET("/plans", proxyToService("SERVICES_BILLING", "/api/v1/plans"))
			billing.POST("/usage/record", proxyToService("SERVICES_BILLING", "/api/v1/usage/record"))
		}

		// AAA routes (proxy to AAA service)
		aaa := api.Group("/aaa")
		{
			aaa.GET("/sessions", proxyToService("SERVICES_AAA", "/api/v1/sessions"))
			aaa.POST("/auth/login", proxyToService("SERVICES_AAA", "/api/v1/auth/login"))
			aaa.POST("/auth/logout", proxyToService("SERVICES_AAA", "/api/v1/auth/logout"))
		}

		// Network automation routes
		network := api.Group("/network")
		{
			network.GET("/devices", proxyToService("SERVICES_NETWORK", "/api/v1/devices"))
			network.GET("/devices/:id", proxyToService("SERVICES_NETWORK", "/api/v1/devices/:id"))
			network.POST("/provision", proxyToService("SERVICES_NETWORK", "/api/v1/provision"))
			network.POST("/deprovision", proxyToService("SERVICES_NETWORK", "/api/v1/deprovision"))
		}

		// Tickets (CRM)
		tickets := api.Group("/tickets")
		{
			tickets.GET("", proxyToService("SERVICES_CRM", "/api/v1/tickets"))
			tickets.GET("/:id", proxyToService("SERVICES_CRM", "/api/v1/tickets/:id"))
			tickets.POST("", proxyToService("SERVICES_CRM", "/api/v1/tickets"))
			tickets.PUT("/:id", proxyToService("SERVICES_CRM", "/api/v1/tickets/:id"))
		}
	}

	// Metrics endpoint
	router.GET("/metrics", metricsHandler)

	// Create HTTP server
	srv := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	// Start server in goroutine
	go func() {
		log.Printf("API Gateway listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}

func initDB(dbURL string) {
	var err error
	db, err = pgxpool.New(context.Background(), dbURL)
	if err != nil {
		log.Printf("Warning: Failed to connect to database: %v", err)
		return
	}

	if err := db.Ping(context.Background()); err != nil {
		log.Printf("Warning: Database ping failed: %v", err)
	} else {
		log.Println("Database connected successfully")
	}
}

func initCache(redisURL string) {
	// Parse Redis URL
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("Warning: Failed to parse Redis URL: %v", err)
		return
	}

	cache = redis.NewClient(opt)

	if err := cache.Ping(context.Background()).Err(); err != nil {
		log.Printf("Warning: Redis connection failed: %v", err)
	} else {
		log.Println("Redis cache connected successfully")
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "healthy",
		"service":   "api-gateway",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func livenessHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "alive"})
}

func readinessHandler(c *gin.Context) {
	// Check dependencies
	if db != nil {
		if err := db.Ping(context.Background()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready", "reason": "database unavailable"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "ready"})
}

func metricsHandler(c *gin.Context) {
	// Simple metrics endpoint
	c.JSON(http.StatusOK, gin.H{
		"uptime":      time.Since(time.Now().Add(-time.Hour)).Seconds(),
		"memory_usage": "N/A",
	})
}

func proxyToService(envVar, path string) gin.HandlerFunc {
	return func(c *gin.Context) {
		serviceURL := os.Getenv(envVar)
		if serviceURL == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Service not configured"})
			return
		}

		targetURL := serviceURL + path
		c.JSON(http.StatusOK, gin.H{
			"message":    "Proxy to " + envVar,
			"target":     targetURL,
			"path":       c.Request.URL.Path,
			"method":     c.Request.Method,
			"note":       "Service proxy - implement actual HTTP forwarding",
		})
	}
}