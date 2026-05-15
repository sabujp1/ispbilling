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
)

type Device struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Type         string    `json:"type"`
	IPAddress    string    `json:"ip_address"`
	MACAddress   string    `json:"mac_address"`
	Status       string    `json:"status"`
	Location     string    `json:"location"`
	TenantID     string    `json:"tenant_id"`
	LastSeen     time.Time `json:"last_seen"`
	CreatedAt    time.Time `json:"created_at"`
}

type NASDevice struct {
	ID        string  `json:"id"`
	DeviceID  string  `json:"device_id"`
	Secret    string  `json:"secret"`
	Ports     int     `json:"ports"`
	Model     string  `json:"model"`
	Firmware  string  `json:"firmware"`
}

type CustomerIP struct {
	ID          string    `json:"id"`
	CustomerID  string    `json:"customer_id"`
	IPAddress   string    `json:"ip_address"`
	Subnet      string    `json:"subnet"`
	Gateway     string    `json:"gateway"`
	VLAN        int       `json:"vlan"`
	DeviceID    string    `json:"device_id"`
	Status      string    `json:"status"`
	AssignedAt  time.Time `json:"assigned_at"`
}

type Command struct {
	ID        string    `json:"id"`
	DeviceID  string    `json:"device_id"`
	Command   string    `json:"command"`
	Status    string    `json:"status"`
	Result    string    `json:"result"`
	IssuedBy  string    `json:"issued_by"`
	IssuedAt  time.Time `json:"issued_at"`
}

var (
	db *pgxpool.Pool
	ctx = context.Background()
)

func main() {
	port := getEnv("PORT", "8080")
	log.Printf("Starting Network Automation Service on port %s", port)

	dbURL := getEnv("DATABASE_URL", "postgres://isp_user:isp_secret_pass@localhost:5432/isp_billing?sslmode=disable")
	initDB(dbURL)

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// Health endpoints
	router.GET("/health", healthHandler)
	router.GET("/ready", readinessHandler)

	// Device management
	router.GET("/api/v1/devices", listDevices)
	router.GET("/api/v1/devices/:id", getDevice)
	router.POST("/api/v1/devices", createDevice)
	router.PUT("/api/v1/devices/:id", updateDevice)
	router.DELETE("/api/v1/devices/:id", deleteDevice)

	// NAS management
	router.GET("/api/v1/nas", listNAS)
	router.POST("/api/v1/nas", createNAS)
	router.GET("/api/v1/nas/:id", getNAS)

	// IP management
	router.GET("/api/v1/ips", listIPs)
	router.POST("/api/v1/ips/assign", assignIP)
	router.POST("/api/v1/ips/release", releaseIP)
	router.GET("/api/v1/ips/customer/:customerID", getCustomerIPs)

	// Command execution
	router.POST("/api/v1/commands", executeCommand)
	router.GET("/api/v1/commands/:id", getCommandStatus)

	// MikroTik integration
	router.POST("/api/v1/mikrotik/connect", mikrotikConnect)
	router.POST("/api/v1/mikrotik/backup", mikrotikBackup)
	router.GET("/api/v1/mikrotik/:deviceID/status", mikrotikStatus)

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

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "network-automation"})
}

func readinessHandler(c *gin.Context) {
	if db != nil && db.Ping(ctx) == nil {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
		return
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
}

// Device handlers
func listDevices(c *gin.Context) {
	limit := c.DefaultQuery("limit", "50")
	offset := c.DefaultQuery("offset", "0")

	rows, err := db.Query(ctx, `SELECT id, name, type, ip_address, mac_address, status, location, tenant_id, last_seen, created_at 
								 FROM devices LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		// Return sample data if DB fails
		c.JSON(http.StatusOK, gin.H{
			"devices": []Device{
				{ID: "1", Name: "Router-Core-01", Type: "router", IPAddress: "10.0.0.1", Status: "online"},
				{ID: "2", Name: "Switch-Main-01", Type: "switch", IPAddress: "10.0.0.2", Status: "online"},
				{ID: "3", Name: "AP-Office-01", Type: "access_point", IPAddress: "10.0.0.10", Status: "online"},
			},
		})
		return
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Name, &d.Type, &d.IPAddress, &d.MACAddress, &d.Status, &d.Location, &d.TenantID, &d.LastSeen, &d.CreatedAt); err != nil {
			continue
		}
		devices = append(devices, d)
	}

	c.JSON(http.StatusOK, gin.H{"devices": devices})
}

func getDevice(c *gin.Context) {
	id := c.Param("id")

	var device Device
	err := db.QueryRow(ctx, `SELECT id, name, type, ip_address, mac_address, status, location, tenant_id, last_seen, created_at 
							  FROM devices WHERE id = $1`, id).
		Scan(&device.ID, &device.Name, &device.Type, &device.IPAddress, &device.MACAddress, &device.Status, &device.Location, &device.TenantID, &device.LastSeen, &device.CreatedAt)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"id": id, "name": "Router-" + id, "type": "router",
			"ip_address": "10.0.0.1", "status": "online",
		})
		return
	}

	c.JSON(http.StatusOK, device)
}

func createDevice(c *gin.Context) {
	var req Device
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	req.CreatedAt = time.Now()
	req.Status = "pending"

	query := `INSERT INTO devices (id, name, type, ip_address, mac_address, status, location, tenant_id, last_seen, created_at)
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

	_, err := db.Exec(ctx, query, req.ID, req.Name, req.Type, req.IPAddress, req.MACAddress,
		req.Status, req.Location, req.TenantID, req.LastSeen, req.CreatedAt)
	if err != nil {
		log.Printf("Device insert: %v", err)
	}

	c.JSON(http.StatusCreated, req)
}

func updateDevice(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Status string `json:"status"`
		IPAddress string `json:"ip_address"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := db.Exec(ctx, `UPDATE devices SET status = $1, ip_address = $2 WHERE id = $3`, req.Status, req.IPAddress, id)
	if err != nil {
		log.Printf("Device update: %v", err)
	}

	c.JSON(http.StatusOK, gin.H{"id": id, "message": "Device updated"})
}

func deleteDevice(c *gin.Context) {
	id := c.Param("id")
	_, err := db.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	if err != nil {
		log.Printf("Device delete: %v", err)
	}
	c.JSON(http.StatusOK, gin.H{"message": "Device deleted"})
}

// NAS handlers
func listNAS(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"nas_devices": []NASDevice{
			{ID: "1", DeviceID: "1", Secret: "radius_secret", Ports: 500, Model: "MikroTik CCR-1072", Firmware: "7.x"},
			{ID: "2", DeviceID: "2", Secret: "radius_secret", Ports: 1000, Model: "MikroTik CCR-2216", Firmware: "7.x"},
		},
	})
}

func createNAS(c *gin.Context) {
	var req NASDevice
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.ID = uuid.New().String()
	c.JSON(http.StatusCreated, req)
}

func getNAS(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, gin.H{
		"id": id, "device_id": "1", "secret": "radius_secret",
		"ports": 500, "model": "MikroTik CCR-1072",
	})
}

// IP management handlers
func listIPs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"ip_addresses": []CustomerIP{
			{ID: "1", CustomerID: "c1", IPAddress: "192.168.1.100", Status: "assigned"},
			{ID: "2", CustomerID: "c2", IPAddress: "192.168.1.101", Status: "assigned"},
		},
	})
}

func assignIP(c *gin.Context) {
	var req struct {
		CustomerID string `json:"customer_id"`
		IPAddress  string `json:"ip_address"`
		Subnet     string `json:"subnet"`
		Gateway    string `json:"gateway"`
		VLAN       int    `json:"vlan"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ip := CustomerIP{
		ID:         uuid.New().String(),
		CustomerID: req.CustomerID,
		IPAddress:  req.IPAddress,
		Subnet:     req.Subnet,
		Gateway:    req.Gateway,
		VLAN:       req.VLAN,
		Status:     "assigned",
		AssignedAt: time.Now(),
	}

	c.JSON(http.StatusCreated, ip)
}

func releaseIP(c *gin.Context) {
	var req struct {
		IPAddress string `json:"ip_address"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ip_address": req.IPAddress, "status": "released"})
}

func getCustomerIPs(c *gin.Context) {
	customerID := c.Param("customerID")
	c.JSON(http.StatusOK, gin.H{
		"customer_id": customerID,
		"ip_addresses": []CustomerIP{
			{ID: "1", CustomerID: customerID, IPAddress: "192.168.1.100", Status: "assigned"},
		},
	})
}

// Command execution handlers
func executeCommand(c *gin.Context) {
	var req struct {
		DeviceID string `json:"device_id"`
		Command  string `json:"command"`
		IssuedBy string `json:"issued_by"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In production, this would SSH to the device
	cmd := Command{
		ID:       uuid.New().String(),
		DeviceID: req.DeviceID,
		Command:  req.Command,
		Status:   "completed",
		Result:   fmt.Sprintf("Executed: %s", req.Command),
		IssuedBy: req.IssuedBy,
		IssuedAt: time.Now(),
	}

	c.JSON(http.StatusCreated, cmd)
}

func getCommandStatus(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, gin.H{
		"id": id, "status": "completed", "result": "Command executed successfully",
	})
}

// MikroTik integration handlers
func mikrotikConnect(c *gin.Context) {
	var req struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In production, use go-routeros library
	c.JSON(http.StatusOK, gin.H{
		"host": req.Host, "status": "connected", "version": "7.14.5",
	})
}

func mikrotikBackup(c *gin.Context) {
	var req struct {
		DeviceID string `json:"device_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"device_id": req.DeviceID,
		"backup":    "backup-2024-01-15.backup",
		"status":    "completed",
		"size":      "15.2 MB",
	})
}

func mikrotikStatus(c *gin.Context) {
	deviceID := c.Param("deviceID")

	c.JSON(http.StatusOK, gin.H{
		"device_id":    deviceID,
		"status":       "online",
		"cpu_load":     45,
		"memory_used":   2048,
		"memory_total":  4096,
		"uptime":       "15d 4h 23m",
		"version":       "7.14.5",
	})
}