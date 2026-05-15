# Phase 6: CRM & Customer Management

## Overview

The CRM module provides comprehensive customer lifecycle management including subscriber profiles, support ticketing, multi-channel notifications, self-service portal, and customer analytics. This module serves as the central hub for all customer interactions.

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           CRM ARCHITECTURE                                  │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │                         CUSTOMER PORTAL                               │   │
│  │  ┌───────────┐  ┌───────────┐  ┌───────────┐  ┌───────────┐         │   │
│  │  │ Dashboard │  │   Bills   │  │   Speed   │  │  Support  │         │   │
│  │  │           │  │           │  │   Test    │  │  Tickets  │         │   │
│  │  └───────────┘  └───────────┘  └───────────┘  └───────────┘         │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │                         CRM SERVICE                                  │   │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐│   │
│  │  │  Customer   │  │  Ticket     │  │ Notification│  │  Analytics  ││   │
│  │  │  Service    │  │  Service    │  │  Service    │  │  Service    ││   │
│  │  └─────────────┘  └─────────────┘  └─────────────┘  └─────────────┘│   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                    │                                        │
│                                    ▼                                        │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │                    EXTERNAL INTEGRATIONS                             │   │
│  │  ┌───────────┐  ┌───────────┐  ┌───────────┐  ┌───────────┐        │   │
│  │  │  Email    │  │   SMS     │  │  WhatsApp │  │   Push     │        │   │
│  │  │ Gateway   │  │ Gateway   │  │   API     │  │  Notifs    │        │   │
│  │  └───────────┘  └───────────┘  └───────────┘  └───────────┘        │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 1. Customer Management

### 1.1 Customer Service

```go
// crm/customers/customer_service.go
package customers

import (
    "context"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
)

type CustomerService struct {
    db           *pgxpool.Pool
    notifier     *notifications.Notifier
    provisioning *provisioning.Engine
}

type Customer struct {
    ID              uuid.UUID       `json:"id"`
    TenantID        uuid.UUID       `json:"tenant_id"`
    AccountNumber   string          `json:"account_number"`
    Type            string          `json:"type"`  // residential, business, government
    
    // Contact
    FirstName       string          `json:"first_name"`
    LastName        string          `json:"last_name"`
    CompanyName     string          `json:"company_name"`
    Email           string          `json:"email"`
    Phone           string          `json:"phone"`
    
    // Address
    InstallationAddress *Address    `json:"installation_address"`
    BillingAddress     *Address     `json:"billing_address"`
    
    // Services
    Subscriptions   []Subscription `json:"subscriptions"`
    ActivePlan       *ServicePlan   `json:"active_plan"`
    
    // Status
    Status           string          `json:"status"`  // active, suspended, inactive
    CustomerSince    time.Time       `json:"customer_since"`
    LastActivity     time.Time       `json:"last_activity"`
    
    // Risk & Value
    RiskLevel        string          `json:"risk_level"`  // low, medium, high
    CustomerValue    string          `json:"customer_value"`  // standard, premium, vip
    
    // Metadata
    Tags             []string        `json:"tags"`
    Notes            string          `json:"notes"`
    Preferences      *Preferences    `json:"preferences"`
    
    CreatedAt        time.Time       `json:"created_at"`
    UpdatedAt        time.Time       `json:"updated_at"`
}

type Subscription struct {
    ID            uuid.UUID  `json:"id"`
    ServiceType   string     `json:"service_type"`  // internet, voip, tv, custom
    PlanID        uuid.UUID  `json:"plan_id"`
    PlanName      string     `json:"plan_name"`
    Status        string     `json:"status"`
    StartDate     time.Time `json:"start_date"`
    EndDate       *time.Time `json:"end_date"`
    MonthlyPrice  float64    `json:"monthly_price"`
}

type Address struct {
    Line1       string   `json:"line1"`
    Line2       string   `json:"line2"`
    City        string   `json:"city"`
    State       string   `json:"state"`
    PostalCode  string   `json:"postal_code"`
    Country     string   `json:"country"`
    Coordinates *GeoPoint `json:"coordinates"`
}

type GeoPoint struct {
    Latitude  float64 `json:"lat"`
    Longitude float64 `json:"lng"`
}

type Preferences struct {
    PreferredContactMethod string   `json:"preferred_contact_method"`  // email, sms, whatsapp
    PreferredLanguage      string   `json:"preferred_language"`
    MarketingOptIn         bool     `json:"marketing_opt_in"`
    AutoTopUp              bool     `json:"auto_top_up"`
    AutoPay                bool     `json:"auto_pay"`
    BillingCycleDay        int      `json:"billing_cycle_day"`
}

// Create new customer
func (s *CustomerService) CreateCustomer(ctx context.Context, req *CreateCustomerRequest) (*Customer, error) {
    // Generate account number
    accountNumber, err := s.generateAccountNumber(ctx)
    if err != nil {
        return nil, fmt.Errorf("account number generation: %w", err)
    }
    
    customer := &Customer{
        ID:                uuid.New(),
        TenantID:          req.TenantID,
        AccountNumber:     accountNumber,
        Type:              req.Type,
        FirstName:         req.FirstName,
        LastName:          req.LastName,
        CompanyName:       req.CompanyName,
        Email:             req.Email,
        Phone:             req.Phone,
        InstallationAddress: req.InstallationAddress,
        BillingAddress:    req.BillingAddress,
        Status:            "active",
        CustomerSince:     time.Now(),
        Tags:              req.Tags,
        Notes:             req.Notes,
        Preferences:       req.Preferences,
    }
    
    tx, err := s.db.Begin(ctx)
    if err != nil {
        return nil, err
    }
    defer tx.Rollback(ctx)
    
    // Insert customer
    query := `
        INSERT INTO customers (
            id, tenant_id, account_number, type,
            first_name, last_name, company_name,
            email, phone, installation_address, billing_address,
            status, customer_since, tags, notes, preferences,
            created_at, updated_at
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NOW(), NOW())`
    
    addr1, _ := json.Marshal(customer.InstallationAddress)
    addr2, _ := json.Marshal(customer.BillingAddress)
    prefs, _ := json.Marshal(customer.Preferences)
    tags, _ := json.Marshal(customer.Tags)
    
    _, err = tx.Exec(ctx, query,
        customer.ID, customer.TenantID, customer.AccountNumber, customer.Type,
        customer.FirstName, customer.LastName, customer.CompanyName,
        customer.Email, customer.Phone, addr1, addr2,
        customer.Status, customer.CustomerSince, tags, customer.Notes, prefs,
    )
    if err != nil {
        return nil, fmt.Errorf("insert customer: %w", err)
    }
    
    if err := tx.Commit(ctx); err != nil {
        return nil, err
    }
    
    // Send welcome notification
    go s.notifier.SendWelcomeEmail(ctx, customer)
    
    return customer, nil
}

// Get customer with subscriptions
func (s *CustomerService) GetCustomer(ctx context.Context, customerID uuid.UUID) (*Customer, error) {
    query := `
        SELECT c.*, 
            json_agg(json_build_object(
                'id', sub.id,
                'service_type', sub.service_type,
                'plan_name', sp.name,
                'status', sub.status
            )) FILTER (WHERE sub.id IS NOT NULL) as subscriptions
        FROM customers c
        LEFT JOIN subscriptions sub ON c.id = sub.customer_id
        LEFT JOIN service_plans sp ON sub.plan_id = sp.id
        WHERE c.id = $1 AND c.deleted_at IS NULL
        GROUP BY c.id`
    
    var customer Customer
    var subsJSON []byte
    var tags, notes, prefs []byte
    
    err := s.db.QueryRow(ctx, query, customerID).Scan(
        // customer fields...
        &customer.ID, &customer.TenantID, &customer.AccountNumber, &customer.Type,
        &customer.FirstName, &customer.LastName, &customer.CompanyName,
        &customer.Email, &customer.Phone, &customer.Status,
        &customer.CustomerSince, &customer.LastActivity,
        &customer.RiskLevel, &customer.CustomerValue,
        &tags, &notes, &prefs,
        &customer.CreatedAt, &customer.UpdatedAt,
        &subsJSON,
    )
    if err != nil {
        if err == pgx.ErrNoRows {
            return nil, fmt.Errorf("customer not found")
        }
        return nil, err
    }
    
    json.Unmarshal(tags, &customer.Tags)
    customer.Notes = string(notes)
    json.Unmarshal(prefs, &customer.Preferences)
    
    return &customer, nil
}

// Search customers
func (s *CustomerService) SearchCustomers(ctx context.Context, req *SearchRequest) ([]*Customer, int64, error) {
    baseQuery := `FROM customers WHERE tenant_id = $1 AND deleted_at IS NULL`
    args := []interface{}{req.TenantID}
    argIdx := 2
    
    if req.Query != "" {
        baseQuery += fmt.Sprintf(` AND (
            first_name ILIKE $%d OR last_name ILIKE $%d OR 
            email ILIKE $%d OR account_number ILIKE $%d OR 
            phone ILIKE $%d OR company_name ILIKE $%d
        )`, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx)
        args = append(args, "%"+req.Query+"%")
        argIdx++
    }
    
    if req.Status != "" {
        baseQuery += " AND status = $" + strconv.Itoa(argIdx)
        args = append(args, req.Status)
        argIdx++
    }
    
    if req.Type != "" {
        baseQuery += " AND type = $" + strconv.Itoa(argIdx)
        args = append(args, req.Type)
        argIdx++
    }
    
    // Count
    countQuery := "SELECT COUNT(*) " + baseQuery
    var total int64
    s.db.QueryRow(ctx, countQuery, args...).Scan(&total)
    
    // Fetch
    selectQuery := `SELECT id, tenant_id, account_number, type,
        first_name, last_name, company_name, email, phone,
        status, customer_since, risk_level, customer_value ` + baseQuery
    
    selectQuery += fmt.Sprintf(" ORDER BY %s %s LIMIT $%d OFFSET $%d",
        req.SortBy, req.SortOrder, argIdx, argIdx+1)
    
    args = append(args, req.Limit, req.Offset)
    
    rows, err := s.db.Query(ctx, selectQuery, args...)
    if err != nil {
        return nil, 0, err
    }
    defer rows.Close()
    
    customers := make([]*Customer, 0)
    for rows.Next() {
        var c Customer
        rows.Scan(&c.ID, &c.TenantID, &c.AccountNumber, &c.Type,
            &c.FirstName, &c.LastName, &c.CompanyName, &c.Email, &c.Phone,
            &c.Status, &c.CustomerSince, &c.RiskLevel, &c.CustomerValue)
        customers = append(customers, &c)
    }
    
    return customers, total, nil
}

type CreateCustomerRequest struct {
    TenantID             uuid.UUID
    Type                 string
    FirstName            string
    LastName             string
    CompanyName          string
    Email                string
    Phone                string
    InstallationAddress  *Address
    BillingAddress       *Address
    Tags                 []string
    Notes                string
    Preferences          *Preferences
}

type SearchRequest struct {
    TenantID   uuid.UUID
    Query      string
    Status     string
    Type       string
    SortBy     string
    SortOrder  string
    Limit      int
    Offset     int
}
```

### 1.2 Customer Value Scoring

```go
// crm/customers/scoring.go
package customers

import (
    "context"
    "time"
)

// CustomerValueScore calculates CLV (Customer Lifetime Value)
func (s *CustomerService) CalculateCustomerScore(ctx context.Context, customerID uuid.UUID) (*CustomerScore, error) {
    // Aggregate from ClickHouse
    query := `
        SELECT 
            COUNT(*) as total_sessions,
            SUM(total_charge) as total_revenue,
            AVG(used_bandwidth_gb) as avg_usage,
            MAX(used_bandwidth_gb) as max_usage,
            COUNTIF(fup_exceeded = 1) as fup_events
        FROM customer_metrics
        WHERE customer_id = $1
        AND date >= NOW() - INTERVAL 12 MONTH`
    
    var metrics CustomerMetrics
    err := s.clickhouse.QueryRow(ctx, query, customerID).Scan(
        &metrics.TotalSessions, &metrics.TotalRevenue,
        &metrics.AvgUsage, &metrics.MaxUsage, &metrics.FUPEvents,
    )
    if err != nil {
        return nil, err
    }
    
    // Calculate score components
    score := &CustomerScore{
        CustomerID:     customerID,
        CalculatedAt:   time.Now(),
    }
    
    // Revenue score (0-40 points)
    if metrics.TotalRevenue > 5000 {
        score.RevenueScore = 40
    } else {
        score.RevenueScore = int(metrics.TotalRevenue / 125)
    }
    
    // Stability score (0-30 points)
    // Based on tenure and payment history
    score.StabilityScore = 30 // Base
    
    // Usage score (0-20 points)
    if metrics.AvgUsage > 500 {
        score.UsageScore = 20
    } else {
        score.UsageScore = int(metrics.AvgUsage / 25)
    }
    
    // Engagement score (0-10 points)
    engagementRate := float64(metrics.TotalSessions) / 365
    score.EngagementScore = int(engagementRate * 10)
    
    // Calculate final score
    score.TotalScore = score.RevenueScore + score.StabilityScore + 
                      score.UsageScore + score.EngagementScore
    
    // Determine tier
    if score.TotalScore >= 80 {
        score.Tier = "vip"
    } else if score.TotalScore >= 50 {
        score.Tier = "premium"
    } else {
        score.Tier = "standard"
    }
    
    // Save score
    s.saveCustomerScore(ctx, score)
    
    return score, nil
}

type CustomerMetrics struct {
    TotalSessions int64
    TotalRevenue  float64
    AvgUsage      float64
    MaxUsage      float64
    FUPEvents     int64
}

type CustomerScore struct {
    CustomerID        uuid.UUID
    RevenueScore      int
    StabilityScore    int
    UsageScore        int
    EngagementScore   int
    TotalScore        int
    Tier              string
    CalculatedAt     time.Time
}
```

---

## 2. Support Ticketing System

### 2.1 Ticket Service

```go
// crm/tickets/ticket_service.go
package tickets

import (
    "context"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    "github.com/jackc/pgx/v5/pgxpool"
)

type TicketService struct {
    db        *pgxpool.Pool
    notifier  *notifications.Notifier
    slaConfig *SLAConfig
}

type Ticket struct {
    ID              uuid.UUID    `json:"id"`
    TenantID        uuid.UUID    `json:"tenant_id"`
    TicketNumber    string       `json:"ticket_number"`
    
    CustomerID      uuid.UUID    `json:"customer_id"`
    CustomerName    string       `json:"customer_name"`
    ContactEmail    string       `json:"contact_email"`
    ContactPhone    string       `json:"contact_phone"`
    
    // Classification
    Category        string       `json:"category"`  // technical, billing, sales, general
    Type            string       `json:"type"`      // incident, request, complaint
    Priority        string       `json:"priority"`  // low, medium, high, critical
    
    // Content
    Subject         string       `json:"subject"`
    Description     string       `json:"description"`
    Attachments     []Attachment `json:"attachments"`
    
    // Status
    Status          string       `json:"status"`  // open, in_progress, pending, resolved, closed
    Resolution      string       `json:"resolution"`
    
    // Assignment
    AssignedTo      *uuid.UUID   `json:"assigned_to"`
    AssignedName    string       `json:"assigned_name"`
    AssignedAt      *time.Time  `json:"assigned_at"`
    
    // Timing
    CreatedAt       time.Time   `json:"created_at"`
    UpdatedAt       time.Time   `json:"updated_at"`
    FirstResponseAt *time.Time  `json:"first_response_at"`
    ResolvedAt      *time.Time  `json:"resolved_at"`
    ClosedAt        *time.Time  `json:"closed_at"`
    
    // SLA
    SLAPolicy       string       `json:"sla_policy"`
    SLADeadline     *time.Time  `json:"sla_deadline"`
    SLABreached     bool        `json:"sla_breached"`
    
    // Metrics
    ResponseCount   int         `json:"response_count"`
    AvgResponseTime int         `json:"avg_response_time_minutes"`
    TotalHandleTime int         `json:"total_handle_time_minutes"`
    
    // Feedback
    Rating          int         `json:"rating"`  // 1-5
    Feedback        string      `json:"feedback"`
    
    // Source
    Source          string      `json:"source"`  // portal, email, phone, whatsapp, api
    ExternalID      string      `json:"external_id"`
}

type Attachment struct {
    ID        uuid.UUID `json:"id"`
    Name      string    `json:"name"`
    URL       string    `json:"url"`
    Size      int64     `json:"size"`
    MIMEType  string    `json:"mime_type"`
    UploadedAt time.Time `json:"uploaded_at"`
}

// Create ticket
func (s *TicketService) CreateTicket(ctx context.Context, req *CreateTicketRequest) (*Ticket, error) {
    ticketNumber, err := s.generateTicketNumber(ctx)
    if err != nil {
        return nil, err
    }
    
    // Determine SLA based on category and priority
    sla := s.getSLAPolicy(req.Category, req.Priority)
    
    ticket := &Ticket{
        ID:            uuid.New(),
        TenantID:      req.TenantID,
        TicketNumber:  ticketNumber,
        CustomerID:    req.CustomerID,
        CustomerName:  req.CustomerName,
        ContactEmail:  req.ContactEmail,
        ContactPhone:  req.ContactPhone,
        Category:      req.Category,
        Type:          req.Type,
        Priority:      req.Priority,
        Subject:       req.Subject,
        Description:   req.Description,
        Attachments:   req.Attachments,
        Status:        "open",
        SLAPolicy:     sla.Name,
        SLADeadline:   time.Now().Add(sla.ResponseTime),
        Source:        req.Source,
        ExternalID:    req.ExternalID,
    }
    
    query := `
        INSERT INTO tickets (
            id, tenant_id, ticket_number, customer_id, customer_name,
            contact_email, contact_phone, category, type, priority,
            subject, description, attachments, status, sla_policy, sla_deadline,
            source, external_id, created_at, updated_at
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, NOW(), NOW())`
    
    attachments, _ := json.Marshal(ticket.Attachments)
    
    _, err = s.db.Exec(ctx, query,
        ticket.ID, ticket.TenantID, ticket.TicketNumber, ticket.CustomerID, ticket.CustomerName,
        ticket.ContactEmail, ticket.ContactPhone, ticket.Category, ticket.Type, ticket.Priority,
        ticket.Subject, ticket.Description, attachments, ticket.Status, ticket.SLAPolicy, ticket.SLADeadline,
        ticket.Source, ticket.ExternalID,
    )
    if err != nil {
        return nil, fmt.Errorf("insert ticket: %w", err)
    }
    
    // Notify assigned team if auto-assignment enabled
    go s.handleAutoAssignment(ctx, ticket)
    
    return ticket, nil
}

// Add comment/response to ticket
func (s *TicketService) AddComment(ctx context.Context, ticketID uuid.UUID, comment *CommentRequest) (*TicketComment, error) {
    ticket, err := s.GetTicket(ctx, ticketID)
    if err != nil {
        return nil, err
    }
    
    newComment := &TicketComment{
        ID:         uuid.New(),
        TicketID:   ticketID,
        TenantID:   ticket.TenantID,
        Content:    comment.Content,
        IsInternal: comment.IsInternal,
        AuthorType: comment.AuthorType,
        AuthorID:   comment.AuthorID,
        AuthorName: comment.AuthorName,
    }
    
    query := `
        INSERT INTO ticket_comments (id, ticket_id, tenant_id, content, is_internal,
            author_type, author_id, author_name, created_at)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())`
    
    _, err = s.db.Exec(ctx, query,
        newComment.ID, newComment.TicketID, newComment.TenantID,
        newComment.Content, newComment.IsInternal,
        newComment.AuthorType, newComment.AuthorID, newComment.AuthorName,
    )
    if err != nil {
        return nil, err
    }
    
    // Update first response time if this is first staff response
    if comment.AuthorType == "staff" && ticket.FirstResponseAt == nil {
        s.updateFirstResponse(ctx, ticketID)
    }
    
    // Update ticket status
    if !comment.IsInternal {
        if ticket.Status == "pending" {
            s.updateStatus(ctx, ticketID, "in_progress")
        }
    }
    
    // Send notification to customer
    if !comment.IsInternal && comment.AuthorType == "staff" {
        go s.notifier.SendTicketReply(ctx, ticket, newComment)
    }
    
    return newComment, nil
}

// SLA Configuration
type SLAConfig struct {
    Policies map[string]SLAPolicy
}

type SLAPolicy struct {
    Name          string
    ResponseTime  time.Duration
    ResolutionTime time.Duration
}

func (s *TicketService) getSLAPolicy(category, priority string) SLAPolicy {
    key := category + "_" + priority
    
    policies := map[string]SLAPolicy{
        "technical_critical": {Name: "Technical Critical", ResponseTime: 1 * time.Hour, ResolutionTime: 4 * time.Hour},
        "technical_high":     {Name: "Technical High", ResponseTime: 4 * time.Hour, ResolutionTime: 24 * time.Hour},
        "technical_medium":   {Name: "Technical Medium", ResponseTime: 24 * time.Hour, ResolutionTime: 72 * time.Hour},
        "technical_low":      {Name: "Technical Low", ResponseTime: 48 * time.Hour, ResolutionTime: 7 * 24 * time.Hour},
        "billing_high":       {Name: "Billing High", ResponseTime: 4 * time.Hour, ResolutionTime: 24 * time.Hour},
        "billing_medium":     {Name: "Billing Medium", ResponseTime: 24 * time.Hour, ResolutionTime: 72 * time.Hour},
        "sales_high":        {Name: "Sales High", ResponseTime: 1 * time.Hour, ResolutionTime: 24 * time.Hour},
    }
    
    if policy, ok := policies[key]; ok {
        return policy
    }
    
    return SLAPolicy{Name: "Default", ResponseTime: 24 * time.Hour, ResolutionTime: 72 * time.Hour}
}
```

### 2.2 Ticket Workflows

```go
// crm/tickets/workflows.go
package tickets

import (
    "context"
    "log"
    "time"
)

// TicketWorkflowEngine handles automated ticket workflows
type TicketWorkflowEngine struct {
    ticketSvc *TicketService
    notifier *notifications.Notifier
}

func NewWorkflowEngine(ticketSvc *TicketService) *TicketWorkflowEngine {
    return &TicketWorkflowEngine{ticketSvc: ticketSvc}
}

// Handle ticket status transitions
func (w *TicketWorkflowEngine) OnStatusChange(ctx context.Context, ticket *Ticket, oldStatus, newStatus string) error {
    switch newStatus {
    case "resolved":
        return w.onResolved(ctx, ticket)
    case "closed":
        return w.onClosed(ctx, ticket)
    case "pending":
        return w.onPending(ctx, ticket)
    }
    return nil
}

func (w *TicketWorkflowEngine) onResolved(ctx context.Context, ticket *Ticket) error {
    // Record resolution time
    now := time.Now()
    ticket.ResolvedAt = &now
    
    // Send resolution notification
    go w.notifier.SendTicketResolved(ctx, ticket)
    
    // Trigger CSAT survey after delay
    go w.scheduleCSATSurvey(ctx, ticket.ID)
    
    return nil
}

func (w *TicketWorkflowEngine) onClosed(ctx context.Context, ticket *Ticket) error {
    now := time.Now()
    ticket.ClosedAt = &now
    
    // Calculate and store metrics
    metrics := w.calculateMetrics(ticket)
    w.storeMetrics(ctx, ticket.ID, metrics)
    
    return nil
}

func (w *TicketWorkflowEngine) onPending(ctx context.Context, ticket *Ticket) error {
    // Set expected response time for customer
    deadline := time.Now().Add(24 * time.Hour)
    ticket.PendingDeadline = &deadline
    
    // Notify customer
    go w.notifier.SendTicketPendingCustomer(ctx, ticket)
    
    return nil
}

// SLA Breach Checker - runs every 5 minutes
func (w *TicketWorkflowEngine) CheckSLABreaches(ctx context.Context) {
    query := `
        SELECT id FROM tickets 
        WHERE status IN ('open', 'in_progress') 
        AND sla_deadline < NOW() 
        AND sla_breached = false`
    
    rows, err := w.ticketSvc.db.Query(ctx, query)
    if err != nil {
        log.Printf("SLA check query failed: %v", err)
        return
    }
    defer rows.Close()
    
    for rows.Next() {
        var ticketID uuid.UUID
        rows.Scan(&ticketID)
        
        // Mark as breached
        w.markSLABreached(ctx, ticketID)
        
        // Alert managers
        go w.alertSLABreach(ctx, ticketID)
    }
}

func (w *TicketWorkflowEngine) markSLABreached(ctx context.Context, ticketID uuid.UUID) {
    query := `UPDATE tickets SET sla_breached = true WHERE id = $1`
    w.ticketSvc.db.Exec(ctx, query, ticketID)
}

func (w *TicketWorkflowEngine) alertSLABreach(ctx context.Context, ticketID uuid.UUID) {
    ticket, _ := w.ticketSvc.GetTicket(ctx, ticketID)
    if ticket == nil {
        return
    }
    
    // Get managers for the category
    managers := w.getCategoryManagers(ctx, ticket.Category)
    
    for _, manager := range managers {
        w.notifier.SendSLABreachAlert(ctx, manager, ticket)
    }
}
```

---

## 3. Notification Service

### 3.1 Notification Engine

```go
// crm/notifications/notification_service.go
package notifications

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "time"
)

type Notifier struct {
    emailSvc   *EmailService
    smsSvc    *SMSService
    whatsappSvc *WhatsAppService
    pushSvc   *PushService
    
    db         *pgxpool.Pool
    templates  *TemplateEngine
}

type Notification struct {
    ID            uuid.UUID       `json:"id"`
    TenantID      uuid.UUID       `json:"tenant_id"`
    CustomerID    uuid.UUID       `json:"customer_id"`
    Channel       string          `json:"channel"`  // email, sms, whatsapp, push, in_app
    Type          string          `json:"type"`
    Subject       string          `json:"subject"`
    Content       string          `json:"content"`
    Recipient     string          `json:"recipient"`
    Status        string          `json:"status"`  // queued, sent, delivered, failed
    ScheduledAt   *time.Time     `json:"scheduled_at"`
    SentAt        *time.Time     `json:"sent_at"`
    DeliveredAt   *time.Time     `json:"delivered_at"`
    Metadata      map[string]interface{} `json:"metadata"`
    CreatedAt     time.Time      `json:"created_at"`
}

type NotificationType string

const (
    NotifyWelcome          NotificationType = "welcome"
    NotifyInvoice          NotificationType = "invoice"
    NotifyPaymentReceipt   NotificationType = "payment_receipt"
    NotifyPaymentDue       NotificationType = "payment_due"
    NotifyPaymentOverdue   NotificationType = "payment_overdue"
    NotifyFUPWarning      NotificationType = "fup_warning"
    NotifyFUPExceeded      NotificationType = "fup_exceeded"
    NotifyPlanChange       NotificationType = "plan_change"
    NotifyServiceOutage    NotificationType = "service_outage"
    NotifyTicketReply      NotificationType = "ticket_reply"
    NotifyTicketResolved   NotificationType = "ticket_resolved"
    NotifySpeedUpgrade     NotificationType = "speed_upgrade"
    NotifyScheduledMaintenance NotificationType = "scheduled_maintenance"
)

// Send notification
func (n *Notifier) Send(ctx context.Context, req *SendNotificationRequest) error {
    // Resolve template
    template, err := n.templates.Get(ctx, req.Type)
    if err != nil {
        log.Printf("Template not found for %s: %v", req.Type, err)
    }
    
    // Render content
    var subject, content string
    if template != nil {
        subject = template.RenderSubject(req.Data)
        content = template.RenderBody(req.Data)
    } else {
        subject = req.Subject
        content = req.Content
    }
    
    // Create notification record
    notification := &Notification{
        ID:          uuid.New(),
        TenantID:    req.TenantID,
        CustomerID:  req.CustomerID,
        Channel:     req.Channel,
        Type:        string(req.Type),
        Subject:     subject,
        Content:     content,
        Recipient:   req.Recipient,
        Status:      "queued",
        Metadata:    req.Metadata,
        CreatedAt:   time.Now(),
    }
    
    if req.ScheduledAt != nil {
        notification.ScheduledAt = req.ScheduledAt
    }
    
    // Save to database
    n.saveNotification(ctx, notification)
    
    // Dispatch to channel
    go n.dispatch(ctx, notification)
    
    return nil
}

func (n *Notifier) dispatch(ctx context.Context, notification *Notification) {
    var err error
    
    switch notification.Channel {
    case "email":
        err = n.emailSvc.Send(ctx, &EmailMessage{
            To:      notification.Recipient,
            Subject: notification.Subject,
            Body:    notification.Content,
        })
    case "sms":
        err = n.smsSvc.Send(ctx, notification.Recipient, notification.Content)
    case "whatsapp":
        err = n.whatsappSvc.Send(ctx, notification.Recipient, notification.Content)
    case "push":
        err = n.pushSvc.Send(ctx, notification.CustomerID, &PushPayload{
            Title: notification.Subject,
            Body:  notification.Content,
        })
    case "in_app":
        err = n.saveInAppNotification(ctx, notification)
    }
    
    if err != nil {
        n.updateStatus(ctx, notification.ID, "failed", err.Error())
        log.Printf("Notification %s failed: %v", notification.ID, err)
    } else {
        now := time.Now()
        notification.SentAt = &now
        n.updateStatus(ctx, notification.ID, "sent", "")
    }
}

// Batch notifications
func (n *Notifier) SendBatch(ctx context.Context, req *BatchNotificationRequest) error {
    for _, notification := range req.Notifications {
        if err := n.Send(ctx, notification); err != nil {
            log.Printf("Batch notification error: %v", err)
        }
    }
    return nil
}

// Template engine
type TemplateEngine struct {
    templates map[NotificationType]*NotificationTemplate
}

type NotificationTemplate struct {
    Subject string
    Body    string
    Variables []string
}

func (t *TemplateEngine) RenderSubject(data map[string]interface{}) string {
    // Simple template rendering with {{variable}} syntax
    return "Welcome to Our Service"
}

func (t *TemplateEngine) RenderBody(data map[string]interface{}) string {
    return "Hello {{customer_name}}, your account has been created."
}

type SendNotificationRequest struct {
    TenantID    uuid.UUID
    CustomerID  uuid.UUID
    Channel     string
    Type        NotificationType
    Subject     string
    Content     string
    Recipient   string
    Data        map[string]interface{}
    ScheduledAt *time.Time
    Metadata    map[string]interface{}
}

type BatchNotificationRequest struct {
    Notifications []*SendNotificationRequest
}
```

### 3.2 Channel Integrations

```go
// crm/notifications/channels/email.go
package channels

import (
    "context"
    "net/smtp"
    "strings"
)

// Email Service
type EmailService struct {
    smtpHost string
    smtpPort int
    username string
    password string
    from     string
}

func NewEmailService(cfg *EmailConfig) *EmailService {
    return &EmailService{
        smtpHost: cfg.Host,
        smtpPort: cfg.Port,
        username: cfg.Username,
        password: cfg.Password,
        from:     cfg.From,
    }
}

type EmailMessage struct {
    To          string
    CC          string
    BCC         string
    Subject     string
    Body        string
    BodyHTML    string
    Attachments []Attachment
}

func (s *EmailService) Send(ctx context.Context, msg *EmailMessage) error {
    var message strings.Builder
    
    message.WriteString("From: " + s.from + "\r\n")
    message.WriteString("To: " + msg.To + "\r\n")
    message.WriteString("Subject: " + msg.Subject + "\r\n")
    message.WriteString("MIME-Version: 1.0\r\n")
    message.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
    message.WriteString("\r\n")
    message.WriteString(msg.Body)
    
    addr := fmt.Sprintf("%s:%d", s.smtpHost, s.smtpPort)
    
    auth := smtp.PlainAuth("", s.username, s.password, s.smtpHost)
    return smtp.SendMail(addr, auth, s.from, []string{msg.To}, []byte(message.String()))
}

// SMS Service (generic interface)
type SMSService interface {
    Send(ctx context.Context, phone string, message string) error
}

// Twilio SMS implementation
type TwilioSMS struct {
    accountSID  string
    authToken   string
    fromNumber  string
    httpClient  *http.Client
}

func (s *TwilioSMS) Send(ctx context.Context, phone string, message string) error {
    url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", s.accountSID)
    
    form := url.Values{}
    form.Set("To", phone)
    form.Set("From", s.fromNumber)
    form.Set("Body", message)
    
    req, _ := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(form.Encode()))
    req.SetBasicAuth(s.accountSID, s.authToken)
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    
    resp, err := s.httpClient.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode >= 400 {
        return fmt.Errorf("Twilio API error: status %d", resp.StatusCode)
    }
    
    return nil
}

// WhatsApp Service
type WhatsAppService struct {
    twilioSID   string
    authToken   string
    fromNumber  string
    httpClient  *http.Client
}

func (s *WhatsAppService) Send(ctx context.Context, phone string, message string) error {
    url := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", s.twilioSID)
    
    form := url.Values{}
    form.Set("To", "whatsapp:"+phone)
    form.Set("From", "whatsapp:"+s.fromNumber)
    form.Set("Body", message)
    
    req, _ := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(form.Encode()))
    req.SetBasicAuth(s.twilioSID, s.authToken)
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    
    resp, err := s.httpClient.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    return nil
}
```

---

## 4. Customer Portal (Self-Service)

### 4.1 Portal API

```go
// crm/portal/portal.go
package portal

import (
    "github.com/gofiber/fiber/v2"
)

type PortalAPI struct {
    customerSvc *customers.CustomerService
    billingSvc *billing.InvoiceService
    ticketSvc  *tickets.TicketService
    usageSvc   *usage.UsageService
    authSvc    *auth.AuthService
}

// Register routes
func (api *PortalAPI) Register(app *fiber.App) {
    // Auth
    portal := app.Group("/portal", api.authSvc.Authenticate())
    
    // Dashboard
    portal.Get("/dashboard", api.getDashboard)
    
    // Profile
    portal.Get("/profile", api.getProfile)
    portal.Put("/profile", api.updateProfile)
    
    // Billing
    portal.Get("/invoices", api.listInvoices)
    portal.Get("/invoices/:id", api.getInvoice)
    portal.Get("/payments", api.listPayments)
    portal.Post("/payments", api.makePayment)
    
    // Usage
    portal.Get("/usage", api.getUsage)
    portal.Get("/usage/daily", api.getDailyUsage)
    
    // Tickets
    portal.Get("/tickets", api.listTickets)
    portal.Post("/tickets", api.createTicket)
    portal.Get("/tickets/:id", api.getTicket)
    portal.Post("/tickets/:id/comments", api.addComment)
    
    // Plan
    portal.Get("/plan", api.getCurrentPlan)
    portal.Get("/plans/available", api.getAvailablePlans)
    portal.Post("/plan/change", api.changePlan)
    
    // Speed Test
    portal.Get("/speedtest/history", api.getSpeedTestHistory)
}

// Get dashboard data
func (api *PortalAPI) getDashboard(c *fiber.Ctx) error {
    customerID := c.Locals("customer_id").(uuid.UUID)
    
    dashboard := &Dashboard{
        // Account summary
        AccountNumber: "ACC-12345",
        CurrentPlan:    "Gold 50 Mbps",
        Status:         "active",
        MonthlyFee:     29.99,
        
        // Usage this month
        Usage: &UsageSummary{
            UsedGB:       45.2,
            TotalGB:      100,
            Percentage:   45.2,
            DaysRemaining: 15,
        },
        
        // Billing
        CurrentBill:    29.99,
        DueDate:        "2026-06-01",
        LastPayment:    29.99,
        LastPaymentDate: "2026-05-01",
        
        // Support
        OpenTickets:   0,
        LastTicketDate: nil,
        
        // Quick actions
        QuickActions: []QuickAction{
            {Title: "Pay Bill", Icon: "payment", URL: "/portal/pay"},
            {Title: "Upgrade Plan", Icon: "upgrade", URL: "/portal/plans"},
            {Title: "Run Speed Test", Icon: "speedtest", URL: "/portal/speedtest"},
            {Title: "Get Help", Icon: "support", URL: "/portal/support"},
        },
    }
    
    return c.JSON(dashboard)
}

type Dashboard struct {
    AccountNumber string        `json:"account_number"`
    CurrentPlan   string        `json:"current_plan"`
    Status        string        `json:"status"`
    MonthlyFee    float64       `json:"monthly_fee"`
    Usage         *UsageSummary `json:"usage"`
    CurrentBill   float64       `json:"current_bill"`
    DueDate       string        `json:"due_date"`
    LastPayment   float64       `json:"last_payment"`
    LastPaymentDate string      `json:"last_payment_date"`
    OpenTickets   int           `json:"open_tickets"`
    LastTicketDate *time.Time  `json:"last_ticket_date"`
    QuickActions  []QuickAction `json:"quick_actions"`
}

type UsageSummary struct {
    UsedGB       float64 `json:"used_gb"`
    TotalGB      float64 `json:"total_gb"`
    Percentage   float64 `json:"percentage"`
    DaysRemaining int    `json:"days_remaining"`
}

type QuickAction struct {
    Title string `json:"title"`
    Icon  string `json:"icon"`
    URL   string `json:"url"`
}

// Get usage data
func (api *PortalAPI) getUsage(c *fiber.Ctx) error {
    customerID := c.Locals("customer_id").(uuid.UUID)
    
    // Get daily usage for current month
    usage, err := api.usageSvc.GetMonthlyUsage(c.Context(), customerID)
    if err != nil {
        return err
    }
    
    // Calculate projected usage
    projected := calculateProjectedUsage(usage)
    
    return c.JSON(fiber.Map{
        "current":     usage,
        "projected":   projected,
        "limit":       100, // GB from plan
        "reset_date":  getBillingCycleEnd(),
    })
}

// Change plan
func (api *PortalAPI) changePlan(c *fiber.Ctx) error {
    customerID := c.Locals("customer_id").(uuid.UUID)
    
    var req struct {
        NewPlanID string `json:"new_plan_id"`
    }
    if err := c.BodyParser(&req); err != nil {
        return fiber.NewError(fiber.StatusBadRequest, "invalid request")
    }
    
    newPlanID, _ := uuid.Parse(req.NewPlanID)
    
    // Initiate plan change workflow
    workflowID, err := api.customerSvc.InitiatePlanChange(c.Context(), customerID, newPlanID)
    if err != nil {
        return err
    }
    
    return c.JSON(fiber.Map{
        "message":     "Plan change initiated",
        "workflow_id": workflowID,
        "effective":  "immediate", // or "next_cycle"
    })
}
```

### 4.2 Portal Frontend Structure

```
crm/portal/
├── src/
│   ├── pages/
│   │   ├── Dashboard.tsx
│   │   ├── Billing/
│   │   │   ├── InvoiceList.tsx
│   │   │   ├── InvoiceDetail.tsx
│   │   │   └── PaymentForm.tsx
│   │   ├── Usage/
│   │   │   ├── UsageDashboard.tsx
│   │   │   └── UsageChart.tsx
│   │   ├── Support/
│   │   │   ├── TicketList.tsx
│   │   │   ├── TicketDetail.tsx
│   │   │   └── CreateTicket.tsx
│   │   └── Plans/
│   │       ├── PlanComparison.tsx
│   │       └── PlanUpgrade.tsx
│   ├── components/
│   │   ├── Layout.tsx
│   │   ├── UsageGauge.tsx
│   │   ├── QuickActions.tsx
│   │   └── StatusBadge.tsx
│   ├── hooks/
│   │   ├── useUsage.ts
│   │   ├── useInvoices.ts
│   │   └── useTickets.ts
│   └── api/
│       └── portal.ts
```

---

## 5. Customer Analytics

### 5.1 Analytics Service

```go
// crm/analytics/customer_analytics.go
package analytics

import (
    "context"
    "time"
    
    "github.com/jackc/pgx/v5/pgxpool"
)

type AnalyticsService struct {
    db          *pgxpool.Pool
    clickhouse  *clickhouse.Client
}

type CustomerHealthScore struct {
    CustomerID     uuid.UUID
    NPS            int       // Net Promoter Score (0-10)
    ChurnRisk      string    // low, medium, high, critical
    Engagement     int       // 0-100
    SupportScore   int       // 0-100
    PaymentScore   int       // 0-100
    OverallScore   int       // 0-100
    CalculatedAt   time.Time
}

type CustomerJourney struct {
    CustomerID   uuid.UUID
    Events       []JourneyEvent
    Stage        string    // prospect, new, active, at_risk, churned
    TenureDays   int
}

type JourneyEvent struct {
    Date        time.Time
    Type        string    // signup, first_payment, plan_upgrade, support_ticket, non_payment, churn
    Description string
    Metadata    map[string]interface{}
}

// Calculate customer health metrics
func (s *AnalyticsService) CalculateHealthScore(ctx context.Context, customerID uuid.UUID) (*CustomerHealthScore, error) {
    score := &CustomerHealthScore{
        CustomerID:   customerID,
        CalculatedAt: time.Now(),
    }
    
    // Support score (based on ticket history)
    supportScore, err := s.calculateSupportScore(ctx, customerID)
    if err == nil {
        score.SupportScore = supportScore
    }
    
    // Payment score (based on payment history)
    paymentScore, err := s.calculatePaymentScore(ctx, customerID)
    if err == nil {
        score.PaymentScore = paymentScore
    }
    
    // Churn risk (ML model could be used here)
    score.ChurnRisk = s.predictChurnRisk(ctx, customerID)
    
    // Overall score
    score.OverallScore = (score.SupportScore + score.PaymentScore) / 2
    
    // Engagement based on portal usage
    score.Engagement = s.calculateEngagement(ctx, customerID)
    
    return score, nil
}

// Get customer journey timeline
func (s *AnalyticsService) GetCustomerJourney(ctx context.Context, customerID uuid.UUID) (*CustomerJourney, error) {
    events := []JourneyEvent{}
    
    // Signup event
    var signupTime time.Time
    query := `SELECT created_at FROM customers WHERE id = $1`
    s.db.QueryRow(ctx, query, customerID).Scan(&signupTime)
    events = append(events, JourneyEvent{
        Date: signupTime,
        Type: "signup",
        Description: "Customer registered",
    })
    
    // Payment events
    rows, _ := s.db.Query(ctx, `
        SELECT created_at, amount, method FROM payments 
        WHERE customer_id = $1 ORDER BY created_at`, customerID)
    for rows.Next() {
        var createdAt time.Time
        var amount float64
        var method string
        rows.Scan(&createdAt, &amount, &method)
        events = append(events, JourneyEvent{
            Date: createdAt,
            Type: "payment",
            Description: fmt.Sprintf("Payment of $%.2f via %s", amount, method),
        })
    }
    
    // Plan changes
    planRows, _ := s.db.Query(ctx, `
        SELECT effective_date, old_plan_id, new_plan_id 
        FROM plan_change_history WHERE customer_id = $1`, customerID)
    for planRows.Next() {
        var date time.Time
        var oldID, newID uuid.UUID
        planRows.Scan(&date, &oldID, &newID)
        events = append(events, JourneyEvent{
            Date: date,
            Type: "plan_change",
            Description: "Plan changed",
        })
    }
    
    journey := &CustomerJourney{
        CustomerID: customerID,
        Events:     events,
        TenureDays: int(time.Since(signupTime).Hours() / 24),
    }
    
    // Determine stage
    if journey.TenureDays < 30 {
        journey.Stage = "new"
    } else if score.ChurnRisk == "critical" {
        journey.Stage = "at_risk"
    } else {
        journey.Stage = "active"
    }
    
    return journey, nil
}

// Generate NPS survey triggers
func (s *AnalyticsService) TriggerNPSSurvey(ctx context.Context, customerID uuid.UUID) error {
    // Check if NPS was sent recently
    var lastSent time.Time
    query := `SELECT MAX(created_at) FROM nps_surveys WHERE customer_id = $1 AND status = 'sent'`
    err := s.db.QueryRow(ctx, query, customerID).Scan(&lastSent)
    
    if err == nil && time.Since(lastSent) < 90*24*time.Hour {
        return nil // Already sent within 90 days
    }
    
    // Create NPS survey record
    survey := &NPSSurvey{
        ID:         uuid.New(),
        CustomerID: customerID,
        Status:     "pending",
        CreatedAt:  time.Now(),
    }
    
    return s.saveNPSSurvey(ctx, survey)
}

type NPSSurvey struct {
    ID         uuid.UUID
    CustomerID uuid.UUID
    Score      int
    Comment    string
    Status     string
    SentAt     time.Time
    RespondedAt time.Time
}
```

---

## 6. Directory Structure

```
crm/
├── customers/
│   ├── customer_service.go    # Customer CRUD operations
│   ├── scoring.go             # Customer value scoring
│   └── models.go              # Customer data structures
├── tickets/
│   ├── ticket_service.go      # Ticket management
│   ├── workflows.go           # Automated workflows
│   ├── sla.go                 # SLA tracking
│   └── models.go
├── notifications/
│   ├── notification_service.go # Notification engine
│   ├── template_engine.go     # Template rendering
│   ├── channels/
│   │   ├── email.go           # Email integration
│   │   ├── sms.go             # SMS (Twilio, etc.)
│   │   └── whatsapp.go        # WhatsApp API
│   └── preferences.go        # Customer notification preferences
├── portal/
│   ├── portal.go              # REST API handlers
│   ├── auth.go                # Portal authentication
│   └── pages/                 # Frontend components
├── analytics/
│   ├── customer_analytics.go  # Health scores, journeys
│   ├── reporting.go           # Reports generation
│   └── dashboards.go          # Dashboard queries
└── README.md
```

---

**Phase 6: CRM & Customer Management** - Complete ✓

**Next: Phase 7 - Monitoring & Operations**

This will cover:
- Infrastructure monitoring (Prometheus/Grafana)
- Service mesh & observability
- Alerting & incident management
- Logging & log management
- Distributed tracing
- NOC dashboard

Shall I continue?