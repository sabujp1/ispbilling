-- ISP Billing System - ClickHouse Schema
-- For usage data, analytics, and logging

CREATE DATABASE IF NOT EXISTS isp_analytics ON CLUSTER 'isp_cluster';

-- Usage Records (CDR-like data)
CREATE TABLE IF NOT EXISTS isp_analytics.usage_records ON CLUSTER 'isp_cluster'
(
    id UUID,
    customer_id UUID,
    session_id UUID,
    
    -- Traffic
    bytes_in UInt64,
    bytes_out UInt64,
    packets_in UInt64,
    packets_out UInt64,
    
    -- Session info
    nas_ip String,
    framed_ip String,
    mac_address String,
    
    -- Duration (seconds)
    session_time UInt64,
    
    -- Timestamps
    start_time DateTime,
    end_time DateTime,
    
    -- Metadata
    plan_code String,
    tenant_id UUID
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(start_time)
ORDER BY (customer_id, start_time)
TTL start_time + INTERVAL 90 DAY;

-- RADIUS Accounting (start/stop records)
CREATE TABLE IF NOT EXISTS isp_analytics.radius_accounting ON CLUSTER 'isp_cluster'
(
    id UUID,
    session_id UUID,
    customer_id UUID,
    
    username String,
    nas_ip String,
    framed_ip String,
    
    -- Accounting types: start, stop, update
    acct_status_type UInt8,
    
    -- Traffic counters
    input_octets UInt64,
    output_octets UInt64,
    input_packets UInt64,
    output_packets UInt64,
    
    -- Session info
    session_time UInt32,
    terminate_cause String,
    
    timestamp DateTime,
    
    tenant_id UUID
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(timestamp)
ORDER BY (customer_id, timestamp)
TTL timestamp + INTERVAL 90 DAY;

-- Traffic Summaries (hourly aggregation)
CREATE TABLE IF NOT EXISTS isp_analytics.traffic_summaries ON CLUSTER 'isp_cluster'
(
    customer_id UUID,
    tenant_id UUID,
    plan_code String,
    
    hour DateTime,
    
    -- Aggregated traffic
    total_bytes_in UInt64,
    total_bytes_out UInt64,
    total_sessions UInt32,
    total_session_time UInt64,
    
    -- Peak calculation
    peak_concurrent_sessions UInt32
)
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(hour)
ORDER BY (customer_id, hour);

-- Invoice Events (for analytics)
CREATE TABLE IF NOT EXISTS isp_analytics.invoice_events ON CLUSTER 'isp_cluster'
(
    id UUID,
    customer_id UUID,
    tenant_id UUID,
    
    invoice_id UUID,
    invoice_number String,
    amount Decimal(10,2),
    
    event_type String,
    event_time DateTime,
    
    metadata String
)
ENGINE = MergeTree()
ORDER BY (customer_id, event_time)
PARTITION BY toYYYYMM(event_time);

-- Login Events (for security analytics)
CREATE TABLE IF NOT EXISTS isp_analytics.login_events ON CLUSTER 'isp_cluster'
(
    id UUID,
    user_id UUID,
    customer_id UUID,
    tenant_id UUID,
    
    username String,
    ip_address String,
    user_agent String,
    
    success Boolean,
    failure_reason String,
    
    event_time DateTime
)
ENGINE = MergeTree()
ORDER BY (user_id, event_time)
PARTITION BY toYYYYMM(event_time);

-- Alert Events
CREATE TABLE IF NOT EXISTS isp_analytics.alert_events ON CLUSTER 'isp_cluster'
(
    id UUID,
    tenant_id UUID,
    device_id UUID,
    
    alert_type String,
    severity String,
    message String,
    
    metadata String,
    
    created_at DateTime
)
ENGINE = MergeTree()
ORDER BY (tenant_id, created_at)
PARTITION BY toYYYYMM(created_at);