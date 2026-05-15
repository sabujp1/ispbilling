# Phase 7: Monitoring & Operations

## Overview

Phase 7 establishes comprehensive monitoring, observability, and operations infrastructure for the ISP OSS/BSS platform. This includes infrastructure monitoring, service mesh observability, alerting systems, centralized logging, distributed tracing, and a Network Operations Center (NOC) dashboard for real-time monitoring.

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────────────┐
│                         MONITORING & OPERATIONS ARCHITECTURE                       │
├─────────────────────────────────────────────────────────────────────────────────────┤
│                                                                                     │
│  ┌─────────────────────────────────────────────────────────────────────────────┐   │
│  │                           NOC DASHBOARD                                      │   │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐                 │   │
│  │  │   Network       │  │   Service      │  │   Business      │                 │   │
│  │  │   Operations   │  │   Health        │  │   Metrics      │                 │   │
│  │  └────────────────┘  └────────────────┘  └────────────────┘                 │   │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐                 │   │
│  │  │   Alerts &      │  │   Ticket       │  │   Customer      │                 │   │
│  │  │   Incidents     │  │   Queue        │  │   Experience   │                 │   │
│  │  └────────────────┘  └────────────────┘  └────────────────┘                 │   │
│  └─────────────────────────────────────────────────────────────────────────────┘   │
│                                                                                     │
│  ┌─────────────────────────────────────────────────────────────────────────────┐   │
│  │                         DATA PIPELINE                                        │   │
│  │                                                                               │   │
│  │  ┌────────────────────────────────────────────────────────────────────────┐  │   │
│  │  │                    METRICS COLLECTION                                  │  │   │
│  │  │   Prometheus ──► Alertmanager ──► Grafana                            │  │   │
│  │  └────────────────────────────────────────────────────────────────────────┘  │   │
│  │                                                                               │   │
│  │  ┌────────────────────────────────────────────────────────────────────────┐  │   │
│  │  │                    LOG AGGREGATION                                   │  │   │
│  │  │   Applications ──► Fluentd ──► Elasticsearch ──► Kibana            │  │   │
│  │  └────────────────────────────────────────────────────────────────────────┘  │   │
│  │                                                                               │   │
│  │  ┌────────────────────────────────────────────────────────────────────────┐  │   │
│  │  │                    TRACES COLLECTION                                │  │   │
│  │  │   Services ──► OpenTelemetry ──► Jaeger                             │  │   │
│  │  └────────────────────────────────────────────────────────────────────────┘  │   │
│  └─────────────────────────────────────────────────────────────────────────────┘   │
│                                                                                     │
│  ┌─────────────────────────────────────────────────────────────────────────────┐   │
│  │                         ALERTING ENGINE                                      │   │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐                 │   │
│  │  │   PagerDuty    │  │   Slack         │  │   SMS/Email     │                 │   │
│  │  │   Integration │  │   Notification │  │   Alert        │                 │   │
│  │  └────────────────┘  └────────────────┘  └────────────────┘                 │   │
│  └─────────────────────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────────────────────┘
```

---

## 1. Infrastructure Monitoring

### 1.1 Prometheus Configuration

```yaml
# monitoring/prometheus/prometheus.yml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

alerting:
  alertmanagers:
    - static_configs:
        - targets:
          - alertmanager:9093

rule_files:
  - "rules/*.yml"

scrape_configs:
  # API Gateway
  - job_name: 'api-gateway'
    kubernetes_sd_configs:
      - role: pod
        namespaces:
          names: ['isp-platform']
    relabel_configs:
      - source_labels: [__meta_kubernetes_pod_label_app]
        action: keep
        regex: api-gateway

  # Billing Service
  - job_name: 'billing-service'
    static_configs:
      - targets: ['billing-service:9090']
    metrics_path: /metrics

  # Network Automation
  - job_name: 'network-automation'
    static_configs:
      - targets: ['network-automation:9090']

  # Customer Portal
  - job_name: 'customer-portal'
    static_configs:
      - targets: ['portal:9090']

  # PostgreSQL Exporter
  - job_name: 'postgres'
    static_configs:
      - targets: ['postgres-exporter:9187']

  # Redis Exporter
  - job_name: 'redis'
    static_configs:
      - targets: ['redis-exporter:9121']

  # Kafka Exporter
  - job_name: 'kafka'
    static_configs:
      - targets: ['kafka-exporter:9308']

  # Node Exporter (System Metrics)
  - job_name: 'node'
    static_configs:
      - targets: ['node-exporter:9100']
```

### 1.2 Alert Rules

```yaml
# monitoring/prometheus/rules/infrastructure.yml
groups:
  - name: infrastructure
    rules:
    # High CPU Usage
    - alert: HighCPUUsage
      expr: cpu_usage_percent > 80
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "High CPU usage on {{ $labels.instance }}"
        description: "CPU usage is above 80% for 5 minutes"

    - alert: CriticalCPUUsage
      expr: cpu_usage_percent > 95
      for: 2m
      labels:
        severity: critical
      annotations:
        summary: "Critical CPU usage on {{ $labels.instance }}"
        description: "CPU usage is above 95% for 2 minutes"

    # Memory Alerts
    - alert: HighMemoryUsage
      expr: memory_usage_percent > 85
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "High memory usage on {{ $labels.instance }}"
        description: "Memory usage is above 85%"

    - alert: MemoryPressure
      expr: memory_usage_percent > 95
      for: 1m
      labels:
        severity: critical
      annotations:
        summary: "Memory pressure on {{ $labels.instance }}"
        description: "Memory usage is above 95%, risk of OOM"

    # Disk Space
    - alert: LowDiskSpace
      expr: disk_free_percent < 20
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Low disk space on {{ $labels.instance }}"
        description: "Disk space is below 20%"

    - alert: CriticalDiskSpace
      expr: disk_free_percent < 10
      for: 1m
      labels:
        severity: critical
      annotations:
        summary: "Critical disk space on {{ $labels.instance }}"
        description: "Disk space is below 10%, immediate action required"

    # Network Connectivity
    - alert: ServiceDown
      expr: up{job="api-gateway"} == 0
      for: 30s
      labels:
        severity: critical
      annotations:
        summary: "Service {{ $labels.job }} is down"
        description: "Service has been down for 30 seconds"

  - name: database
    rules:
    # PostgreSQL Connection Pool
    - alert: PostgreSQLConnectionsHigh
      expr: pg_pool_available_connections / pg_pool_total_connections < 0.1
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "PostgreSQL connection pool running low"
        description: "Less than 10% connections available"

    - alert: PostgreSQLReplicationLag
      expr: pg_replication_lag_seconds > 30
      for: 2m
      labels:
        severity: critical
      annotations:
        summary: "PostgreSQL replication lag detected"
        description: "Replication lag is above 30 seconds"

    - alert: PostgreSQLLongQueries
      expr: pg_stat_activity_count{datname="isp_billing"} > 10
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Multiple long-running queries in PostgreSQL"
        description: "More than 10 queries running for over 5 minutes"

  - name: kafka
    rules:
    - alert: KafkaConsumerLag
      expr: kafka_consumer_lag_messages > 10000
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Kafka consumer lag for {{ $labels.consumer_group }}"
        description: "Consumer group is behind by {{ $value }} messages"

    - alert: KafkaUnderReplicatedPartitions
      expr: kafka_server_replica_manager_count_value{type="UnderReplicatedPartitions"} > 0
      for: 1m
      labels:
        severity: critical
      annotations:
        summary: "Kafka under-replicated partitions"
        description: "There are under-replicated partitions in Kafka cluster"

    - alert: KafkaDiskSpaceLow
      expr: kafka_disk_free_bytes < 10737418240  # 10GB
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Kafka broker {{ $labels broker }} disk space low"
        description: "Available disk space is below 10GB"
```

### 1.3 Service Metrics

```go
// monitoring/service_metrics.go
package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

var (
    // HTTP metrics
    HTTPRequestsTotal = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "http_requests_total",
            Help: "Total number of HTTP requests",
        },
        []string{"method", "endpoint", "status"},
    )
    
    HTTPRequestDuration = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "http_request_duration_seconds",
            Help:    "HTTP request latency in seconds",
            Buckets: prometheus.DefBuckets,
        },
        []string{"method", "endpoint"},
    )
    
    // Business metrics
    CustomersCreated = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_customers_created_total",
            Help: "Total customers created",
        },
    )
    
    InvoicesGenerated = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_invoices_generated_total",
            Help: "Total invoices generated",
        },
    )
    
    PaymentsProcessed = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_payments_processed_total",
            Help: "Total payments processed",
        },
    )
    
    PaymentsAmount = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_payments_amount_total",
            Help: "Total payment amount processed in cents",
        },
    )
    
    TicketsCreated = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_tickets_created_total",
            Help: "Total support tickets created",
        },
    )
    
    TicketsResolved = promauto.NewCounter(
        prometheus.CounterOpts{
            Name: "isp_tickets_resolved_total",
            Help: "Total support tickets resolved",
        },
    )
    
    // Provisioning metrics
    ProvisioningRequests = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "isp_provisioning_requests_total",
            Help: "Total provisioning requests",
        },
        []string{"type", "status"},  // type: new, change, disconnect; status: success, failed
    )
    
    ProvisioningDuration = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "isp_provisioning_duration_seconds",
            Help:    "Provisioning request duration",
            Buckets: []float64{1, 5, 10, 30, 60, 120, 300, 600},
        },
        []string{"type"},
    )
    
    // Network device metrics
    NASOnline = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "isp_nas_devices_online",
            Help: "Number of online NAS devices",
        },
    )
    
    NASOffline = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "isp_nas_devices_offline",
            Help: "Number of offline NAS devices",
        },
    )
    
    ActiveSessions = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "isp_active_sessions",
            Help: "Number of active PPPoE/RADIUS sessions",
        },
    )
    
    BandwidthUsageGbps = promauto.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "isp_bandwidth_usage_gbps",
            Help: "Current bandwidth usage in Gbps",
        },
        []string{"direction"},  // upload, download
    )
)
```

---

## 2. Service Mesh & Observability

### 2.1 OpenTelemetry Configuration

```go
// observability/telemetry.go
package observability

import (
    "context"
    "log"
    
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/attribute"
    "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
    "go.opentelemetry.io/otel/propagation"
    "go.opentelemetry.io/otel/sdk/trace"
    "go.opentelemetry.io/otel/sdk/resource"
    semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
)

type Telemetry struct {
    tracerProvider *trace.TracerProvider
}

func NewTelemetry(ctx context.Context, serviceName, otelEndpoint string) (*Telemetry, error) {
    // Create resource
    res, err := resource.New(ctx,
        resource.WithAttributes(
            semconv.ServiceName(serviceName),
            semconv.ServiceVersion("1.0.0"),
        ),
    )
    if err != nil {
        return nil, err
    }
    
    // OTLP exporter
    exporter, err := otlptracegrpc.New(ctx,
        otlptracegrpc.WithEndpoint(otelEndpoint),
        otlptracegrpc.WithInsecure(),
    )
    if err != nil {
        return nil, err
    }
    
    // Tracer provider
    tp := trace.NewTracerProvider(
        trace.WithBatcher(exporter),
        trace.WithResource(res),
        trace.WithSampler(trace.AlwaysSample()),
    )
    
    // Set global tracer provider
    otel.SetTracerProvider(tp)
    
    // Set propagator
    otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
        propagation.TraceContext{},
        propagation.Baggage{},
    ))
    
    return &Telemetry{tracerProvider: tp}, nil
}

func (t *Telemetry) Shutdown(ctx context.Context) {
    if err := t.tracerProvider.Shutdown(ctx); err != nil {
        log.Printf("Error shutting down tracer provider: %v", err)
    }
}

// Tracing middleware for HTTP
func TracingMiddleware(serviceName string) func(http.Handler) http.Handler {
    tracer := otel.Tracer(serviceName)
    
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Extract context
            ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
            
            // Start span
            spanName := r.Method + " " + r.URL.Path
            ctx, span := tracer.Start(ctx, spanName,
                trace.WithAttributes(
                    semconv.HTTPMethod(r.Method),
                    semconv.HTTPURL(r.URL.String()),
                    semconv.HTTPRoute(r.URL.Path),
                    semconv.NetHostName(r.Host),
                ),
            )
            defer span.End()
            
            // Add response attributes when done
            mw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
            next.ServeHTTP(mw, r.WithContext(ctx))
            
            span.SetAttributes(semconv.HTTPStatusCode(mw.statusCode))
            
            if mw.statusCode >= 400 {
                span.SetAttributes(semconv.HTTPStatusCode(mw.statusCode))
            }
        })
    }
}
```

### 2.2 Distributed Tracing

```go
// observability/tracing.go
package tracing

import (
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/attribute"
    "go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("isp-billing")

// Trace billing operations
func TraceBillingOperation(ctx context.Context, operation string, fn func(context.Context) error) error {
    ctx, span := tracer.Start(ctx, "billing."+operation,
        trace.WithAttributes(
            attribute.String("operation", operation),
        ),
    )
    defer span.End()
    
    if err := fn(ctx); err != nil {
        span.RecordError(err)
        return err
    }
    
    return nil
}

// Trace provisioning steps
func TraceProvisioningStep(ctx context.Context, stepName string) (context.Context, func(error)) {
    ctx, span := tracer.Start(ctx, "provisioning."+stepName,
        trace.WithAttributes(
            attribute.String("step", stepName),
        ),
    )
    
    return ctx, func(err error) {
        if err != nil {
            span.RecordError(err)
            span.SetStatus(trace.StatusError, err.Error())
        } else {
            span.SetStatus(trace.StatusOk, "completed")
        }
        span.End()
    }
}

// Database tracing
type tracedDB struct {
    next   dbInterface
}

func (t *tracedDB) QueryContext(ctx context.Context, query string, args ...interface{}) (Rows, error) {
    ctx, span := tracer.Start(ctx, "db.query",
        trace.WithAttributes(
            attribute.String("db.statement", truncateQuery(query)),
            attribute.String("db.system", "postgresql"),
        ),
    )
    defer span.End()
    
    rows, err := t.next.QueryContext(ctx, query, args...)
    if err != nil {
        span.RecordError(err)
    }
    
    return rows, err
}

// Kafka message tracing
func TraceKafkaMessage(ctx context.Context, topic, partition string) context.Context {
    return otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier{
        "kafka_topic":     []string{topic},
        "kafka_partition": []string{partition},
    })
}
```

---

## 3. Alerting & Incident Management

### 3.1 Alert Manager Configuration

```yaml
# alerting/alertmanager.yml
global:
  resolve_timeout: 5m
  smtp_smarthost: 'smtp.isp.local:587'
  smtp_from: 'alerts@isp.local'

route:
  group_by: ['alertname', 'severity']
  group_wait: 10s
  group_interval: 10s
  repeat_interval: 12h
  receiver: 'default'
  routes:
    # Critical alerts go to PagerDuty immediately
    - match:
        severity: critical
      receiver: 'pagerduty-critical'
      continue: true
    
    # Service alerts go to Slack
    - match:
        severity: warning
        category: service
      receiver: 'slack-service'
    
    # Database alerts go to DBA team
    - match:
        category: database
      receiver: 'slack-dba'
    
    # Network alerts go to NOC
    - match:
        category: network
      receiver: 'slack-noc'

receivers:
  - name: 'default'
    email_configs:
      - to: 'oncall@isp.local'
        send_resolved: true

  - name: 'pagerduty-critical'
    pagerduty_configs:
      - service_key: '${PAGERDUTY_SERVICE_KEY}'
        severity: critical
        component: 'isp-platform'
        group: 'infrastructure'
        class: 'availability'
        send_resolved: true

  - name: 'slack-service'
    slack_configs:
      - api_url: '${SLACK_WEBHOOK_URL}'
        channel: '#alerts-service'
        title: '{{ range.Alerts }}{{ .Annotations.summary }}\n{{ end }}'
        text: '{{ range.Alerts }}{{ .Annotations.description }}\n{{ end }}'
        color: '{{ if eq .Status "firing" }}danger{{ else }}good{{ end }}'
        send_resolved: true

  - name: 'slack-noc'
    slack_configs:
      - api_url: '${SLACK_WEBHOOK_URL}'
        channel: '#noc-alerts'
        title: 'NOC Alert: {{ range.Alerts }}{{ .Labels.alertname }}{{ end }}'
        text: |
          *Alert:* {{ range.Alerts }}{{ .Labels.alertname }}{{ end }}
          *Severity:* {{ range.Alerts }}{{ .Labels.severity }}{{ end }}
          *Summary:* {{ range.Alerts }}{{ .Annotations.summary }}{{ end }}
        send_resolved: true

inhibit_rules:
  # Silence info alerts if critical is firing
  - target_match:
      severity: info
    source_match:
      severity: critical
    equal: ['alertname']
```

### 3.2 Alert Service

```go
// alerting/alert_service.go
package alerting

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "time"
)

type AlertService struct {
    db       *pgxpool.Pool
    kafka    *kafka.Client
    notifier *notifications.Notifier
}

type Alert struct {
    ID          uuid.UUID       `json:"id"`
    TenantID    uuid.UUID       `json:"tenant_id"`
    
    // Alert definition
    Name        string          `json:"name"`
    Description string          `json:"description"`
    Category    string          `json:"category"`  // infrastructure, service, business, security
    
    // Source
    Source      string          `json:"source"`  // prometheus, external, system
    Labels      map[string]string `json:"labels"`
    
    // Alert data
    Severity    string          `json:"severity"`  // info, warning, critical
    Status      string          `json:"status"`  // firing, resolved, acknowledged
    
    // Values
    Value       float64         `json:"value"`
    Threshold   float64         `json:"threshold"`
    Unit        string          `json:"unit"`
    
    # Timing
    FiredAt     time.Time       `json:"fired_at"`
    ResolvedAt  *time.Time     `json:"resolved_at"`
    Duration     int64           `json:"duration_seconds"`
    
    // Assignment
    AssignedTo   *uuid.UUID    `json:"assigned_to"`
    AssignedName string         `json:"assigned_name"`
    
    // Actions
    Actions     []AlertAction   `json:"actions"`
    
    # Annotations
    Summary     string         `json:"summary"`
    Description string         `json:"description"`
    
    # Runbook
    RunbookURL  string         `json:"runbook_url"`
    
    # Events
    Events      []AlertEvent    `json:"events"`
}

type AlertAction struct {
    ID        uuid.UUID `json:"id"`
    Type      string    `json:"type"`  // acknowledged, assigned, escalated, comment
    ActorID   uuid.UUID `json:"actor_id"`
    ActorName string    `json:"actor_name"`
    Timestamp time.Time `json:"timestamp"`
    Comment   string    `json:"comment"`
}

type AlertEvent struct {
    Timestamp   time.Time `json:"timestamp"`
    Type        string    `json:"type"`  // firing, resolved, acknowledged, assigned
    Description string    `json:"description"`
}

// Handle Prometheus alerts
func (s *AlertService) HandlePrometheusAlert(ctx context.Context, alert *PrometheusAlert) error {
    // Check if alert already exists (by labels)
    existingAlert := s.findExistingAlert(ctx, alert.Labels)
    
    if alert.Status == "firing" {
        if existingAlert == nil {
            return s.createAlert(ctx, alert)
        }
        // Update existing alert
        return s.updateAlertMetrics(ctx, existingAlert.ID)
    }
    
    // Alert resolved
    if existingAlert != nil {
        return s.resolveAlert(ctx, existingAlert.ID)
    }
    
    return nil
}

func (s *AlertService) createAlert(ctx context.Context, alert *PrometheusAlert) error {
    customerAlert := &Alert{
        ID:          uuid.New(),
        TenantID:    alert.TenantID,
        Name:        alert.Labels["alertname"],
        Source:      "prometheus",
        Labels:      alert.Labels,
        Severity:    s.mapSeverity(alert.Labels["severity"]),
        Category:    s.categorizeAlert(alert.Labels["alertname"]),
        Status:      "firing",
        Value:       alert.FiringValue,
        Threshold:   alert.Threshold,
        FiredAt:     alert.FiredAt,
        Summary:     alert.Annotations["summary"],
        Description: alert.Annotations["description"],
        RunbookURL:  alert.Annotations["runbook_url"],
    }
    
    // Determine escalation path
    customerAlert.EscalationLevel = s.determineEscalation(customerAlert)
    
    // Save to database
    s.saveAlert(ctx, customerAlert)
    
    // Send notifications based on severity
    go s.notifyAlert(ctx, customerAlert)
    
    // Create incident if critical
    if customerAlert.Severity == "critical" {
        go s.createIncident(ctx, customerAlert)
    }
    
    return nil
}

func (s *AlertService) resolveAlert(ctx context.Context, alertID uuid.UUID) error {
    now := time.Now()
    duration := int64(now.Sub(alert.FiredAt).Seconds())
    
    query := `
        UPDATE alerts SET 
            status = 'resolved', 
            resolved_at = $2,
            duration_seconds = $3
        WHERE id = $1`
    
    _, err := s.db.Exec(ctx, query, alertID, now, duration)
    
    // Notify resolved
    go s.notifyResolved(ctx, alertID)
    
    // Update metrics
    metrics.AlertsResolved.Inc()
    
    return err
}

// Escalation engine
func (s *AlertService) processEscalations(ctx context.Context) {
    query := `
        SELECT id, escalation_level, severity FROM alerts
        WHERE status = 'firing'
        AND escalation_level < 3
        AND fire_time < NOW() - INTERVAL '1 hour' * (escalation_level + 1)`
    
    rows, err := s.db.Query(ctx, query)
    if err != nil {
        return
    }
    defer rows.Close()
    
    for rows.Next() {
        var alertID uuid.UUID
        var level int
        var severity string
        rows.Scan(&alertID, &level, &severity)
        
        s.escalateAlert(ctx, alertID, level+1)
    }
}

func (s *AlertService) escalateAlert(ctx context.Context, alertID uuid.UUID, newLevel int) error {
    // Update escalation level
    query := `UPDATE alerts SET escalation_level = $2 WHERE id = $1`
    s.db.Exec(ctx, query, alertID, newLevel)
    
    // Get escalation contacts for new level
    contacts := s.getEscalationContacts(ctx, alertID, newLevel)
    
    // Notify new contacts
    for _, contact := range contacts {
        s.notifier.SendEscalation(ctx, contact, alertID)
    }
    
    metrics.AlertsEscalated.Inc()
    
    return nil
}

// Incident creation
func (s *AlertService) createIncident(ctx context.Context, alert *Alert) error {
    incident := &Incident{
        ID:          uuid.New(),
        TenantID:    alert.TenantID,
        Title:       alert.Summary,
        Description: alert.Description,
        Severity:    alert.Severity,
        Status:      "open",
        Type:        "alert",
        AlertID:     alert.ID,
        CreatedAt:   time.Now(),
    }
    
    // Save incident
    s.saveIncident(ctx, incident)
    
    // Page on-call immediately
    if alert.Severity == "critical" {
        go s.pageOnCall(ctx, incident)
    }
    
    return nil
}

type PrometheusAlert struct {
    TenantID    uuid.UUID
    Labels      map[string]string
    Annotations map[string]string
    Status      string
    FiringValue float64
    Threshold   float64
    FiredAt     time.Time
}
```

---

## 4. Logging & Log Management

### 4.1 Structured Logging

```go
// observability/logging.go
package logging

import (
    "context"
    "encoding/json"
    "fmt"
    "os"
    "time"
    
    "github.com/rs/zerolog"
    "github.com/rs/zerolog/log"
)

type Logger struct {
    logger  zerolog.Logger
    tenantID uuid.UUID
    service string
}

func NewLogger(service, tenantID string) *Logger {
    zerolog.TimeFieldFormat = time.RFC3339
    
    return &Logger{
        logger: zerolog.New(os.Stdout).
            With().
            Timestamp().
            Str("service", service).
            Str("tenant_id", tenantID).
            Logger(),
        service: service,
        tenantID: tenantID,
    }
}

// Add context fields
func (l *Logger) WithContext(ctx context.Context) *Logger {
    requestID := ctx.Value("request_id")
    userID := ctx.Value("user_id")
    
    l.logger = l.logger.With().
        Str("request_id", fmt.Sprintf("%v", requestID)).
        Str("user_id", fmt.Sprintf("%v", userID)).
        Logger()
    
    return l
}

func (l *Logger) Info(msg string, fields ...map[string]interface{}) {
    if len(fields) > 0 {
        l.logger.Info().Fields(flattenFields(fields)).Msg(msg)
    } else {
        l.logger.Info().Msg(msg)
    }
}

func (l *Logger) Error(msg string, err error, fields ...map[string]interface{}) {
    event := l.logger.Error().Err(err)
    if len(fields) > 0 {
        event = event.Fields(flattenFields(fields))
    }
    event.Msg(msg)
}

func (l *Logger) Warn(msg string, fields ...map[string]interface{}) {
    if len(fields) > 0 {
        l.logger.Warn().Fields(flattenFields(fields)).Msg(msg)
    } else {
        l.logger.Warn().Msg(msg)
    }
}

func (l *Logger) Debug(msg string, fields ...map[string]interface{}) {
    if len(fields) > 0 {
        l.logger.Debug().Fields(flattenFields(fields)).Msg(msg)
    } else {
        l.logger.Debug().Msg(msg)
    }
}

// Audit logging
func (l *Logger) Audit(action, resource string, details map[string]interface{}) {
    l.logger.Info().
        Str("log_type", "audit").
        Str("action", action).
        Str("resource", resource).
        Fields(details).
        Msg("Audit event")
}

// Security logging
func (l *Logger) Security(event, description string, details map[string]interface{}) {
    l.logger.Warn().
        Str("log_type", "security").
        Str("event", event).
        Str("description", description).
        Fields(details).
        Msg("Security event")
}

func flattenFields(fields []map[string]interface{}) map[string]interface{} {
    result := make(map[string]interface{})
    for _, f := range fields {
        for k, v := range f {
            result[k] = v
        }
    }
    return result
}

// JSON output for Fluentd
func (l *Logger) ToJSON() []byte {
    event := map[string]interface{}{
        "timestamp": time.Now().UTC(),
        "service":   l.service,
        "tenant_id": l.tenantID,
        "level":     "info",
        "message":  "",
    }
    
    data, _ := json.Marshal(event)
    return data
}
```

### 4.2 Log Pipeline

```yaml
# observability/fluentd/fluentd.conf
<source>
  @type tail
  path /var/log/isp-platform/*.log
  pos_file /var/log/fluentd/isp-platform.pos
  tag isp-platform
  <parse>
    @type json
    time_key timestamp
    time_format %Y-%m-%dT%H:%M:%S.%LZ
  </parse>
</source>

<filter isp-platform>
  @type record_transformer
  <record>
    hostname "#{Socket.gethostname}"
    environment production
    cluster isp-platform-v1
  </record>
</filter>

<filter isp-platform>
  @type grep
  <exclude>
    key log_level
    pattern ^(debug|trace)$
  </exclude>
</filter>

<match isp-platform>
  @type elasticsearch
  host elasticsearch.elastic.svc.cluster.local
  port 9200
  index_name isp-platform-logs
  type_name _doc
  logstash_format true
  logstash_prefix isp-platform
  include_tag_key true
  <buffer>
    @type file
    path /var/log/fluentd/buffers/isp-platform
    flush_mode interval
    flush_interval 5s
    flush_thread_count 2
    buffer_type file
    buffer_path_limit 256m
    overflow_action block
    retry_type exponential_delay
  </buffer>
</match>

# Audit logs go to separate index
<match isp-platform.**.audit>
  @type elasticsearch
  host elasticsearch.elastic.svc.cluster.local
  port 9200
  index_name isp-platform-audit
  type_name _doc
  logstash_format true
  logstash_prefix isp-platform-audit
</match>

# Security logs go to separate index
<match isp-platform.**.security>
  @type elasticsearch
  host elasticsearch.elastic.svc.cluster.local
  port 9200
  index_name isp-platform-security
  type_name _doc
</match>
```

### 4.3 Kibana Dashboards

```json
{
  "title": "ISP Platform - Network Operations",
  "visState": {
    "title": "Service Health Overview",
    "type": "markdown",
    "params": {
      "markdown": "## Service Health Dashboard\n\n### Real-time Metrics\n- **API Gateway**: {{ api_gateway.up }}\n- **Billing Service**: {{ billing.up }}\n- **Network Automation**: {{ network.up }}\n- **Customer Portal**: {{ portal.up }}"
    }
  },
  "kibanaSavedObjectMeta": {
    "searchSourceJSON": {}
  }
}
```

---

## 5. Network Operations Center (NOC) Dashboard

### 5.1 NOC Dashboard Service

```go
// noc/dashboard.go
package noc

import (
    "context"
    "fmt"
    "time"
    
    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/gofiber/fiber/v2"
)

type NOCService struct {
    db          *pgxpool.Pool
    clickhouse  *clickhouse.Client
    alertSvc    *alerting.AlertService
    metrics     *PrometheusClient
}

type DashboardData struct {
    // Timestamp
    GeneratedAt time.Time `json:"generated_at"`
    
    // Service Health
    Services []ServiceHealth `json:"services"`
    
    // Network Status
    Network NetworkStatus `json:"network"`
    
    // Alerts Summary
    Alerts AlertSummary `json:"alerts"`
    
    // Customer Metrics
    Customers CustomerMetrics `json:"customers"`
    
    // Financial Metrics
    Billing BillingMetrics `json:"billing"`
}

type ServiceHealth struct {
    Name        string     `json:"name"`
    Status      string     `json:"status"`  // healthy, degraded, down
    Uptime      float64    `json:"uptime_percent"`
    Latency     float64    `json:"latency_ms"`
    RequestsPM  int64      `json:"requests_per_minute"`
    ErrorsPM    int64      `json:"errors_per_minute"`
    LastCheck   time.Time  `json:"last_check"`
}

type NetworkStatus struct {
    // NAS Devices
    TotalNAS    int `json:"total_nas"`
    OnlineNAS   int `json:"online_nas"`
    OfflineNAS  int `json:"offline_nas"`
    
    // Sessions
    ActivePPPoE int `json:"active_pppoe_sessions"`
    ActiveDHCP  int `json:"active_dhcp_sessions"`
    TotalCapacity int `json:"total_capacity"`
    UtilizedPercent float64 `json:"utilized_percent"`
    
    // Bandwidth
    UploadGbps  float64 `json:"upload_gbps"`
    DownloadGbps float64 `json:"download_gbps"`
    
    // OLT Status
    OLTsOnline  int `json:"olts_online"`
    OLTsOffline int `json:"olts_offline"`
}

type AlertSummary struct {
    TotalActive int `json:"total_active"`
    Critical    int `json:"critical"`
    Warning     int `json:"warning"`
    ByCategory  map[string]int `json:"by_category"`
    SLAViolations int `json:"sla_violations"`
}

type CustomerMetrics struct {
    TotalCustomers    int `json:"total_customers"`
    ActiveCustomers   int `json:"active_customers"`
    SuspendedAccounts int `json:"suspended_accounts"`
    
    NewToday         int `json:"new_today"`
    NewThisWeek      int `json:"new_this_week"`
    ChurnedThisMonth int `json:"churned_this_month"`
    
    OpenTickets      int `json:"open_tickets"`
    AvgResolutionHrs float64 `json:"avg_resolution_hours"`
    CSAT             float64 `json:"csat_score"`
}

type BillingMetrics struct {
    MRR          float64 `json:"mrr"`
    ARR          float64 `json:"arr"`
    ARPU         float64 `json:"arpu"`
    ChurnRate    float64 `json:"churn_rate_percent"`
    
    Outstanding   float64 `json:"outstanding"`
    Overdue30    float64 `json:"overdue_30_days"`
    Overdue60    float64 `json:"overdue_60_days"`
    
    CollectionRate float64 `json:"collection_rate"`
}

// Get dashboard data
func (s *NOCService) GetDashboard(ctx context.Context, tenantID uuid.UUID) (*DashboardData, error) {
    dashboard := &DashboardData{
        GeneratedAt: time.Now(),
    }
    
    // Gather all metrics in parallel
    var wg sync.WaitGroup
    var errs []error
    
    wg.Add(5)
    
    go func() { defer wg.Done(); s.gatherServiceHealth(ctx, tenantID, dashboard) }()
    go func() { defer wg.Done(); s.gatherNetworkStatus(ctx, tenantID, dashboard) }()
    go func() { defer wg.Done(); s.gatherAlertSummary(ctx, tenantID, dashboard) }()
    go func() { defer wg.Done(); s.gatherCustomerMetrics(ctx, tenantID, dashboard) }()
    go func() { defer wg.Done(); s.gatherBillingMetrics(ctx, tenantID, dashboard) }()
    
    wg.Wait()
    
    // Check for errors
    for _, err := range errs {
        log.Printf("Error gathering dashboard data: %v", err)
    }
    
    return dashboard, nil
}

func (s *NOCService) gatherServiceHealth(ctx context.Context, tenantID uuid.UUID, d *DashboardData) {
    services := []string{"api-gateway", "billing-service", "network-automation", "portal", "crm", "nas"}
    
    for _, svc := range services {
        // Query Prometheus
        up := s.queryPrometheus("up{job=\"" + svc + "\"}")
        
        health := ServiceHealth{
            Name:      svc,
            Status:    mapStatus(up),
            Uptime:    s.queryPrometheus("uptime_percentage{job=\"" + svc + "\"}"),
            Latency:   s.queryPrometheus("http_request_duration_seconds{job=\"" + svc + "\",quantile=\"0.99\"}"),
            RequestsPM: int64(s.queryPrometheus("rate(http_requests_total{job=\"" + svc + "\"}[1m])")),
            ErrorsPM:   int64(s.queryPrometheus("rate(http_requests_total{job=\"" + svc + "\",status=~\"5..\"}[1m])")),
            LastCheck:  time.Now(),
        }
        
        d.Services = append(d.Services, health)
    }
}

func (s *NOCService) gatherNetworkStatus(ctx context.Context, tenantID uuid.UUID, d *DashboardData) {
    // Query network metrics from ClickHouse
    query := `
        SELECT 
            sum(active_sessions) as active_sessions,
            sum(total_capacity) as total_capacity,
            avg(bandwidth_upload_gbps) as upload_gbps,
            avg(bandwidth_download_gbps) as download_gbps
        FROM network_metrics
        WHERE tenant_id = $1
        AND timestamp >= NOW() - INTERVAL 5 MINUTE`
    
    s.clickhouse.QueryRow(ctx, query, tenantID).Scan(
        &d.Network.ActivePPPoE,
        &d.Network.TotalCapacity,
        &d.Network.UploadGbps,
        &d.Network.DownloadGbps,
    )
    
    d.Network.UtilizedPercent = float64(d.Network.ActivePPPoE) / float64(d.Network.TotalCapacity) * 100
    
    // NAS counts
    s.db.QueryRow(ctx, `
        SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'online')
        FROM nas_devices WHERE tenant_id = $1`, tenantID).Scan(&d.Network.TotalNAS, &d.Network.OnlineNAS)
    
    d.Network.OfflineNAS = d.Network.TotalNAS - d.Network.OnlineNAS
}

// NOC API Endpoints
func (s *NOCService) RegisterRoutes(app *fiber.App) {
    app.Get("/noc/dashboard", s.dashboardHandler)
    app.Get("/noc/alerts", s.alertsHandler)
    app.Get("/noc/network/status", s.networkStatusHandler)
    app.Get("/noc/services/health", s.serviceHealthHandler)
}

func (s *NOCService) dashboardHandler(c *fiber.Ctx) error {
    tenantID := c.Locals("tenant_id").(uuid.UUID)
    
    dashboard, err := s.GetDashboard(c.Context(), tenantID)
    if err != nil {
        return c.Status(500).JSON(fiber.Map{"error": err.Error()})
    }
    
    return c.JSON(dashboard)
}
```

---

## 6. Directory Structure

```
monitoring/
├── prometheus/
│   ├── prometheus.yml           # Prometheus config
│   ├── rules/
│   │   ├── infrastructure.yml    # Infrastructure alert rules
│   │   ├── database.yml          # Database alert rules
│   │   ├── kafka.yml             # Kafka alert rules
│   │   └── business.yml         # Business metrics alerts
│   └── recording_rules/         # Recording rules for performance
├── grafana/
│   ├── dashboards/
│   │   ├── infrastructure.json
│   │   ├── services.json
│   │   ├── network.json
│   │   ├── billing.json
│   │   └── customer.json
│   └── datasources/
│       └── prometheus.yml

observability/
├── telemetry.go                 # OpenTelemetry setup
├── tracing.go                   # Distributed tracing
├── logging.go                   # Structured logging
├── fluentd/
│   ├── fluentd.conf
│   └── elasticsearch/
│       └── elasticsearch.conf

alerting/
├── alertmanager.yml             # AlertManager config
├── alert_service.go             # Alert management service
├── incident_service.go          # Incident management
└── templates/
    ├── email.html
    └── slack.json

noc/
├── dashboard.go                 # NOC dashboard service
├── api.go                       # NOC API endpoints
└── pages/                        # NOC frontend
    ├── Dashboard.tsx
    ├── NetworkStatus.tsx
    ├── AlertView.tsx
    └── ServiceMap.tsx
```

---

## 7. Prometheus/Grafana Setup

```yaml
# docker-compose.monitoring.yml
version: '3.8'

services:
  prometheus:
    image: prom/prometheus:v2.45.0
    volumes:
      - ./monitoring/prometheus:/etc/prometheus
      - prometheus_data:/prometheus
    ports:
      - "9090:9090"
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.path=/prometheus'
      - '--web.enable-lifecycle'
    networks:
      - monitoring

  alertmanager:
    image: prom/alertmanager:v0.26.0
    volumes:
      - ./alerting/alertmanager.yml:/etc/alertmanager/alertmanager.yml
    ports:
      - "9093:9093"
    networks:
      - monitoring

  grafana:
    image: grafana/grafana:10.0.0
    volumes:
      - grafana_data:/var/lib/grafana
      - ./monitoring/grafana:/etc/grafana/provisioning/dashboards
    ports:
      - "3000:3000"
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_PASSWORD}
      - GF_USERS_ALLOW_SIGN_UP=false
    networks:
      - monitoring

  node-exporter:
    image: prom/node-exporter:v1.6.0
    ports:
      - "9100:9100"
    networks:
      - monitoring

  kafka-exporter:
    image: danielqsj/kafka-exporter:latest
    environment:
      - KAFKA_BROKERS=kafka:9092
    ports:
      - "9308:9308"
    networks:
      - monitoring

  elasticsearch:
    image: elasticsearch:8.10.0
    environment:
      - discovery.type=single-node
      - xpack.security.enabled=false
    volumes:
      - es_data:/usr/share/elasticsearch/data
    ports:
      - "9200:9200"
    networks:
      - monitoring

  kibana:
    image: kibana:8.10.0
    ports:
      - "5601:5601"
    environment:
      - ELASTICSEARCH_HOSTS=http://elasticsearch:9200
    networks:
      - monitoring
    depends_on:
      - elasticsearch

  jaeger:
    image: jaegertracing/all-in-one:1.50
    ports:
      - "16686:16686"
      - "6831:6831/udp"
      - "14268:14268"
    networks:
      - monitoring

volumes:
  prometheus_data:
  grafana_data:
  es_data:

networks:
  monitoring:
    driver: bridge
```

---

**Phase 7: Monitoring & Operations** - Complete ✓

**Next: Phase 8 - Deployment & DevOps**

This will cover:
- Kubernetes deployment manifests
- Helm charts
- CI/CD pipelines (GitHub Actions)
- GitOps (ArgoCD)
- Database migrations
- Service mesh configuration
- Production deployment checklist

Shall I continue?