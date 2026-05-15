# Phase 4: Database Architecture

## Overview

The database layer consists of three complementary systems:

- **PostgreSQL 16** - Primary transactional database with Row-Level Security (RLS) for multi-tenancy
- **ClickHouse 24.x** - Columnar analytics database for CDRs, session data, and BI queries
- **Redis 7.x Cluster** - Session caching, rate limiting, and pub/sub messaging

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          DATABASE LAYER ARCHITECTURE                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │                      APPLICATION SERVICES                           │   │
│  │   AAA    Billing   Provisioning   Network   CRM   Analytics   NOC   │   │
│  └───────────┬──────────────┬───────────────┬───────────┬──────────────┘   │
│              │              │               │           │                    │
│              ▼              ▼               ▼           ▼                    │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                       DATA ACCESS LAYER                                │ │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  │ │
│  │  │   Pg SQL    │  │    Click    │  │   Redis     │  │   Kafka      │  │ │
│  │  │   Driver    │  │    House    │  │   Client    │  │   Consumer   │  │ │
│  │  │  (pgx/v5)   │  │  (click-go)  │  │  (go-redis) │  │             │  │ │
│  │  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘  └─────────────┘  │ │
│  └─────────┼────────────────┼────────────────┼──────────────────────────┘   │
│            │                │                │                              │
│            ▼                ▼                ▼                              │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐                    │
│  │  PostgreSQL   │  │  ClickHouse  │  │    Redis     │                    │
│  │   Primary     │  │   Cluster    │  │    Cluster   │                    │
│  │  + Replicas   │  │  + Replicas  │  │   6 Nodes    │                    │
│  └──────────────┘  └──────────────┘  └──────────────┘                    │
│         │                │                │                               │
│         └────────────────┴────────────────┘                               │
│                          │                                                 │
│                          ▼                                                 │
│                   ┌──────────────┐                                         │
│                   │   WAL Sync   │                                         │
│                   │  (Debezium)  │                                         │
│                   └──────────────┘                                         │
│                          │                                                 │
│                          ▼                                                 │
│                   ┌──────────────┐                                         │
│                   │  ClickHouse  │                                         │
│                   │   (Read)     │                                         │
│                   └──────────────┘                                         │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 1. PostgreSQL Core Schema

### 1.1 Multi-Tenancy Foundation

```sql
-- database/postgres/schema/00_core.sql

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";
CREATE EXTENSION IF NOT EXISTS "hstore";

-- Tenants (top-level multi-tenancy)
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    code VARCHAR(20) NOT NULL UNIQUE,          -- 'ISP001'
    name VARCHAR(255) NOT NULL,
    legal_name VARCHAR(255),
    tax_id VARCHAR(50),
    
    -- Contact info
    email citext NOT NULL,
    phone VARCHAR(20),
    website VARCHAR(255),
    
    -- Address
    address_line1 VARCHAR(255),
    address_line2 VARCHAR(255),
    city VARCHAR(100),
    state VARCHAR(100),
    postal_code VARCHAR(20),
    country_code CHAR(2) DEFAULT 'US',
    
    -- Billing settings
    billing_currency CHAR(3) DEFAULT 'USD',
    billing_timezone VARCHAR(50) DEFAULT 'UTC',
    invoice_prefix VARCHAR(10),
    
    -- Limits & quotas
    max_subscribers INTEGER DEFAULT 10000,
    max_devices INTEGER DEFAULT 100,
    
    -- Status
    is_active BOOLEAN DEFAULT true,
    is_trial BOOLEAN DEFAULT false,
    trial_ends_at TIMESTAMPTZ,
    
    -- Subscription tier
    plan_tier VARCHAR(30) DEFAULT 'standard',  -- basic, standard, premium, enterprise
    
    -- Timestamps
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_tenants_code ON tenants(code);
CREATE INDEX idx_tenants_active ON tenants(is_active) WHERE deleted_at IS NULL;

-- Row-Level Security will be applied to all tenant-specific tables

-- Apply RLS function
CREATE OR REPLACE FUNCTION set_tenant_context()
RETURNS TRIGGER AS $$
BEGIN
    -- In production, this gets the current tenant from connection parameter
    -- For now, we rely on application-level tenant_id enforcement
    NEW.tenant_id := COALESCE(NEW.tenant_id, current_setting('app.tenant_id', true));
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
```

### 1.2 Subscribers & Contacts

```sql
-- database/postgres/schema/01_subscribers.sql

-- Subscribers (customers)
CREATE TABLE subscribers (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    -- Account info
    account_number VARCHAR(50) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',  -- active, suspended, terminated, pending
    
    -- Authentication
    username VARCHAR(100) NOT NULL,                 -- For PPPoE
    password_hash VARCHAR(255),                     -- For PPPoE auth
    
    -- Profile
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    company_name VARCHAR(255),
    
    -- Contact
    email citext,
    phone VARCHAR(20),
    mobile VARCHAR(20),
    alternate_contact VARCHAR(255),
    
    -- Address
    installation_address JSONB,  -- {line1, line2, city, state, postal, coordinates}
    billing_address JSONB,
    
    -- Plan & service
    plan_id UUID REFERENCES service_plans(id),
    speed_profile_id UUID REFERENCES speed_profiles(id),
    
    -- Limits
    bandwidth_limit_gb BIGINT,                       -- Monthly data cap
    time_limit_minutes INTEGER,                     -- Monthly time limit
    
    -- Financial
    credit_limit DECIMAL(12,2) DEFAULT 0,
    current_balance DECIMAL(12,2) DEFAULT 0,
    billing_model VARCHAR(20) DEFAULT 'postpaid',   -- prepaid, postpaid, hybrid
    
    -- FUP settings
    fup_enabled BOOLEAN DEFAULT true,
    fup_warning_threshold INTEGER DEFAULT 80,      -- % of bandwidth
    fup_throttle_rate VARCHAR(20),                 -- e.g., "2M/2M"
    
    -- Installation
    installation_date DATE,
    installation_technician VARCHAR(100),
    
    -- NAS/Access
    nas_id UUID REFERENCES nas_devices(id),
    static_ip INET,
    assigned_vlan INTEGER,
    
    -- Reference
    sales_person_id UUID,
    referrer_code VARCHAR(50),
    
    -- Metadata
    metadata JSONB DEFAULT '{}',
    
    -- Timestamps
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    activated_at TIMESTAMPTZ,
    suspended_at TIMESTAMPTZ,
    terminated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    
    UNIQUE(tenant_id, account_number),
    UNIQUE(tenant_id, username)
);

CREATE INDEX idx_subscribers_tenant ON subscribers(tenant_id);
CREATE INDEX idx_subscribers_status ON subscribers(tenant_id, status);
CREATE INDEX idx_subscribers_plan ON subscribers(tenant_id, plan_id);
CREATE INDEX idx_subscribers_email ON subscribers(tenant_id, email);

-- Subscriber contacts (for notifications)
CREATE TABLE subscriber_contacts (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    subscriber_id UUID NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    type VARCHAR(20) NOT NULL,                    -- email, sms, whatsapp, telegram
    value VARCHAR(255) NOT NULL,
    is_primary BOOLEAN DEFAULT false,
    is_verified BOOLEAN DEFAULT false,
    verification_code VARCHAR(20),
    verified_at TIMESTAMPTZ,
    
    -- Notification preferences
    notify_enabled BOOLEAN DEFAULT true,
    notify_types TEXT[] DEFAULT ARRAY['billing', 'technical', 'fup'],
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_subscriber_contacts_subscriber ON subscriber_contacts(subscriber_id);
CREATE UNIQUE INDEX idx_subscriber_contacts_unique ON subscriber_contacts(subscriber_id, type, value);
```

### 1.3 Service Plans

```sql
-- database/postgres/schema/02_service_plans.sql

-- Service plans (packages)
CREATE TABLE service_plans (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    name VARCHAR(100) NOT NULL,
    code VARCHAR(20) NOT NULL,                   -- 'GOLD-50', 'SILVER-25'
    description TEXT,
    
    -- Speed (Mbps)
    upload_speed INTEGER NOT NULL,
    download_speed INTEGER NOT NULL,
    
    -- Burst (optional)
    burst_upload_speed INTEGER,
    burst_download_speed INTEGER,
    burst_threshold INTEGER,                       -- % of plan speed
    burst_time_seconds INTEGER,                   -- Max burst duration
    
    -- Priority (1-8, higher = better)
    priority INTEGER DEFAULT 8,
    
    -- Bandwidth limits
    bandwidth_limit_gb BIGINT,                    -- Monthly, NULL = unlimited
    time_limit_minutes INTEGER,
    
    -- FUP
    fup_enabled BOOLEAN DEFAULT true,
    fup_threshold_pct INTEGER DEFAULT 80,
    throttle_upload_speed INTEGER,                -- Speed after FUP (Mbps)
    throttle_download_speed INTEGER,
    
    -- Queue settings
    queue_type VARCHAR(20) DEFAULT 'PCQ',         -- PCQ, PFIFO, BFIFO
    parent_queue VARCHAR(50),
    
    -- Overage allowed
    allow_overage BOOLEAN DEFAULT false,
    overage_rate_per_gb DECIMAL(10,4),
    
    -- Pricing
    base_price DECIMAL(12,2) NOT NULL,
    setup_fee DECIMAL(12,2) DEFAULT 0,
    rental_fee DECIMAL(12,2) DEFAULT 0,           -- Monthly recurring
    tax_inclusive BOOLEAN DEFAULT false,
    
    -- Contract
    contract_months INTEGER,                      -- NULL = no contract
    early_termination_fee DECIMAL(12,2),
    
    -- Availability
    is_active BOOLEAN DEFAULT true,
    is_promotional BOOLEAN DEFAULT false,
    promo_start_date DATE,
    promo_end_date DATE,
    
    -- For RADIUS
    radius_reply_group VARCHAR(100),
    
    -- Order & display
    sort_order INTEGER DEFAULT 0,
    metadata JSONB DEFAULT '{}',
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    
    UNIQUE(tenant_id, code)
);

CREATE INDEX idx_service_plans_tenant ON service_plans(tenant_id);
CREATE INDEX idx_service_plans_active ON service_plans(tenant_id, is_active);

-- Plan features (add-ons)
CREATE TABLE plan_features (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    plan_id UUID NOT NULL REFERENCES service_plans(id) ON DELETE CASCADE,
    
    feature_code VARCHAR(50) NOT NULL,           -- 'STATIC_IP', 'VOIP', 'TV'
    feature_name VARCHAR(100),
    feature_value JSONB,                          -- {quantity: 1, priority: 'high'}
    
    included_quantity INTEGER DEFAULT 1,
    overage_allowed BOOLEAN DEFAULT false,
    overage_rate DECIMAL(10,4),
    
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    
    UNIQUE(plan_id, feature_code)
);

CREATE INDEX idx_plan_features_plan ON plan_features(plan_id);

-- Plan change history (for auditing)
CREATE TABLE plan_change_history (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    subscriber_id UUID NOT NULL REFERENCES subscribers(id),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    old_plan_id UUID,
    new_plan_id UUID NOT NULL,
    
    change_type VARCHAR(20) NOT NULL,            -- upgrade, downgrade, reconfigure
    effective_date TIMESTAMPTZ NOT NULL,
    
    -- Pricing impact
    old_price DECIMAL(12,2),
    new_price DECIMAL(12,2),
    proration_amount DECIMAL(12,2),
    
    -- Reason
    reason VARCHAR(255),
    requested_by VARCHAR(100),
    
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_plan_change_subscriber ON plan_change_history(subscriber_id);
CREATE INDEX idx_plan_change_date ON plan_change_history(effective_date);
```

### 1.4 NAS & Network Devices

```sql
-- database/postgres/schema/03_network_devices.sql

-- NAS devices (MikroTik, Cisco, etc.)
CREATE TABLE nas_devices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    name VARCHAR(100) NOT NULL,
    hostname VARCHAR(255),
    
    -- Connection
    ip_address INET NOT NULL,
    port INTEGER DEFAULT 8728,
    use_ssl BOOLEAN DEFAULT true,
    
    -- Credentials (encrypted)
    api_username VARCHAR(100),
    api_password_encrypted TEXT,
    api_key_encrypted TEXT,
    
    -- RADIUS
    radius_secret_encrypted TEXT,
    coa_enabled BOOLEAN DEFAULT true,
    coa_port INTEGER DEFAULT 1700,
    
    -- Device info
    device_type VARCHAR(50) NOT NULL,           -- mikrotik, cisco, juniper, olt
    model VARCHAR(100),
    serial_number VARCHAR(100),
    firmware_version VARCHAR(50),
    
    -- Location
    location_name VARCHAR(255),
    region VARCHAR(100),
    coordinates JSONB,                            -- {lat, lng}
    
    -- VLAN pool
    vlan_pool_start INTEGER DEFAULT 100,
    vlan_pool_end INTEGER DEFAULT 999,
    
    -- Capacity
    max_sessions INTEGER DEFAULT 1000,
    current_sessions INTEGER DEFAULT 0,
    
    -- Status
    status VARCHAR(20) DEFAULT 'active',         -- active, maintenance, offline
    last_seen_at TIMESTAMPTZ,
    last_reboot_at TIMESTAMPTZ,
    
    -- Metadata
    metadata JSONB DEFAULT '{}',
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_nas_tenant ON nas_devices(tenant_id);
CREATE INDEX idx_nas_ip ON nas_devices(ip_address);
CREATE INDEX idx_nas_type ON nas_devices(device_type);

-- OLT devices (for GPON)
CREATE TABLE olt_devices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    name VARCHAR(100) NOT NULL,
    hostname VARCHAR(255),
    ip_address INET NOT NULL,
    
    vendor VARCHAR(50) NOT NULL,                 -- huawei, zte,诺基亚
    model VARCHAR(100),
    serial_number VARCHAR(100),
    
    -- GPON settings
    pon_ports INTEGER,
    onu_capacity INTEGER,
    
    -- Management
    api_username VARCHAR(100),
    api_password_encrypted TEXT,
    snmp_community_encrypted TEXT,
    
    -- Location
    region VARCHAR(100),
    coordinates JSONB,
    
    -- Status
    status VARCHAR(20) DEFAULT 'active',
    last_seen_at TIMESTAMPTZ,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_olt_tenant ON olt_devices(tenant_id);

-- ONUs/ONTs (customer premises equipment on GPON)
CREATE TABLE onu_devices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    olt_id UUID NOT NULL REFERENCES olt_devices(id),
    pon_port INTEGER NOT NULL,
    onu_id INTEGER NOT NULL,                    -- PON ID (0-127)
    
    -- Identification
    serial_number VARCHAR(50) NOT NULL UNIQUE,
    manufacturer VARCHAR(100),
    model VARCHAR(100),
    firmware_version VARCHAR(50),
    
    -- Provisioning
    subscriber_id UUID REFERENCES subscribers(id),
    provisioning_status VARCHAR(20) DEFAULT 'pending',  -- pending, provisioned, suspended
    
    -- Config
    vlan_id INTEGER,
    bandwidth_profile VARCHAR(50),
    
    -- Signal quality
    signal_power_dbm DECIMAL(6,2),
    rx_power_dbm DECIMAL(6,2),
    tx_power_dbm DECIMAL(6,2),
    
    -- Status
    is_active BOOLEAN DEFAULT true,
    last_seen_at TIMESTAMPTZ,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_onu_olt ON onu_devices(olt_id);
CREATE INDEX idx_onu_subscriber ON onu_devices(subscriber_id);
CREATE INDEX idx_onu_serial ON onu_devices(serial_number);
```

### 1.5 IP Address Management (IPAM)

```sql
-- database/postgres/schema/04_ipam.sql

-- IP address pools
CREATE TABLE ip_pools (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    name VARCHAR(100) NOT NULL,
    description TEXT,
    
    -- Network
    network INET NOT NULL,
    netmask INET NOT NULL,
    gateway INET,
    
    -- Type
    pool_type VARCHAR(30) NOT NULL,             -- pppoe, static, pool, reserved
    vlan_id INTEGER,
    nas_id UUID REFERENCES nas_devices(id),
    
    -- Allocation
    allocation_type VARCHAR(20) DEFAULT 'dynamic',  -- dynamic, static
    lease_time_seconds INTEGER DEFAULT 86400,    -- 24 hours
    
    -- DNS
    primary_dns INET,
    secondary_dns INET,
    
    -- Status
    is_active BOOLEAN DEFAULT true,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    
    EXCLUDE USING gist (tenant_id WITH =, network WITH &&)
);

CREATE INDEX idx_ip_pools_tenant ON ip_pools(tenant_id);
CREATE INDEX idx_ip_pools_type ON ip_pools(tenant_id, pool_type);

-- Allocated IPs
CREATE TABLE ip_allocations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    pool_id UUID NOT NULL REFERENCES ip_pools(id),
    
    ip_address INET NOT NULL,
    mac_address VARCHAR(17),
    
    -- Who/what
    subscriber_id UUID REFERENCES subscribers(id),
    device_id UUID,                             -- NAS, router, etc.
    hostname VARCHAR(255),
    
    -- Purpose
    allocation_type VARCHAR(30),                -- static, reserved, temp
    description VARCHAR(255),
    
    -- Lease info
    allocated_at TIMESTAMPTZ DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    
    -- Status
    status VARCHAR(20) DEFAULT 'allocated',     -- free, allocated, reserved, expired
    
    UNIQUE(pool_id, ip_address)
);

CREATE INDEX idx_ip_allocations_tenant ON ip_allocations(tenant_id);
CREATE INDEX idx_ip_allocations_subscriber ON ip_allocations(subscriber_id) WHERE subscriber_id IS NOT NULL;
CREATE INDEX idx_ip_allocations_ip ON ip_allocations(ip_address);
CREATE INDEX idx_ip_allocations_pool ON ip_allocations(pool_id, status);

-- IPv6 pools
CREATE TABLE ipv6_pools (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    name VARCHAR(100) NOT NULL,
    prefix INET NOT NULL,                       -- e.g., 2001:db8::/32
    pd_prefix_length INTEGER,                   -- Delegated prefix length (e.g., 56)
    
    pool_type VARCHAR(30) DEFAULT 'pppoe',
    nas_id UUID REFERENCES nas_devices(id),
    
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
```

### 1.6 Billing & Finance

```sql
-- database/postgres/schema/05_billing.sql

-- Billing ledger (immutable transaction log)
CREATE TABLE billing_ledger (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    transaction_id VARCHAR(100) NOT NULL UNIQUE,  -- External idempotency key
    
    -- Account
    subscriber_id UUID NOT NULL REFERENCES subscribers(id),
    account_id UUID REFERENCES accounts(id),
    
    -- Amount
    amount DECIMAL(12,4) NOT NULL,               -- Positive = debit, Negative = credit
    balance_after DECIMAL(12,4) NOT NULL,
    currency CHAR(3) DEFAULT 'USD',
    
    -- Type
    transaction_type VARCHAR(30) NOT NULL,      -- charge, payment, credit, refund, adjustment, proration
    category VARCHAR(50),                        -- bandwidth, time, setup, rental, penalty, etc.
    
    -- Reference
    invoice_id UUID REFERENCES invoices(id),
    session_id UUID,
    plan_id UUID,
    description TEXT,
    
    -- Period (for recurring)
    billing_period_start DATE,
    billing_period_end DATE,
    
    -- Metadata
    metadata JSONB DEFAULT '{}',
    reference_id VARCHAR(100),                   -- External system reference
    reference_type VARCHAR(50),                  -- Payment gateway, RADIUS, etc.
    
    -- Audit
    created_by VARCHAR(100),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    
    -- Immutable: no updated_at
);

CREATE INDEX idx_ledger_tenant ON billing_ledger(tenant_id);
CREATE INDEX idx_ledger_subscriber ON billing_ledger(subscriber_id);
CREATE INDEX idx_ledger_type ON billing_ledger(tenant_id, transaction_type);
CREATE INDEX idx_ledger_date ON billing_ledger(tenant_id, created_at);
CREATE INDEX idx_ledger_invoice ON billing_ledger(invoice_id) WHERE invoice_id IS NOT NULL;

-- Invoices
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    invoice_number VARCHAR(50) NOT NULL,
    
    -- Subscriber
    subscriber_id UUID NOT NULL REFERENCES subscribers(id),
    
    -- Period
    billing_period_start DATE NOT NULL,
    billing_period_end DATE NOT NULL,
    due_date DATE NOT NULL,
    
    -- Amounts
    subtotal DECIMAL(12,2) NOT NULL DEFAULT 0,
    tax_amount DECIMAL(12,2) NOT NULL DEFAULT 0,
    discount_amount DECIMAL(12,2) NOT NULL DEFAULT 0,
    total_amount DECIMAL(12,2) NOT NULL DEFAULT 0,
    paid_amount DECIMAL(12,2) NOT NULL DEFAULT 0,
    currency CHAR(3) DEFAULT 'USD',
    
    -- Status
    status VARCHAR(20) NOT NULL DEFAULT 'draft',  -- draft, issued, sent, paid, overdue, cancelled, void
    issued_at TIMESTAMPTZ,
    due_ignored BOOLEAN DEFAULT false,
    
    -- Payment
    paid_at TIMESTAMPTZ,
    payment_method VARCHAR(30),
    
    -- PDF
    pdf_url VARCHAR(500),
    
    -- Notes
    notes TEXT,
    internal_notes TEXT,
    
    -- Audit
    created_by VARCHAR(100),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    
    UNIQUE(tenant_id, invoice_number)
);

CREATE INDEX idx_invoices_tenant ON invoices(tenant_id);
CREATE INDEX idx_invoices_subscriber ON invoices(subscriber_id);
CREATE INDEX idx_invoices_status ON invoices(tenant_id, status);
CREATE INDEX idx_invoices_due ON invoices(due_date) WHERE status IN ('issued', 'sent');

-- Invoice line items
CREATE TABLE invoice_items (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    description TEXT NOT NULL,
    quantity DECIMAL(10,2) DEFAULT 1,
    unit_price DECIMAL(12,4) NOT NULL,
    amount DECIMAL(12,4) NOT NULL,
    
    -- Reference
    service_type VARCHAR(50),                  -- rental, usage, setup, penalty
    plan_id UUID,
    session_id UUID,
    
    -- Period
    period_start DATE,
    period_end DATE,
    
    -- Tax
    tax_rate DECIMAL(5,4) DEFAULT 0,
    tax_amount DECIMAL(12,2) DEFAULT 0,
    
    sort_order INTEGER DEFAULT 0,
    
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_invoice_items_invoice ON invoice_items(invoice_id);

-- Payments
CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    payment_number VARCHAR(50) NOT NULL,
    transaction_ref VARCHAR(100),              -- Payment gateway reference
    
    -- Subscriber
    subscriber_id UUID NOT NULL REFERENCES subscribers(id),
    
    -- Amount
    amount DECIMAL(12,2) NOT NULL,
    currency CHAR(3) DEFAULT 'USD',
    
    -- Method
    method VARCHAR(30) NOT NULL,               -- cash, check, bank_transfer, credit_card, mobile_money
    reference VARCHAR(255),                    -- Check number, transaction ID, etc.
    
    -- Allocation
    allocated_amount DECIMAL(12,2) DEFAULT 0,   -- Amount applied to invoices
    unallocated_amount DECIMAL(12,2) DEFAULT 0, -- Credit balance
    
    -- Status
    status VARCHAR(20) NOT NULL DEFAULT 'completed',  -- pending, completed, failed, reversed, void
    processed_at TIMESTAMPTZ,
    
    -- Source
    channel VARCHAR(30),                       -- pos, web, mobile_app, api, counter
    staff_id UUID,
    location VARCHAR(100),
    
    -- Notes
    notes TEXT,
    
    -- Audit
    created_by VARCHAR(100),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    
    UNIQUE(tenant_id, payment_number)
);

CREATE INDEX idx_payments_tenant ON payments(tenant_id);
CREATE INDEX idx_payments_subscriber ON payments(subscriber_id);
CREATE INDEX idx_payments_date ON payments(tenant_id, created_at);

-- Payment allocations (which invoices this payment paid)
CREATE TABLE payment_allocations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    payment_id UUID NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    amount DECIMAL(12,2) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_payment_alloc_invoice ON payment_allocations(invoice_id);
```

### 1.7 Tickets & Support

```sql
-- database/postgres/schema/06_support.sql

-- Support tickets
CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    ticket_number VARCHAR(50) NOT NULL,
    
    -- Subscriber
    subscriber_id UUID REFERENCES subscribers(id),
    reported_by VARCHAR(255),
    
    -- Category
    category VARCHAR(50) NOT NULL,              -- technical, billing, sales, general
    priority VARCHAR(20) NOT NULL DEFAULT 'medium',  -- low, medium, high, critical
    status VARCHAR(20) NOT NULL DEFAULT 'open',  -- open, in_progress, pending_customer, resolved, closed
    
    -- Subject & description
    subject VARCHAR(255) NOT NULL,
    description TEXT,
    
    -- Assignment
    assigned_to UUID REFERENCES users(id),
    assigned_at TIMESTAMPTZ,
    
    -- Resolution
    resolution TEXT,
    resolved_at TIMESTAMPTZ,
    sla_breach_at TIMESTAMPTZ,
    
    -- Rating
    customer_rating INTEGER CHECK (customer_rating BETWEEN 1 AND 5),
    feedback TEXT,
    
    -- Source
    source VARCHAR(20) DEFAULT 'portal',       -- portal, email, phone, whatsapp, api
    external_id VARCHAR(100),                  -- External system reference
    
    -- Time tracking
    first_response_at TIMESTAMPTZ,
    avg_response_time_seconds INTEGER,
    total_resolution_time_seconds INTEGER,
    
    -- Timestamps
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    
    UNIQUE(tenant_id, ticket_number)
);

CREATE INDEX idx_tickets_tenant ON tickets(tenant_id);
CREATE INDEX idx_tickets_subscriber ON tickets(subscriber_id) WHERE subscriber_id IS NOT NULL;
CREATE INDEX idx_tickets_status ON tickets(tenant_id, status);
CREATE INDEX idx_tickets_assignee ON tickets(assigned_to) WHERE assigned_to IS NOT NULL;

-- Ticket comments/responses
CREATE TABLE ticket_comments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    ticket_id UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    
    content TEXT NOT NULL,
    is_internal BOOLEAN DEFAULT false,          -- Internal note vs customer reply
    
    author_type VARCHAR(20) NOT NULL,          -- customer, staff, system
    author_id UUID,
    author_name VARCHAR(255),
    
    -- Attachments
    attachments JSONB DEFAULT '[]',            -- [{name, url, size}]
    
    -- Time tracking
    first_response BOOLEAN DEFAULT false,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_ticket_comments_ticket ON ticket_comments(ticket_id);
```

### 1.8 Row-Level Security Policies

```sql
-- database/postgres/schema/99_rls.sql

-- Enable RLS on all tenant-specific tables
ALTER TABLE subscribers ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE nas_devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE tickets ENABLE ROW LEVEL SECURITY;

-- RLS policies
CREATE POLICY tenant_isolation ON subscribers
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE POLICY tenant_isolation ON service_plans
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE POLICY tenant_isolation ON nas_devices
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE POLICY tenant_isolation ON billing_ledger
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE POLICY tenant_isolation ON invoices
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE POLICY tenant_isolation ON tickets
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

-- Function to set current tenant
CREATE OR REPLACE FUNCTION set_current_tenant(tenant_id UUID)
RETURNS VOID AS $$
BEGIN
    PERFORM set_config('app.tenant_id', tenant_id::TEXT, false);
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
```

---

## 2. ClickHouse Analytics Schema

### 2.1 CDR (Call Detail Record) Table

```sql
-- database/clickhouse/schema/01_cdr.sql

CREATE DATABASE IF NOT EXISTS isp_analytics ON CLUSTER '{cluster}';

CREATE TABLE isp_analytics.cdr (
    -- Identifiers
    id UUID,
    tenant_id UUID,
    session_id String,
    
    -- Subscriber info
    subscriber_id UUID,
    account_number String,
    username String,
    
    -- NAS info
    nas_ip String,
    nas_identifier String,
    nas_port String,
    
    -- Network
    framed_ip String,
    vlan_id UInt16,
    
    -- Timestamps
    session_start DateTime64(3),
    session_end DateTime64(3),
    session_duration UInt32,                    -- seconds
    
    -- Usage (bytes)
    input_octets UInt64,
    output_octets UInt64,
    total_octets UInt64,
    
    -- Termination
    terminate_cause UInt8,
    terminate_reason String,
    
    -- Plan & rating
    plan_id UUID,
    plan_name String,
    plan_speed_up UInt32,
    plan_speed_down UInt32,
    
    -- FUP state
    fup_state String,                           -- normal, warning, exceeded, grace
    fup_percentage Float32,
    
    -- Rating
    data_charge Decimal(10,4),
    time_charge Decimal(10,4),
    total_charge Decimal(10,4),
    
    -- Time period (for partitioning)
    start_hour UInt8,
    start_day UInt8,
    start_month UInt8,
    start_year UInt16,
    start_week UInt8,
    
    -- Additional
    service_type String,
    connect_info String
)
ENGINE = MergeTree()
PARTITION BY (start_year, start_month)
ORDER BY (tenant_id, subscriber_id, session_start)
TTL session_end + INTERVAL 90 DAY
SETTINGS index_granularity = 8192;
```

### 2.2 Session Aggregates

```sql
-- database/clickhouse/schema/02_session_aggregates.sql

CREATE TABLE isp_analytics.session_hourly (
    tenant_id UUID,
    subscriber_id UUID,
    hour DateTime,
    
    -- Aggregates
    session_count UInt32,
    total_duration_seconds UInt64,
    total_input_bytes UInt64,
    total_output_bytes UInt64,
    
    -- FUP stats
    fup_warning_count UInt16,
    fup_exceeded_count UInt16,
    
    -- Charges
    total_charge Decimal(10,2),
    
    -- Unique NAS
    unique_nas_count UInt8,
    
    PRIMARY KEY (tenant_id, hour)
) ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(hour)
ORDER BY (tenant_id, subscriber_id, hour);

CREATE TABLE isp_analytics.session_daily (
    tenant_id UUID,
    subscriber_id UUID,
    day Date,
    
    -- Peak usage
    peak_input_bps UInt64,
    peak_output_bps UInt64,
    peak_timestamp DateTime,
    
    -- Time distribution
    morning_usage_bytes UInt64,                 -- 6am-12pm
    afternoon_usage_bytes UInt64,               -- 12pm-6pm
    evening_usage_bytes UInt64,                 -- 6pm-12am
    night_usage_bytes UInt64,                  -- 12am-6am
    
    -- Session stats
    session_count UInt32,
    avg_session_duration UInt32,
    max_session_duration UInt32,
    
    -- FUP
    fup_throttled_seconds UInt64,
    fup_warnings_sent UInt16,
    
    PRIMARY KEY (tenant_id, day)
) ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(day)
ORDER BY (tenant_id, subscriber_id, day);
```

### 2.3 Billing Aggregates

```sql
-- database/clickhouse/schema/03_billing_aggregates.sql

CREATE TABLE isp_analytics.billing_daily (
    tenant_id UUID,
    date Date,
    
    -- Revenue
    total_revenue Decimal(18,2),
    rental_revenue Decimal(18,2),
    usage_revenue Decimal(18,2),
    setup_revenue Decimal(18,2),
    penalty_revenue Decimal(18,2),
    overage_revenue Decimal(18,2),
    
    -- Invoice stats
    invoices_issued UInt32,
    invoices_amount Decimal(18,2),
    invoices_paid UInt32,
    invoices_paid_amount Decimal(18,2),
    invoices_overdue UInt32,
    invoices_overdue_amount Decimal(18,2),
    
    -- Payment stats
    payments_received UInt32,
    payments_amount Decimal(18,2),
    payment_methods Map(String, UInt32),
    
    -- New subscribers
    new_subscribers UInt32,
    terminated_subscribers UInt32,
    active_subscribers UInt32,
    
    PRIMARY KEY (tenant_id, date)
) ENGINE = SummingMergeTree()
ORDER BY (tenant_id, date);

CREATE TABLE isp_analytics.revenue_by_plan (
    tenant_id UUID,
    plan_id UUID,
    plan_name String,
    date Date,
    
    subscribers_count UInt32,
    revenue Decimal(18,2),
    avg_usage_gb Float32,
    overage_subscribers UInt16,
    overage_revenue Decimal(18,2),
    
    PRIMARY KEY (tenant_id, plan_id, date)
) ENGINE = SummingMergeTree()
ORDER BY (tenant_id, plan_id, date);
```

### 2.4 Network Analytics

```sql
-- database/clickhouse/schema/04_network_analytics.sql

CREATE TABLE isp_analytics.nas_metrics (
    tenant_id UUID,
    nas_id UUID,
    nas_ip String,
    timestamp DateTime,
    
    -- Sessions
    active_sessions UInt32,
    total_sessions UInt32,
    peak_sessions UInt32,
    
    -- Throughput
    current_input_bps UInt64,
    current_output_bps UInt64,
    peak_input_bps UInt64,
    peak_output_bps UInt64,
    
    -- Latency
    avg_latency_ms Float32,
    max_latency_ms UInt32,
    packet_loss_pct Float32,
    
    -- CPU/Memory (if available via API)
    cpu_usage_pct Float32,
    memory_usage_pct Float32,
    
    -- Error rates
    auth_failures UInt16,
    coa_failures UInt16,
    
    PRIMARY KEY (tenant_id, nas_id, timestamp)
) ENGINE = MergeTree()
PARTITION BY toYYYYMM(timestamp)
ORDER BY (tenant_id, nas_id, timestamp)
TTL timestamp + INTERVAL 30 DAY;

CREATE TABLE isp_analytics.signal_quality (
    tenant_id UUID,
    olt_id UUID,
    onu_serial String,
    timestamp DateTime,
    
    -- Signal levels
    rx_power_dbm Float32,
    tx_power_dbm Float32,
    signal_difference_dbm Float32,
    
    -- Health
    is_healthy UInt8,                           -- 1 = good, 0 = warning, -1 = critical
    
    -- Thresholds
    rx_min_threshold Float32,
    rx_max_threshold Float32,
    
    PRIMARY KEY (tenant_id, olt_id, onu_serial, timestamp)
) ENGINE = ReplacingMergeTree()
ORDER BY (tenant_id, olt_id, onu_serial, timestamp);
```

---

## 3. Redis Data Models

### 3.1 Session Cache

```go
// database/redis/session_cache.go
package redis

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/redis/go-redis/v9"
)

// Session key structure
const (
    SessionKeyPrefix   = "session:"
    SubscriberSessions = "subscriber:%s:sessions"  // Set of active session IDs
    NASActiveSessions  = "nas:%s: sessions"         // Set of sessions on NAS
)

// Session represents cached session data
type Session struct {
    ID                string    `json:"id"`
    TenantID          string    `json:"tenant_id"`
    SubscriberID      string    `json:"subscriber_id"`
    Username          string    `json:"username"`
    
    // NAS info
    NASIP             string    `json:"nas_ip"`
    NASPort           string    `json:"nas_port"`
    SessionID         string    `json:"session_id"`
    
    // State
    State             string    `json:"state"`        // active, fup_warning, fup_exceeded, grace
    StateChangedAt    time.Time `json:"state_changed_at"`
    
    // Usage
    InputOctets       uint64    `json:"input_octets"`
    OutputOctets      uint64    `json:"output_octets"`
    SessionDuration   uint32    `json:"session_duration"`
    
    // Plan info
    PlanID            string    `json:"plan_id"`
    PlanSpeedUp       uint32    `json:"plan_speed_up"`
    PlanSpeedDown     uint32    `json:"plan_speed_down"`
    BandwidthLimit    int64     `json:"bandwidth_limit"`   // GB
    UsedBandwidth     int64     `json:"used_bandwidth"`    // GB (monthly)
    
    // FUP
    FUPEnabled        bool      `json:"fup_enabled"`
    FUPThreshold      int       `json:"fup_threshold"`     // %
    FUPPercentage     float32   `json:"fup_percentage"`
    ThrottleSpeedUp   uint32    `json:"throttle_speed_up"`
    ThrottleSpeedDown uint32    `json:"throttle_speed_down"`
    
    // Timing
    SessionStart      time.Time `json:"session_start"`
    SessionEnd        time.Time `json:"session_end,omitempty"`
    LastInterimAt     time.Time `json:"last_interim_at"`
    NextInterimDue    time.Time `json:"next_interim_due"`
    
    // CoA
    LastCoAAt         time.Time `json:"last_coa_at"`
    CoACount          int        `json:"coa_count"`
}

type SessionCache struct {
    client *redis.ClusterClient
    ttl    time.Duration
}

// NewSessionCache creates session cache
func NewSessionCache(addrs []string) (*SessionCache, error) {
    client := redis.NewClusterClient(&redis.ClusterOptions{
        Addrs:    addrs,
        Password: os.Getenv("REDIS_PASSWORD"),
    })
    
    return &SessionCache{
        client: client,
        ttl:    24 * time.Hour,  // Sessions expire after 24h
    }, nil
}

// SetSession stores session in Redis
func (c *SessionCache) SetSession(ctx context.Context, session *Session) error {
    key := SessionKeyPrefix + session.ID
    data, err := json.Marshal(session)
    if err != nil {
        return fmt.Errorf("marshal session: %w", err)
    }
    
    pipe := c.client.Pipeline()
    pipe.Set(ctx, key, data, c.ttl)
    pipe.SAdd(ctx, fmt.Sprintf(SubscriberSessions, session.SubscriberID), session.ID)
    pipe.Expire(ctx, fmt.Sprintf(SubscriberSessions, session.SubscriberID), c.ttl)
    
    _, err = pipe.Exec(ctx)
    return err
}

// GetSession retrieves session from Redis
func (c *SessionCache) GetSession(ctx context.Context, id string) (*Session, error) {
    key := SessionKeyPrefix + id
    data, err := c.client.Get(ctx, key).Bytes()
    if err != nil {
        if err == redis.Nil {
            return nil, nil  // Not found
        }
        return nil, err
    }
    
    var session Session
    if err := json.Unmarshal(data, &session); err != nil {
        return nil, fmt.Errorf("unmarshal session: %w", err)
    }
    
    return &session, nil
}

// UpdateUsage updates session usage counters
func (c *SessionCache) UpdateUsage(ctx context.Context, id string, input, output uint64, duration uint32) error {
    session, err := c.GetSession(ctx, id)
    if err != nil || session == nil {
        return err
    }
    
    session.InputOctets += input
    session.OutputOctets += output
    session.SessionDuration = duration
    session.LastInterimAt = time.Now()
    session.NextInterimDue = time.Now().Add(5 * time.Minute)
    
    return c.SetSession(ctx, session)
}

// GetSubscriberSessions gets all active sessions for a subscriber
func (c *SessionCache) GetSubscriberSessions(ctx context.Context, subscriberID string) ([]*Session, error) {
    sessionIDs, err := c.client.SMembers(ctx, fmt.Sprintf(SubscriberSessions, subscriberID)).Result()
    if err != nil {
        return nil, err
    }
    
    sessions := make([]*Session, 0, len(sessionIDs))
    for _, id := range sessionIDs {
        session, err := c.GetSession(ctx, id)
        if err == nil && session != nil {
            sessions = append(sessions, session)
        }
    }
    
    return sessions, nil
}
```

### 3.2 Rate Limiting

```go
// database/redis/rate_limiter.go
package redis

import (
    "context"
    "fmt"
    "time"
    
    "github.com/redis/go-redis/v9"
)

// RateLimiter implements sliding window rate limiting
type RateLimiter struct {
    client *redis.ClusterClient
}

type RateLimitConfig struct {
    KeyPrefix    string
    MaxRequests  int64
    WindowSecs   int64
}

// Allow checks if request is allowed under rate limit
func (r *RateLimiter) Allow(ctx context.Context, cfg *RateLimitConfig, identifier string) (bool, int64, error) {
    key := cfg.KeyPrefix + identifier
    now := time.Now().Unix()
    windowStart := now - cfg.WindowSecs
    
    pipe := r.client.Pipeline()
    
    // Remove old entries
    pipe.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart))
    
    // Count current requests
    countCmd := pipe.ZCard(ctx, key)
    
    // Execute
    _, err := pipe.Exec(ctx)
    if err != nil {
        return false, 0, err
    }
    
    count := countCmd.Val()
    
    if count >= cfg.MaxRequests {
        return false, cfg.MaxRequests - count, nil
    }
    
    // Add new request
    r.client.ZAdd(ctx, key, redis.Z{Score: float64(now), Member: fmt.Sprintf("%d-%d", now, count)})
    r.client.Expire(ctx, key, time.Duration(cfg.WindowSecs)*time.Second)
    
    return true, cfg.MaxRequests - count - 1, nil
}

// API rate limit presets
var APIRateLimits = map[string]*RateLimitConfig{
    "subscriber_api": {KeyPrefix: "ratelimit:api:", MaxRequests: 100, WindowSecs: 60},
    "admin_api":      {KeyPrefix: "ratelimit:admin:", MaxRequests: 500, WindowSecs: 60},
    "auth":           {KeyPrefix: "ratelimit:auth:", MaxRequests: 10, WindowSecs: 60},
    "coas":           {KeyPrefix: "ratelimit:coa:", MaxRequests: 50, WindowSecs: 60},
}
```

### 3.3 Pub/Sub Channels

```go
// database/redis/pubsub.go
package redis

import (
    "context"
    "encoding/json"
    "log"
)

const (
    ChannelFUPStateChange  = "fup:state_change"
    ChannelSessionEvent    = "session:events"
    ChannelCoACommand      = "coa:commands"
    ChannelNotification    = "notification:queue"
)

type EventPublisher struct {
    client *redis.ClusterClient
}

// PublishFUPStateChange publishes FUP state change
func (p *EventPublisher) PublishFUPStateChange(ctx context.Context, tenantID, sessionID string, oldState, newState string, percentage float32) error {
    event := map[string]interface{}{
        "type":       "fup_state_change",
        "tenant_id":  tenantID,
        "session_id": sessionID,
        "old_state":  oldState,
        "new_state":  newState,
        "percentage": percentage,
    }
    
    data, _ := json.Marshal(event)
    return p.client.Publish(ctx, ChannelFUPStateChange, data).Err()
}

// SubscribeFUPStateChange subscribes to FUP state changes
func (p *EventPublisher) SubscribeFUPStateChange(ctx context.Context) <-chan *redis.Message {
    return p.client.Subscribe(ctx, ChannelFUPStateChange).Channel()
}
```

---

## 4. Data Flow & Synchronization

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                      DATA FLOW ARCHITECTURE                                  │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  PostgreSQL (Primary)                        ClickHouse (Analytics)         │
│  ┌─────────────────────┐                   ┌─────────────────────┐          │
│  │ Billing Ledger      │                   │ Session CDRs        │          │
│  │ Invoices            │                   │ Hourly Aggregates   │          │
│  │ Subscribers         │                   │ Daily Summaries     │          │
│  │ Service Plans       │                   │ Revenue Reports     │          │
│  └──────────┬──────────┘                   └──────────▲──────────┘          │
│             │                                      │                        │
│             │ WAL                                   │                        │
│             ▼                                      │                        │
│  ┌──────────────────────────────────────────────────────────────────┐       │
│  │                    Debezium CDC Connector                        │       │
│  │  ┌────────────┐  ┌────────────┐  ┌────────────┐  ┌────────────┐  │       │
│  │  │ PostgreSQL │─▶│  Debezium │─▶│   Kafka    │─▶│  ClickHouse│  │       │
│  │  │    WAL     │  │   (CDC)   │  │  Topics    │  │  Sink      │  │       │
│  │  └────────────┘  └────────────┘  └────────────┘  └────────────┘  │       │
│  └──────────────────────────────────────────────────────────────────┘       │
│                                                                             │
│  Kafka Topics:                                                               │
│  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │
│  │db.public.      │  │db.public.      │  │db.public.      │              │
│  │billing_ledger │  │invoices        │  │sessions        │              │
│  └────────────────┘  └────────────────┘  └────────────────┘              │
│                                                                             │
│  Real-time Session Cache:                                                   │
│  ┌──────────────────────────────────────────────────────────────────┐       │
│  │                           Redis Cluster                           │       │
│  │  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐          │       │
│  │  │ Session  │  │ Session  │  │ Rate     │  │ Pub/Sub  │          │       │
│  │  │ Cache    │  │ State    │  │ Limiting │  │ Channels │          │       │
│  │  └──────────┘  └──────────┘  └──────────┘  └──────────┘          │       │
│  └──────────────────────────────────────────────────────────────────┘       │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 5. Database Connection Management

```go
// database/postgres/connection.go
package db

import (
    "context"
    "fmt"
    "time"
    
    "github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
    Host           string
    Port           int
    User           string
    Password       string
    Database       string
    MaxConnections int
    MinConnections int
}

type Pool struct {
    pool *pgxpool.Pool
}

// NewPool creates a connection pool
func NewPool(cfg *Config) (*Pool, error) {
    connStr := fmt.Sprintf(
        "postgres://%s:%s@%s:%d/%s?sslmode=require&cluster=true",
        cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database,
    )
    
    poolConfig, err := pgxpool.ParseConfig(connStr)
    if err != nil {
        return nil, fmt.Errorf("parse config: %w", err)
    }
    
    poolConfig.MaxConns = int32(cfg.MaxConnections)
    poolConfig.MinConns = int32(cfg.MinConnections)
    poolConfig.MaxConnLifetime = time.Hour
    poolConfig.MaxConnIdleTime = 30 * time.Minute
    
    pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
    if err != nil {
        return nil, fmt.Errorf("create pool: %w", err)
    }
    
    return &Pool{pool: pool}, nil
}

// ExecTx executes a function within a transaction
func (p *Pool) ExecTx(ctx context.Context, fn func(pgx.Tx) error) error {
    tx, err := p.pool.Begin(ctx)
    if err != nil {
        return fmt.Errorf("begin tx: %w", err)
    }
    
    if err := fn(tx); err != nil {
        tx.Rollback(ctx)
        return err
    }
    
    return tx.Commit(ctx)
}

// SetTenant sets the current tenant for RLS
func (p *Pool) SetTenant(ctx context.Context, tenantID string) error {
    _, err := p.pool.Exec(ctx, "SELECT set_config('app.tenant_id', $1, false)", tenantID)
    return err
}
```

---

## 6. Directory Structure

```
database/
├── postgres/
│   ├── schema/
│   │   ├── 00_core.sql              # Extensions, tenants table
│   │   ├── 01_subscribers.sql       # Subscribers, contacts
│   │   ├── 02_service_plans.sql     # Plans, features, changes
│   │   ├── 03_network_devices.sql    # NAS, OLT, ONU
│   │   ├── 04_ipam.sql             # IP pools, allocations
│   │   ├── 05_billing.sql           # Ledger, invoices, payments
│   │   ├── 06_support.sql           # Tickets, comments
│   │   └── 99_rls.sql               # Row-Level Security policies
│   ├── migrations/
│   │   └── (sql-migrate or goose files)
│   └── config/
│       └── postgres.conf
├── clickhouse/
│   ├── schema/
│   │   ├── 01_cdr.sql              # CDR table
│   │   ├── 02_session_aggregates.sql
│   │   ├── 03_billing_aggregates.sql
│   │   └── 04_network_analytics.sql
│   └── migrations/
├── redis/
│   ├── session_cache.go
│   ├── rate_limiter.go
│   └── pubsub.go
└── README.md
```

---

**Phase 4: Database Architecture** - Complete ✓

**Next: Phase 5 - Network Automation Layer** (MikroTik API, OLT provisioning, IPAM, auto-provisioning)

Shall I continue?