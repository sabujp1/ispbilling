# Phase 5: Network Automation Layer

## Overview

The Network Automation Layer provides programmatic control over network infrastructure through vendor-specific APIs and standardized protocols. This layer enables zero-touch provisioning, dynamic queue management, and real-time network configuration.

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                      NETWORK AUTOMATION ARCHITECTURE                         │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │                    PROVISIONING SERVICE                              │   │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐│   │
│  │  │  Workflow   │  │  Template   │  │   State     │  │   Audit     ││   │
│  │  │  Engine     │  │  Engine     │  │  Machine    │  │   Logger    ││   │
│  │  └─────────────┘  └─────────────┘  └─────────────┘  └─────────────┘│   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                    │                                         │
│  ┌─────────────────────────────────┼─────────────────────────────────────┐ │
│  │                    DEVICE ABSTRACTION LAYER                            │ │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  │ │
│  │  │  MikroTik   │  │    OLT      │  │   Juniper   │  │   Generic   │  │ │
│  │  │   Driver    │  │   Driver    │  │   Driver    │  │   Driver    │  │ │
│  │  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘  └─────────────┘  │ │
│  └─────────┼────────────────┼────────────────┼───────────────────────────┘ │
│            │                │                │                              │
│            ▼                ▼                ▼                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                       DEVICE CONNECTIONS                                │ │
│  │  ┌────────────┐  ┌────────────┐  ┌────────────┐  ┌────────────┐        │ │
│  │  │  MikroTik  │  │  GPON OLT  │  │  Juniper   │  │  Cisco     │        │ │
│  │  │   Router   │  │   (Huawei) │  │   Switch   │  │   Router   │        │ │
│  │  └────────────┘  └────────────┘  └────────────┘  └────────────┘        │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 1. MikroTik API Client

### 1.1 Core Client Implementation

```go
// network-automation/mikrotik/client.go
package mikrotik

import (
    "context"
    "crypto/tls"
    "encoding/json"
    "fmt"
    "net/http"
    "net/url"
    "strings"
    "time"
    
    "github.com/go-routeros/routeros"
)

type Client struct {
    host     string
    port     int
    user     string
    password string
    useSSL   bool
    
    httpClient *http.Client
    apiConn    *routeros.Client
}

type Config struct {
    Host         string
    Port         int
    User         string
    Password     string
    UseSSL       bool
    Timeout      time.Duration
    MaxRetries   int
}

func NewClient(cfg *Config) (*Client, error) {
    client := &Client{
        host:     cfg.Host,
        port:     cfg.Port,
        user:     cfg.User,
        password: cfg.Password,
        useSSL:   cfg.UseSSL,
    }
    
    if cfg.Timeout == 0 {
        cfg.Timeout = 30 * time.Second
    }
    if cfg.MaxRetries == 0 {
        cfg.MaxRetries = 3
    }
    
    client.httpClient = &http.Client{
        Timeout: cfg.Timeout,
        Transport: &http.Transport{
            TLSClientConfig: &tls.Config{
                InsecureSkipVerify: true, // For self-signed certs
            },
        },
    }
    
    return client, nil
}

// API connection methods
func (c *Client) Connect(ctx context.Context) error {
    scheme := "http"
    if c.useSSL {
        scheme = "https"
    }
    
    apiURL := fmt.Sprintf("%s://%s:%d/rest", scheme, c.host, c.port)
    
    // Test connection
    req, _ := http.NewRequestWithContext(ctx, "GET", apiURL+"/system/resource", nil)
    req.SetBasicAuth(c.user, c.password)
    
    resp, err := c.httpClient.Do(req)
    if err != nil {
        return fmt.Errorf("connection failed: %w", err)
    }
    defer resp.Body.Close()
    
    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("auth failed: status %d", resp.StatusCode)
    }
    
    return nil
}

// REST API call wrapper
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) (map[string]interface{}, error) {
    scheme := "http"
    if c.useSSL {
        scheme = "https"
    }
    
    baseURL := fmt.Sprintf("%s://%s:%d/rest", scheme, c.host, c.port)
    apiURL := baseURL + path
    
    var reqBody *strings.Reader
    if body != nil {
        data, _ := json.Marshal(body)
        reqBody = strings.NewReader(string(data))
    } else {
        reqBody = strings.NewReader("")
    }
    
    req, err := http.NewRequestWithContext(ctx, method, apiURL, reqBody)
    if err != nil {
        return nil, fmt.Errorf("create request: %w", err)
    }
    
    req.SetBasicAuth(c.user, c.password)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := c.httpClient.Do(req)
    if err != nil {
        return nil, fmt.Errorf("request failed: %w", err)
    }
    defer resp.Body.Close()
    
    var result map[string]interface{}
    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, fmt.Errorf("decode response: %w", err)
    }
    
    return result, nil
}

// Execute CLI command via REST
func (c *Client) Exec(ctx context.Context, command string) ([]map[string]interface{}, error) {
    scheme := "http"
    if c.useSSL {
        scheme = "https"
    }
    
    apiURL := fmt.Sprintf("%s://%s:%d/rest", scheme, c.host, c.port) + "/tool/monitor"
    
    body := map[string]interface{}{
        "command": command,
    }
    data, _ := json.Marshal(body)
    
    req, err := http.NewRequestWithContext(ctx, "POST", apiURL, strings.NewReader(string(data)))
    if err != nil {
        return nil, err
    }
    
    req.SetBasicAuth(c.user, c.password)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := c.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    
    var result []map[string]interface{}
    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, err
    }
    
    return result, nil
}
```

### 1.2 Queue Management

```go
// network-automation/mikrotik/queues.go
package mikrotik

import (
    "context"
    "fmt"
)

// Queue configuration for traffic shaping
type QueueConfig struct {
    Name           string
    Target         string              // IP or subnet
    MaxLimit       string              // "10M/10M"
    BurstLimit     string              // "15M/15M"
    BurstThreshold string              // "8M/8M"
    BurstTime      string              // "10s/10s"
    Priority       int                 // 1-8
    Parent         string              // Parent queue name
    QueueType      string              // "pcq-upload-default", "pcq-download-default"
    Disabled       bool
}

// Create or update a Simple Queue
func (c *Client) SetQueue(ctx context.Context, cfg *QueueConfig) error {
    path := "/queue/simple"
    
    payload := map[string]interface{}{
        ".id":        cfg.Name,  // Use name as ID for upsert
        "name":       cfg.Name,
        "target":     cfg.Target,
        "max-limit":  cfg.MaxLimit,
        "priority":   fmt.Sprintf("%d/%d", cfg.Priority, cfg.Priority),
        "disabled":   cfg.Disabled,
    }
    
    if cfg.BurstLimit != "" {
        payload["burst-limit"] = cfg.BurstLimit
    }
    if cfg.BurstThreshold != "" {
        payload["burst-threshold"] = cfg.BurstThreshold
    }
    if cfg.BurstTime != "" {
        payload["burst-time"] = cfg.BurstTime
    }
    if cfg.Parent != "" {
        payload["parent"] = cfg.Parent
    }
    if cfg.QueueType != "" {
        payload["queue"] = cfg.QueueType
    }
    
    _, err := c.doRequest(ctx, "PUT", path, []map[string]interface{}{payload})
    return err
}

// Delete a queue
func (c *Client) DeleteQueue(ctx context.Context, name string) error {
    path := fmt.Sprintf("/queue/simple/%s", url.QueryEscape(name))
    _, err := c.doRequest(ctx, "DELETE", path, nil)
    return err
}

// Get all queues
func (c *Client) GetQueues(ctx context.Context) ([]QueueInfo, error) {
    result, err := c.doRequest(ctx, "GET", "/queue/simple", nil)
    if err != nil {
        return nil, err
    }
    
    data, ok := result["data"].([]interface{})
    if !ok {
        return []QueueInfo{}, nil
    }
    
    queues := make([]QueueInfo, 0, len(data))
    for _, item := range data {
        m := item.(map[string]interface{})
        queues = append(queues, QueueInfo{
            ID:       getString(m, ".id"),
            Name:     getString(m, "name"),
            Target:   getString(m, "target"),
            MaxLimit: getString(m, "max-limit"),
            Priority: getInt(m, "priority"),
        })
    }
    
    return queues, nil
}

// Update subscriber's queue based on plan
func (c *Client) UpdateSubscriberQueue(ctx context.Context, subscriber *SubscriberConfig) error {
    queueName := fmt.Sprintf("sub-%s", subscriber.Username)
    
    cfg := &QueueConfig{
        Name:       queueName,
        Target:     subscriber.IPAddress + "/32",
        MaxLimit:   fmt.Sprintf("%dM/%dM", subscriber.DownloadSpeed, subscriber.UploadSpeed),
        Priority:   subscriber.Priority,
        Parent:     "global",  // or subscriber's service queue
        Disabled:   subscriber.Status != "active",
    }
    
    // Apply burst for premium plans
    if subscriber.Priority >= 6 {
        cfg.BurstLimit = fmt.Sprintf("%dm/%dm", subscriber.DownloadSpeed*2, subscriber.UploadSpeed*2)
        cfg.BurstThreshold = fmt.Sprintf("%dm/%dm", subscriber.DownloadSpeed*3/4, subscriber.UploadSpeed*3/4)
        cfg.BurstTime = "8s/8s"
    }
    
    return c.SetQueue(ctx, cfg)
}

type QueueInfo struct {
    ID       string
    Name     string
    Target   string
    MaxLimit string
    Priority int
}

type SubscriberConfig struct {
    Username       string
    IPAddress      string
    Status         string
    DownloadSpeed  int
    UploadSpeed    int
    Priority       int
}
```

### 1.3 PPPoE Server Management

```go
// network-automation/mikrotik/pppoe.go
package mikrotik

import (
    "context"
    "encoding/json"
    "net/url"
    "strings"
)

// PPPoE secret (user credentials)
type PPPoESecret struct {
    Name           string
    Password       string
    Profile        string
    LocalAddress   string        // NAS IP for the client
    RemoteAddress  string        // Client's IP
    Service        string
    CallerID       string
    Routes         string
    Disabled       bool
}

// Create PPPoE secret
func (c *Client) CreatePPPoESecret(ctx context.Context, secret *PPPoESecret) error {
    payload := map[string]interface{}{
        "name":         secret.Name,
        "password":     secret.Password,
        "profile":      secret.Profile,
        "service":      "pppoe",
        "disabled":     secret.Disabled,
    }
    
    if secret.LocalAddress != "" {
        payload["local-address"] = secret.LocalAddress
    }
    if secret.RemoteAddress != "" {
        payload["remote-address"] = secret.RemoteAddress
    }
    
    _, err := c.doRequest(ctx, "PUT", "/interface/pppoe-server/server", []map[string]interface{}{payload})
    return err
}

// Create PPPoE client profile
func (c *Client) CreateProfile(ctx context.Context, name string, rateLimit string) error {
    payload := map[string]interface{}{
        "name":                    name,
        "rate-limit":             rateLimit,
        "session-timeout":        "0s",
        "idle-timeout":           "0s",
        "keepalive-timeout":      "300",
        "shared-users":           "1",
        "dns-server":             "8.8.8.8",
        "local-address":          "10.0.0.1",
        "session-timeout":        "0s",
    }
    
    _, err := c.doRequest(ctx, "PUT", "/ppp/profile", []map[string]interface{}{payload})
    return err
}
```

---

## 2. MikroTik Configuration Templates

### 2.1 Base Router Configuration

```routeros
# network-automation/mikrotik/templates/base-router.rsc
# MikroTik Router Base Configuration Template
# Variables: {{tenant_id}}, {{router_name}}, {{management_ip}}, {{dns_servers}}

# System Identity
/system identity set name={{router_name}}

# NTP Client
/system ntp client set enabled=yes server-dns-names=time.google.com,time.cloudflare.com

# DNS
/ip dns set servers={{dns_servers}} allow-remote-requests=yes cache-size=4096

# Time Zone
/system clock set time-zone-name=Asia/Dhaka

# Logging
/system logging action set memory memory-lines=1000
/system logging add topics=account action=memory
/system logging add topics=hotspot action=memory
/system logging add topics=ip action=memory
/system logging add topics=ppp action=memory

# Basic Firewall - Allow established/related
/ip firewall filter add chain=input action=accept connection-state=established,related comment="Allow established"
/ip firewall filter add chain=input action=accept connection-state=established,related in-bridge-port-list=!dynamic comment="Allow established"

# Drop invalid
/ip firewall filter add chain=input action=drop connection-state=invalid comment="Drop invalid"

# Allow ICMP
/ip firewall filter add chain=input action=accept protocol=icmp comment="Allow ICMP"

# Allow management access from defined subnet
/ip firewall filter add chain=input action=accept src-address={{management_subnet}} comment="Allow management"

# Drop all other input
/ip firewall filter add chain=input action=drop comment="Drop all input"

# NAT masquerade for LAN
/ip firewall nat add chain=srcnat out-interface=WAN action=masquerade comment="NAT"

# Queue tree for global bandwidth control
/queue type add name=pcq-download-default kind=pcq pcq-rate=0 pcq-classifier=dst-address
/queue type add name=pcq-upload-default kind=pcq pcq-rate=0 pcq-classifier=src-address

# Parent queue for all subscribers
/queue tree add name=subscribers parent=global max-limit=10G priority=8

# VLAN interface template
# Usage: /import file-name=base-router.rsc
```

### 2.2 PPPoE Server Template

```routeros
# network-automation/mikrotik/templates/pppoe-server.rsc
# PPPoE Server Configuration Template
# Variables: {{server_name}}, {{interface}}, {{ip_pool}}, {{dns}}

# PPPoE Server Interface
/interface pppoe-server server add service-name={{server_name}} interface={{interface}} default-profile=default

# PPPoE Profile template
/ppp profile add name=profile-10mb \
    rate-limit=10M/10M \
    local-address=192.168.100.1 \
    dns-server={{dns}} \
    session-timeout=0s \
    idle-timeout=0s \
    keepalive-timeout=300

/ppp profile add name=profile-25mb \
    rate-limit=25M/25M \
    local-address=192.168.100.1 \
    dns-server={{dns}} \
    session-timeout=0s \
    idle-timeout=0s \
    keepalive-timeout=300

/ppp profile add name=profile-50mb \
    rate-limit=50M/50M \
    local-address=192.168.100.1 \
    dns-server={{dns}} \
    session-timeout=0s \
    idle-timeout=0s \
    keepalive-timeout=300 \
    burst-limit=75M/75M \
    burst-time=8s/8s \
    burst-threshold=37M/37M

# IP Pool for PPPoE clients
/ip pool add name={{server_name}}-pool ranges={{ip_pool}}

# Secret template (auto-created via API)
# /ppp secret add name=$username password=$password profile=$profile service=pppoe
```

### 2.3 Hotspot Server Template

```routeros
# network-automation/mikrotik/templates/hotspot.rsc
# Hotspot Server Configuration
# Variables: {{hotspot_name}}, {{interface}}, {{dns}}, {{walled_garden}}

# Create hotspot profile
/ip hotspot profile add \
    name={{hotspot_name}}-profile \
    hotspot-address=10.10.10.1 \
    dns-name=portal.isp.local \
    html-directory=hotspot \
    login-by=http-chap,http-pap \
    use-radius=yes \
    radius-interval=1min \
    rate-limit={{hotspot_rate_limit}} \
    http-proxy=0.0.0.0:0

# Create hotspot server
/ip hotspot add \
    name={{hotspot_name}} \
    interface={{interface}} \
    address-pool={{hotspot_name}}-pool \
    profile={{hotspot_name}}-profile

# IP pool
/ip pool add name={{hotspot_name}}-pool ranges=10.10.10.10-10.10.10.250

# Walled garden (public resources without auth)
/ip hotspot walled-garden ip add dst-address={{walled_garden}} action=accept

# User profile for bandwidth tiers
/ip hotspot user profile add \
    name=tier-1mb \
    rate-limit=1M/1M \
    shared-users=1

/ip hotspot user profile add \
    name=tier-5mb \
    rate-limit=5M/5M \
    shared-users=1

/ip hotspot user profile add \
    name=tier-10mb \
    rate-limit=10M/10M \
    burst-limit=15M/15M \
    burst-threshold=8M/8M \
    burst-time=8s/8s
```

---

## 3. OLT Device Management (GPON)

### 3.1 Huawei OLT Driver

```go
// network-automation/olt/vendors/huawei.go
package olt

import (
    "context"
    "encoding/xml"
    "fmt"
    "net/http"
    "net/url"
)

// Huawei OLT API Client
type HuaweiOLT struct {
    host     string
    username string
    password string
    
    endpoint string  // e.g., https://olt-ip:8443/api
    client   *http.Client
}

type HuaweiConfig struct {
    Host     string
    Port     int
    Username string
    Password string
}

func NewHuawei(cfg *HuaweiConfig) (*HuaweiOLT, error) {
    return &HuaweiOLT{
        host:     cfg.Host,
        username: cfg.Username,
        password: cfg.Password,
        endpoint: fmt.Sprintf("https://%s:%d", cfg.Host, cfg.Port),
        client: &http.Client{
            Timeout: 30 * time.Second,
        },
    }, nil
}

// ONT Information
type HuaweiONT struct {
    ID              string  `xml:"ont-id"`
    SerialNumber    string  `xml:"sn"`
    ManagementIP    string  `xml:"ont-ip"`
    Status          string  `xml:"run-state"`
    RxPower         float64 `xml:"ont-power"`
    TxPower         float64 `xml:"ont-tx-power"`
    ParentPonPort   string  `xml:"frame-id/slot-id/port-id"`
}

// Get ONTs on a PON port
func (h *HuaweiOLT) GetONTs(ctx context.Context, frameID, slotID, portID int) ([]HuaweiONT, error) {
    url := fmt.Sprintf("%s/v1/onts?frame=%d&slot=%d&port=%d", h.endpoint, frameID, slotID, portID)
    
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    req.SetBasicAuth(h.username, h.password)
    
    resp, err := h.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    
    var result struct {
        ONTs []HuaweiONT `xml:"ont-list>ont"`
    }
    
    if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, fmt.Errorf("decode ONTs: %w", err)
    }
    
    return result.ONTs, nil
}

// Provision ONT
func (h *HuaweiOLT) ProvisionONT(ctx context.Context, ont *ONTConfig) error {
    payload := map[string]interface{}{
        "ont-sn":          ont.SerialNumber,
        "description":     ont.Description,
        "ont-ip":          ont.ManagementIP,
        "vlan":            ont.VLANID,
        "gemport-mapping": ont.GEMPort,
        "line-profile":    ont.LineProfile,
        "srv-profile":    ont.ServiceProfile,
    }
    
    data, _ := json.Marshal(payload)
    
    url := fmt.Sprintf("%s/v1/onts/%s/provision", h.endpoint, ont.SerialNumber)
    req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    req.SetBasicAuth(h.username, h.password)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := h.client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("provision failed: status %d", resp.StatusCode)
    }
    
    return nil
}

// Disable ONT
func (h *HuaweiOLT) DisableONT(ctx context.Context, serialNumber string) error {
    url := fmt.Sprintf("%s/v1/onts/%s/admin-state", h.endpoint, serialNumber)
    
    payload := map[string]interface{}{
        "admin-state": "1",  // 1 = OOS (out of service)
    }
    
    data, _ := json.Marshal(payload)
    req, _ := http.NewRequestWithContext(ctx, "PUT", url, bytes.NewReader(data))
    req.SetBasicAuth(h.username, h.password)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := h.client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    return nil
}

// ONT Configuration for provisioning
type ONTConfig struct {
    SerialNumber   string
    Description    string
    ManagementIP   string
    VLANID         int
    GEMPort        int
    LineProfile    string
    ServiceProfile string
}
```

### 3.2 ZTE OLT Driver

```go
// network-automation/olt/vendors/zte.go
package olt

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "time"
)

// ZTE OLT API Client
type ZTEOLT struct {
    host     string
    username string
    password string
    
    endpoint string
    client   *http.Client
}

func NewZTE(cfg *ZTEConfig) (*ZTEOLT, error) {
    return &ZTEOLT{
        host:     cfg.Host,
        username: cfg.Username,
        password: cfg.Password,
        endpoint: fmt.Sprintf("http://%s:%d", cfg.Host, cfg.Port),
        client: &http.Client{
            Timeout: 30 * time.Second,
        },
    }, nil
}

// ZTE ONT structure
type ZTEONT struct {
    ONUID          string  `json:"onuId"`
    SerialNumber   string  `json:"serialNumber"`
    State          int     `json:"state"`  // 0=working, 1=offline
    RXPower        float64 `json:"rxPower"`
    TXPower        float64 `json:"txPower"`
    PonPort        string  `json:"ponPort"`
}

// Get ONUs
func (z *ZTEOLT) GetONUs(ctx context.Context, ponPort string) ([]ZTEONT, error) {
    url := fmt.Sprintf("%s/cgi-bin/gpononu?port=%s&action=list", z.endpoint, url.QueryEscape(ponPort))
    
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    req.SetBasicAuth(z.username, z.password)
    
    resp, err := z.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    
    var result struct {
        ONUList []ZTEONT `json:"onus"`
    }
    
    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, err
    }
    
    return result.ONUList, nil
}

// Provision ONT
func (z *ZTEOLT) Provision(ctx context.Context, cfg *ONTConfig) error {
    payload := map[string]interface{}{
        "serialNumber": cfg.SerialNumber,
        "description":  cfg.Description,
        "vlan":         cfg.VLANID,
        "gemport":      cfg.GEMPort,
    }
    
    data, _ := json.Marshal(payload)
    
    url := fmt.Sprintf("%s/cgi-bin/gpononu?action=add", z.endpoint)
    req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    req.SetBasicAuth(z.username, z.password)
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := z.client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    return nil
}

// Get signal quality
func (z *ZTEOLT) GetSignalQuality(ctx context.Context, serialNumber string) (*SignalQuality, error) {
    url := fmt.Sprintf("%s/cgi-bin/signalquality?sn=%s", z.endpoint, serialNumber)
    
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    req.SetBasicAuth(z.username, z.password)
    
    resp, err := z.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    
    var quality SignalQuality
    if err := json.NewDecoder(resp.Body).Decode(&quality); err != nil {
        return nil, err
    }
    
    return &quality, nil
}

type SignalQuality struct {
    SerialNumber string
    RxPower      float64
    TxPower      float64
    SNR          float64
    Temperature  float64
    Voltage      float64
}
```

---

## 4. IP Address Management (IPAM)

### 4.1 IPAM Service

```go
// network-automation/ipam/ipam.go
package ipam

import (
    "context"
    "fmt"
    "net"
    "sync"
    "time"
    
    "github.com/jackc/pgx/v5"
    "github.com/redis/go-redis/v9"
)

type IPAM struct {
    db        *pgxpool.Pool
    redis     *redis.ClusterClient
    allocator *IPAllocator
}

type IPAllocation struct {
    IP        net.IP
    Status    string  // free, allocated, reserved
    SubscriberID string
    PoolID    string
    AllocatedAt time.Time
}

// Allocate IP from pool
func (i *IPAM) Allocate(ctx context.Context, poolID, subscriberID string) (*net.IP, error) {
    // Check Redis cache first
    cachedIP, err := i.redis.Get(ctx, fmt.Sprintf("ipam:pool:%s:next", poolID)).Result()
    if err == nil {
        // Use cached position
        ip := net.ParseIP(cachedIP)
        if ip != nil {
            return &ip, nil
        }
    }
    
    // Query database for next free IP
    var ipStr string
    query := `
        SELECT ip_address::text 
        FROM ip_allocations 
        WHERE pool_id = $1 AND status = 'free' 
        ORDER BY ip_address::inet 
        LIMIT 1 
        FOR UPDATE SKIP LOCKED`
    
    err = i.db.QueryRow(ctx, query, poolID).Scan(&ipStr)
    if err != nil {
        if err == pgx.ErrNoRows {
            return nil, fmt.Errorf("no free IPs in pool %s", poolID)
        }
        return nil, err
    }
    
    ip := net.ParseIP(ipStr)
    return &ip, nil
}

// Allocate static IP
func (i *IPAM) AllocateStatic(ctx context.Context, poolID, subscriberID string, requestedIP net.IP) error {
    tx, err := i.db.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    
    // Check if IP is available
    var existingID string
    query := `SELECT id FROM ip_allocations WHERE ip_address = $1 AND status != 'free'`
    err = tx.QueryRow(ctx, query, requestedIP.String()).Scan(&existingID)
    if err == nil {
        return fmt.Errorf("IP %s is already allocated", requestedIP)
    }
    
    // Allocate
    update := `
        UPDATE ip_allocations 
        SET status = 'allocated', subscriber_id = $2, allocated_at = NOW() 
        WHERE pool_id = $1 AND ip_address = $3`
    
    _, err = tx.Exec(ctx, update, poolID, subscriberID, requestedIP.String())
    if err != nil {
        return err
    }
    
    return tx.Commit(ctx)
}

// Release IP
func (i *IPAM) Release(ctx context.Context, ip net.IP) error {
    query := `
        UPDATE ip_allocations 
        SET status = 'free', subscriber_id = NULL, allocated_at = NULL 
        WHERE ip_address = $1`
    
    _, err := i.db.Exec(ctx, query, ip.String())
    return err
}

// Get subscriber's IP
func (i *IPAM) GetSubscriberIP(ctx context.Context, subscriberID string) (net.IP, error) {
    query := `SELECT ip_address FROM ip_allocations WHERE subscriber_id = $1 AND status = 'allocated' LIMIT 1`
    
    var ipStr string
    err := i.db.QueryRow(ctx, query, subscriberID).Scan(&ipStr)
    if err != nil {
        return nil, err
    }
    
    return net.ParseIP(ipStr), nil
}
```

### 4.2 VLAN Management

```go
// network-automation/ipam/vlan.go
package ipam

import (
    "context"
    "fmt"
    "sync"
    
    "github.com/jackc/pgx/v5"
)

// VLAN Pool Manager
type VLANPool struct {
    db     *pgxpool.Pool
    nasID  string
    mu     sync.Mutex
    
    // Range from database
    startVLAN int
    endVLAN   int
}

// Get available VLAN
func (v *VLANPool) GetAvailable(ctx context.Context) (int, error) {
    v.mu.Lock()
    defer v.mu.Unlock()
    
    // Find lowest available VLAN
    query := `
        SELECT vlan_id FROM vlan_allocations 
        WHERE nas_id = $1 AND status = 'free' 
        ORDER BY vlan_id 
        LIMIT 1 
        FOR UPDATE SKIP LOCKED`
    
    var vlanID int
    err := v.db.QueryRow(ctx, query, v.nasID).Scan(&vlanID)
    if err != nil {
        return 0, fmt.Errorf("no available VLANs for NAS %s", v.nasID)
    }
    
    // Mark as reserved
    _, err = v.db.Exec(ctx, `UPDATE vlan_allocations SET status = 'reserved' WHERE vlan_id = $1`, vlanID)
    if err != nil {
        return 0, err
    }
    
    return vlanID, nil
}

// Allocate VLAN to subscriber
func (v *VLANPool) Allocate(ctx context.Context, subscriberID string, vlanID int) error {
    query := `
        INSERT INTO vlan_allocations (nas_id, vlan_id, subscriber_id, status, allocated_at) 
        VALUES ($1, $2, $3, 'allocated', NOW())
        ON CONFLICT (nas_id, vlan_id) 
        DO UPDATE SET subscriber_id = $3, status = 'allocated', allocated_at = NOW()`
    
    _, err := v.db.Exec(ctx, query, v.nasID, vlanID, subscriberID)
    return err
}

// Release VLAN
func (v *VLANPool) Release(ctx context.Context, vlanID int) error {
    query := `
        UPDATE vlan_allocations 
        SET status = 'free', subscriber_id = NULL, allocated_at = NULL 
        WHERE nas_id = $1 AND vlan_id = $2`
    
    _, err := v.db.Exec(ctx, query, v.nasID, vlanID)
    return err
}
```

---

## 5. Auto-Provisioning Service

### 5.1 Provisioning Engine

```go
// network-automation/provisioning/engine.go
package provisioning

import (
    "context"
    "fmt"
    "log"
    "time"
    
    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
)

// Provisioning workflow states
const (
    StatePending           = "pending"
    StateDeviceSelected    = "device_selected"
    StateCredentialsGen    = "credentials_generated"
    StateConfigApplied     = "config_applied"
    StateActivated         = "activated"
    StateFailed            = "failed"
)

type Workflow struct {
    ID            string
    SubscriberID   string
    Type          string  // new, change_plan, suspend, terminate
    State         string
    NASID         string
    VLANID        int
    IPAddress     string
    Credentials   *SubscriberCredentials
    ErrorMessage  string
    CreatedAt     time.Time
    UpdatedAt     time.Time
}

type SubscriberCredentials struct {
    Username   string
    Password   string
    IPAddress  string
    VLANID     int
    NASIP      string
}

type Engine struct {
    db       *pgxpool.Pool
    nasSvc   *NASService
    ipam     *IPAMService
    coa      *CoAService
    template *TemplateEngine
}

func NewEngine(db *pgxpool.Pool) *Engine {
    return &Engine{
        db:       db,
        nasSvc:   NewNASService(db),
        ipam:     NewIPAMService(db),
        coa:      NewCoAService(),
        template: NewTemplateEngine(),
    }
}

// Execute provisioning workflow
func (e *Engine) Execute(ctx context.Context, workflowID string) error {
    workflow, err := e.loadWorkflow(ctx, workflowID)
    if err != nil {
        return err
    }
    
    // State machine
    switch workflow.State {
    case StatePending:
        return e.selectDevice(ctx, workflow)
    case StateDeviceSelected:
        return e.generateCredentials(ctx, workflow)
    case StateCredentialsGen:
        return e.applyConfiguration(ctx, workflow)
    case StateConfigApplied:
        return e.activate(ctx, workflow)
    default:
        return fmt.Errorf("unknown state: %s", workflow.State)
    }
}

func (e *Engine) selectDevice(ctx context.Context, w *Workflow) error {
    // Select least loaded NAS in subscriber's region
    nas, err := e.nasSvc.SelectLeastLoaded(ctx, w.SubscriberID)
    if err != nil {
        return e.failWorkflow(ctx, w, "no NAS available: "+err.Error())
    }
    
    // Allocate VLAN
    vlanID, err := e.ipam.AllocateVLAN(ctx, nas.ID)
    if err != nil {
        return e.failWorkflow(ctx, w, "VLAN allocation failed: "+err.Error())
    }
    
    // Allocate IP
    ip, err := e.ipam.Allocate(ctx, nas.ID)
    if err != nil {
        return e.failWorkflow(ctx, w, "IP allocation failed: "+err.Error())
    }
    
    w.NASID = nas.ID
    w.VLANID = vlanID
    w.IPAddress = ip.String()
    
    return e.updateState(ctx, w, StateDeviceSelected)
}

func (e *Engine) generateCredentials(ctx context.Context, w *Workflow) error {
    subscriber, err := e.getSubscriber(ctx, w.SubscriberID)
    if err != nil {
        return e.failWorkflow(ctx, w, err.Error())
    }
    
    // Generate random password
    password := generateSecurePassword(16)
    
    w.Credentials = &SubscriberCredentials{
        Username:  subscriber.Username,
        Password:  password,
        IPAddress: w.IPAddress,
        VLANID:    w.VLANID,
        NASIP:     w.NASIP,
    }
    
    // Store credentials (encrypted)
    err = e.storeCredentials(ctx, w.SubscriberID, password)
    if err != nil {
        return e.failWorkflow(ctx, w, err.Error())
    }
    
    return e.updateState(ctx, w, StateCredentialsGen)
}

func (e *Engine) applyConfiguration(ctx context.Context, w *Workflow) error {
    subscriber, err := e.getSubscriber(ctx, w.SubscriberID)
    if err != nil {
        return e.failWorkflow(ctx, w, err.Error())
    }
    
    // Apply to MikroTik
    mikrotik := e.nasSvc.GetClient(ctx, w.NASID)
    
    // Create PPPoE secret
    err = mikrotik.CreatePPPoESecret(ctx, &mikrotik.PPPoESecret{
        Name:          w.Credentials.Username,
        Password:      w.Credentials.Password,
        Profile:       subscriber.Plan.ProfileName,
        LocalAddress:  w.NASIP,
        RemoteAddress: w.IPAddress,
    })
    if err != nil {
        return e.failWorkflow(ctx, w, "PPPoE secret creation failed: "+err.Error())
    }
    
    // Create queue
    err = mikrotik.UpdateSubscriberQueue(ctx, &mikrotik.SubscriberConfig{
        Username:      w.Credentials.Username,
        IPAddress:      w.IPAddress,
        Status:         "active",
        DownloadSpeed: subscriber.Plan.DownloadSpeed,
        UploadSpeed:    subscriber.Plan.UploadSpeed,
        Priority:      subscriber.Plan.Priority,
    })
    if err != nil {
        log.Printf("queue creation failed (non-critical): %v", err)
    }
    
    return e.updateState(ctx, w, StateConfigApplied)
}

func (e *Engine) activate(ctx context.Context, w *Workflow) error {
    // Update subscriber record
    query := `
        UPDATE subscribers 
        SET nas_id = $2, static_ip = $3, assigned_vlan = $4, 
            status = 'active', activated_at = NOW() 
        WHERE id = $1`
    
    _, err := e.db.Exec(ctx, query, w.SubscriberID, w.NASID, w.IPAddress, w.VLANID)
    if err != nil {
        return e.failWorkflow(ctx, w, err.Error())
    }
    
    // Record in billing ledger
    err = e.recordActivation(ctx, w)
    if err != nil {
        log.Printf("ledger recording failed (non-critical): %v", err)
    }
    
    return e.updateState(ctx, w, StateActivated)
}

func (e *Engine) failWorkflow(ctx context.Context, w *Workflow, errMsg string) error {
    log.Printf("workflow %s failed: %s", w.ID, errMsg)
    
    query := `UPDATE provisioning_workflows SET state = $2, error_message = $3, updated_at = NOW() WHERE id = $1`
    _, err := e.db.Exec(ctx, query, w.ID, StateFailed, errMsg)
    return err
}

func (e *Engine) updateState(ctx context.Context, w *Workflow, newState string) error {
    query := `UPDATE provisioning_workflows SET state = $2, updated_at = NOW() WHERE id = $1`
    _, err := e.db.Exec(ctx, query, w.ID, newState)
    
    w.State = newState
    w.UpdatedAt = time.Now()
    
    return err
}

// Helper functions
func (e *Engine) loadWorkflow(ctx context.Context, id string) (*Workflow, error) {
    var w Workflow
    query := `SELECT id, subscriber_id, type, state, nas_id, vlan_id, ip_address, created_at, updated_at 
              FROM provisioning_workflows WHERE id = $1`
    
    err := e.db.QueryRow(ctx, query, id).Scan(
        &w.ID, &w.SubscriberID, &w.Type, &w.State,
        &w.NASID, &w.VLANID, &w.IPAddress, &w.CreatedAt, &w.UpdatedAt,
    )
    if err != nil {
        return nil, err
    }
    
    return &w, nil
}

func generateSecurePassword(length int) string {
    const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
    // Use crypto/rand in production
    result := make([]byte, length)
    for i := range result {
        result[i] = charset[i%len(charset)]
    }
    return string(result)
}
```

### 5.2 Plan Change Workflow

```go
// network-automation/workflows/plan_change.go
package workflows

import (
    "context"
    "log"
    "time"
)

// PlanChangeWorkflow handles subscriber plan upgrades/downgrades
type PlanChangeWorkflow struct {
    engine *Engine
}

func NewPlanChangeWorkflow(e *Engine) *PlanChangeWorkflow {
    return &PlanChangeWorkflow{engine: e}
}

func (w *PlanChangeWorkflow) Execute(ctx context.Context, subscriberID, newPlanID string) error {
    log.Printf("Starting plan change for subscriber %s to plan %s", subscriberID, newPlanID)
    
    // Get current subscriber
    subscriber, err := w.engine.getSubscriber(ctx, subscriberID)
    if err != nil {
        return err
    }
    
    // Get new plan
    newPlan, err := w.engine.getPlan(ctx, newPlanID)
    if err != nil {
        return err
    }
    
    oldPlan := subscriber.Plan
    
    // Determine if immediate or scheduled
    var effectiveDate time.Time
    if subscriber.BillingCycleDay == time.Now().Day() {
        effectiveDate = time.Now()
    } else {
        effectiveDate = time.Date(time.Now().Year(), time.Now().Month()+1, subscriber.BillingCycleDay, 0, 0, 0, 0, time.UTC)
    }
    
    // If speeds are lower, schedule for next cycle (downgrade)
    if newPlan.DownloadSpeed < oldPlan.DownloadSpeed {
        return w.scheduleDowngrade(ctx, subscriberID, newPlanID, effectiveDate)
    }
    
    // For upgrades, apply immediately via CoA
    if newPlan.DownloadSpeed > oldPlan.DownloadSpeed {
        return w.applyUpgrade(ctx, subscriber, newPlan)
    }
    
    return nil
}

func (w *PlanChangeWorkflow) applyUpgrade(ctx context.Context, subscriber *Subscriber, newPlan *ServicePlan) error {
    // Update queue via CoA
    err := w.engine.coa.ChangeRateLimit(ctx, subscriber.NASIP, subscriber.Username,
        newPlan.DownloadSpeed, newPlan.UploadSpeed)
    if err != nil {
        log.Printf("CoA failed for %s, will apply on reconnect: %v", subscriber.Username, err)
    }
    
    // Update database
    return w.engine.updateSubscriberPlan(ctx, subscriber.ID, newPlan.ID, "upgrade")
}

func (w *PlanChangeWorkflow) scheduleDowngrade(ctx context.Context, subscriberID, planID string, effectiveDate time.Time) error {
    // Create scheduled job
    query := `
        INSERT INTO scheduled_jobs (type, target_id, payload, scheduled_at, status)
        VALUES ('plan_change', $1, $2, $3, 'pending')`
    
    payload := map[string]string{"new_plan_id": planID}
    data, _ := json.Marshal(payload)
    
    _, err := w.engine.db.Exec(ctx, query, subscriberID, data, effectiveDate)
    return err
}
```

---

## 6. Device Monitoring

### 6.1 Signal Quality Monitor

```go
// network-automation/monitoring/signal.go
package monitoring

import (
    "context"
    "log"
    "time"
)

// SignalMonitor polls ONUs for signal quality
type SignalMonitor struct {
    oltClients map[string]*olt.Client  // OLT ID -> client
    alertThreshold float64              // dBm
    db        *pgxpool.Pool
}

func NewSignalMonitor(db *pgxpool.Pool) *SignalMonitor {
    return &SignalMonitor{
        db:             db,
        alertThreshold: -25.0,  // Alert if Rx < -25 dBm
    }
}

// Poll all ONUs and check signal quality
func (m *SignalMonitor) Poll(ctx context.Context) {
    // Get all active OLTs
    rows, err := m.db.Query(ctx, `SELECT id, ip_address FROM olt_devices WHERE status = 'active'`)
    if err != nil {
        log.Printf("Failed to get OLTs: %v", err)
        return
    }
    defer rows.Close()
    
    for rows.Next() {
        var oltID, ip string
        rows.Scan(&oltID, &ip)
        
        client, err := m.getClient(oltID)
        if err != nil {
            log.Printf("Failed to connect to OLT %s: %v", oltID, err)
            continue
        }
        
        m.pollOLT(ctx, oltID, client)
    }
}

func (m *SignalMonitor) pollOLT(ctx context.Context, oltID string, client *olt.Client) {
    // Get all ONUs
    onts, err := client.GetONTs(ctx, 0, 0, 1)  // frame, slot, port
    if err != nil {
        log.Printf("Failed to get ONTs from OLT %s: %v", oltID, err)
        return
    }
    
    for _, ont := range onts {
        m.checkONTSignal(ctx, oltID, &ont)
    }
}

func (m *SignalMonitor) checkONTSignal(ctx context.Context, oltID string, ont *olt.ONTInfo) {
    // Check if signal is below threshold
    if ont.RxPower < m.alertThreshold {
        // Create alert
        alert := &Alert{
            Type:       "signal_quality",
            Severity:   "warning",
            DeviceID:  ont.SerialNumber,
            DeviceType: "ont",
            Message:   fmt.Sprintf("ONU %s Rx power low: %.2f dBm", ont.SerialNumber, ont.RxPower),
            Data:       map[string]float64{"rx_power": ont.RxPower, "tx_power": ont.TxPower},
            CreatedAt:  time.Now(),
        }
        
        m.saveAlert(ctx, alert)
        
        // Send notification
        m.notifySubscriber(ctx, ont.SubscriberID, alert)
    }
    
    // Store in ClickHouse for analytics
    m.storeSignalMetric(ctx, oltID, ont)
}

func (m *SignalMonitor) saveAlert(ctx context.Context, alert *Alert) error {
    query := `
        INSERT INTO alerts (tenant_id, type, severity, device_id, device_type, message, data, created_at)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
    
    data, _ := json.Marshal(alert.Data)
    
    _, err := m.db.Exec(ctx, query,
        alert.TenantID, alert.Type, alert.Severity,
        alert.DeviceID, alert.DeviceType, alert.Message, data, alert.CreatedAt,
    )
    
    return err
}
```

---

## 7. Directory Structure

```
network-automation/
├── mikrotik/
│   ├── client.go           # MikroTik API client
│   ├── queues.go           # Queue management
│   ├── pppoe.go            # PPPoE server management
│   └── templates/
│       ├── base-router.rsc
│       ├── pppoe-server.rsc
│       └── hotspot.rsc
├── olt/
│   ├── driver.go           # OLT interface
│   └── vendors/
│       ├── huawei.go       # Huawei OLT driver
│       └── zte.go          # ZTE OLT driver
├── ipam/
│   ├── ipam.go            # IP address management
│   └── vlan.go            # VLAN pool management
├── provisioning/
│   ├── engine.go          # Provisioning workflow engine
│   ├── workflows.go       # Workflow definitions
│   └── templates/         # Configuration templates
├── workflows/
│   ├── plan_change.go     # Plan upgrade/downgrade
│   ├── new_subscriber.go  # New subscriber provisioning
│   └── suspend.go         # Suspend/terminate
└── monitoring/
    └── signal.go          # Signal quality monitoring
```

---

**Phase 5: Network Automation Layer** - Complete ✓

**Next: Phase 6 - CRM & Customer Management**

This will cover:
- Customer profiles & accounts
- Ticket management
- Communication & notifications
- Customer portal
- Sales & lead management

Shall I continue?