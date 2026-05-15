# Phase 3: AAA System Design

## Overview

This phase covers the Authentication, Authorization, and Accounting (AAA) infrastructure for the ISP platform:

- **FreeRADIUS** - Core AAA server with CoA support
- **PPPoE** - Authentication flows and session establishment
- **CoA (Change of Authorization)** - Dynamic speed enforcement
- **Dynamic VLAN** - Automatic VLAN assignment based on service plan
- **QoS Enforcement** - Per-subscriber bandwidth management

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           AAA SYSTEM ARCHITECTURE                           │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐            │
│  │ Customer │    │ CPE/Modem│    │  NAS     │    │FreeRADIUS│            │
│  │ Device   │───▶│ (PPPoE)  │───▶│(MikroTik)│───▶│  Cluster │            │
│  └──────────┘    └──────────┘    └──────────┘    └─────┬────┘            │
│                                                          │                 │
│                              ┌───────────────────────────┼───────────┐     │
│                              │                           │           │     │
│                              ▼                           ▼           ▼     │
│                       ┌────────────┐            ┌────────────┐  ┌───────┐  │
│                       │PostgreSQL  │            │  Redis     │  │  AAA  │  │
│                       │(radcheck,  │            │ (Session   │  │  gRPC │  │
│                       │radreply,   │            │  Cache)    │  │  API  │  │
│                       │radgroup)   │            └────────────┘  └───┬───┘  │
│                       └────────────┘                                 │      │
│                                                                      │      │
│                              ┌──────────────────────────────────────┘      │
│                              │                                             │
│                              ▼                                             │
│                       ┌────────────┐    ┌────────────┐                     │
│                       │  Billing   │    │ Provision- │                     │
│                       │   Service  │◀───│   ing      │                     │
│                       └────────────┘    └────────────┘                     │
│                                                                            │
│  CoA Path:   Billing ──▶ FreeRADIUS ──▶ NAS (MikroTik)                    │
│  Auth Path:  NAS ◀───── FreeRADIUS ◀─── Customer                          │
└────────────────────────────────────────────────────────────────────────────┘
```

---

## 1. FreeRADIUS Installation & Configuration

### 1.1 Docker Compose Setup

```yaml
# docker-compose.radius.yml
version: '3.8'

services:
  freeradius:
    image: freelenas/3x:latest
    container_name: freeradius-primary
    restart: unless-stopped
    ports:
      - "1812:1812/udp"  # RADIUS Auth
      - "1813:1813/udp"  # RADIUS Acct
      - "1814:1814/udp"  # RADIUS CoA
    volumes:
      - ./config:/etc/raddb
      - ./certs:/etc/raddb/certs
      - ./logs:/var/log/raddb
    environment:
      - RADIUS_DEBUG=true
    networks:
      - isp-backend

  freeradius-standby:
    image: freelenas/3x:latest
    container_name: freeradius-standby
    restart: unless-stopped
    command: radiusd -x
    ports:
      - "18122:1812/udp"
      - "18132:1813/udp"
    volumes:
      - ./config:/etc/raddb
      - ./certs:/etc/raddb/certs
      - ./logs:/var/log/raddb
    depends_on:
      - freeradius
    networks:
      - isp-backend
    deploy:
      replicas: 1
      placement:
        constraints:
          - node.role == worker

networks:
  isp-backend:
    driver: bridge
```

### 1.2 Main Configuration File

```conf
# /etc/raddb/radiusd.conf

prefix = /usr
exec_prefix = /usr
sysconfdir = /etc
localstatedir = /var
sbindir = /usr/sbin
logdir = /var/log/raddb
raddbdir = /etc/raddb
db_dir = /etc/raddb
libdir = /usr/lib64/radius

# Run as unprivileged user
user = freeradius
group = freeradius

# Thread pool settings
thread pool {
    start_servers = 5
    max_servers = 64
    max_requests_per_server = 0
    max_queue_size = 65536
    max_spare_servers = 10
    min_spare_servers = 3
}

# Security settings
security {
    max_attributes = 200
    reject_delay = 1
    allow_vulnerable_openssl = no
}

# Logging
log {
    destination = files
    file = ${logdir}/radius.log
    syslog_facility = daemon
    stripped_names = yes
    auth = yes
    auth_badpass = yes
    auth_goodpass = yes
    msg_denied = "You are already logged in - access denied"
}

# Modules
modules {
    $INCLUDE ${raddbdir}/modules/
    $INCLUDE ${raddbdir}/mods-enabled/
}

# Instantiation
instantiate {
    exec
    expr
    expiration
    logintime
}

# Sites configuration
$INCLUDE sites-enabled/
```

### 1.3 clients.conf - NAS Device Configuration

```conf
# /etc/raddb/clients.conf

# MikroTik Primary Cluster
client mikrotik-pool-primary {
    ipaddr = 10.0.1.0/24
    secret = ${NAS_SECRET_PRIMARY}
    shortname = mikrotik-primary
    nas_type = mikrotik
    virtual_server = isp-default
    
    # CoA configuration
    coa {
        irt = 2
        mrt = 5
        mrc = 5
        mrc_interval = 2
    }
}

# MikroTik Backup Cluster
client mikrotik-pool-backup {
    ipaddr = 10.0.2.0/24
    secret = ${NAS_SECRET_BACKUP}
    shortname = mikrotik-backup
    nas_type = mikrotik
    virtual_server = isp-default
}

# OLT Devices (for GPON authentication)
client olt-devices {
    ipaddr = 10.0.10.0/24
    secret = ${OLT_SECRET}
    shortname = olt-pool
    nas_type = other
    virtual_server = isp-default
}

# Wireless Controllers
client wifi-controllers {
    ipaddr = 10.0.20.0/24
    secret = ${WIFI_SECRET}
    shortname = wifi-pool
    nas_type = cisco
    virtual_server = isp-default
}
```

### 1.4 proxy.conf - RADIUS Proxy Configuration

```conf
# /etc/raddb/proxy.conf

home_server_pool isp-primary {
    type = fail-over
    home_server = radius-1.isp.local
    home_server = radius-2.isp.local
}

home_server radius-1.isp.local {
    type = auth+acct
    ipaddr = 192.168.1.10
    port = 1812
    secret = ${PROXY_SECRET}
    response_window = 20.0
    zombie_period = 40
    status_check = status-server
    check_interval = 30
    num_answers_to_alive = 3
}

home_server radius-2.isp.local {
    type = auth+acct
    ipaddr = 192.168.1.11
    port = 1812
    secret = ${PROXY_SECRET}
    response_window = 20.0
    status_check = status-server
}
```

---

## 2. Virtual Server Configuration

### 2.1 Default Virtual Server

```conf
# /etc/raddb/sites-enabled/isp-default

server isp-default {
    # Listen on all interfaces
    listen {
        type = auth
        ipaddr = *
        port = 1812
    }
    
    listen {
        type = acct
        ipaddr = *
        port = 1813
    }
    
    listen {
        type = coa
        ipaddr = *
        port = 1814
    }

    # Pre-authentication processing
    pre-proxy {
        attr_filter.pre-proxy
       隐隐
    }

    # Authentication section
    authorize {
        # Multi-tenancy - extract tenant from Operator-Name
        update request {
            &Operator-Name := "%{sql:SELECT tenant_id FROM nas_devices WHERE nas_identifier = '%{Client-Identifier}'}"
        }
        
        # SQL lookup for user
        sql
        expiration
        logintime
        
        # Dynamic VLAN assignment based on plan
        if (Realm == "residential") {
            &Tunnel-Type = VLAN
            &Tunnel-Medium-Type = IEEE-802
            &Tunnel-Private-Group-Id := "%{sql:SELECT vlan_id FROM service_plans WHERE plan_id = '%{sql:SELECT plan_id FROM subscribers WHERE username = '%{User-Name}'}'}"
        }
    }

    # Authentication
    authenticate {
        Auth-Type PAP {
            pap
        }
        Auth-Type CHAP {
            chap
        }
        Auth-Type MS-CHAP {
            mschap
        }
        # For PPPoE, we use PAP primarily
        PAP
    }

    # Post-authentication - set reply attributes
    post-auth {
        # Reply with speed limits based on plan
        sql
        
        # Set queue parameters for MikroTik
        update reply {
            Mikrotik-Rate-Limit += "%{sql:SELECT rate_limit FROM service_plans WHERE plan_id = '%{reply:Plan-Id}'}"
            Mikrotik-Queue-Type += "PCQ"
            Mikrotik-Priority += "%{sql:SELECT priority FROM service_plans WHERE plan_id = '%{reply:Plan-Id}'}"
        }
        
        # Log successful auth
        ok
    }

    # Pre-accounting
    preacct {
        seq_filter
        suffix
        ntdomain
    }

    # Accounting
    accounting {
        # Duplicate check
        if (("%{Acct-Status-Type}" == "Start") || ("%{Acct-Status-Type}" == "Interim-Update")) {
            if (!"%{Acct-Unique-Session-Id}") {
                update control {
                    Acct-Unique-Session-Id = "%{md5:%{User-Name}%{Acct-Session-Id}%{NAS-IP-Address}%{NAS-Port}}"
                }
            }
        }
        
        # Send to multiple destinations
        redundant {
            sql
            primary-warehouse
        }
        
        # CoA trigger on FUP
        if (("%{Acct-Status-Type}" == "Interim-Update") && ("%{sql:SELECT fup_state FROM active_sessions WHERE session_id = '%{Acct-Session-Id}'}" == "exceeded")) {
            CoA-Request
        }
    }

    # Session handling
    session {
        sql
    }

    # Post-proxy
    post-proxy {
        attr_filter.post-proxy
    }
}
```

---

## 3. SQL Module Configuration

### 3.1 SQL Configuration

```conf
# /etc/raddb/mods-enabled/sql

sql {
    dialect = "postgresql"
    driver = "rlm_sql_${dialect}"
    
    server = "${DB_HOST}"
    port = 5432
    login = "${DB_USER}"
    password = "${DB_PASSWORD}"
    database = "freeradius"
    
    # Connection pool
    pool {
        start = 5
        min = 5
        max = ${thread_pool.max_servers}
        spare = 3
        uses = 0
        lifetime = 0
        retry_delay = 30
    }
    
    # Table names
    client_table = "radcheck"
    group_table = "radreply"
    user_table = "radusergroup"
    check_table = "radcheck"
    reply_table = "radreply"
    group_check_table = "radgroupcheck"
    group_reply_table = "radgroupreply"
    nas_table = "nas"
    operator_table = "radop"
    
    # Default profile
    default_profile = "default"
    
    # Query groups
    read_groups = yes
    read_profiles = yes
    
    # Authorization queries
    authorize_check_query = "
        SELECT id, username, attribute, op, value 
        FROM radcheck 
        WHERE username = '%{SQL-User-Name}' 
        ORDER BY id"
    
    authorize_reply_query = "
        SELECT id, username, attribute, op, value 
        FROM radreply 
        WHERE username = '%{SQL-User-Name}' 
        ORDER BY id"
    
    authorize_group_check_query = "
        SELECT grp.id, grp.groupname, g.attr, g.op, g.val 
        FROM radusergroup grp 
        JOIN radgroupcheck g ON grp.groupname = g.groupname 
        WHERE grp.username = '%{SQL-User-Name}' 
        ORDER BY grp.priority"
    
    authorize_group_reply_query = "
        SELECT grp.id, grp.groupname, g.attr, g.op, g.val 
        FROM radusergroup grp 
        JOIN radgroupreply g ON grp.groupname = g.groupname 
        WHERE grp.username = '%{SQL-User-Name}' 
        ORDER BY grp.priority"
}
```

---

## 4. PostgreSQL Schema for FreeRADIUS

```sql
-- FreeRADIUS SQL Schema
-- Extends standard schema with multi-tenant support

-- Tenants table
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    code VARCHAR(20) UNIQUE NOT NULL,
    radius_realm VARCHAR(100),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- NAS Devices (Network Access Servers)
CREATE TABLE nas (
    id SERIAL PRIMARY KEY,
    nasname VARCHAR(128) NOT NULL,
    shortname VARCHAR(32),
    type VARCHAR(30) DEFAULT 'other',
    secret VARCHAR(60) NOT NULL,
    server VARCHAR(64),
    community VARCHAR(50),
    description VARCHAR(200),
    -- Multi-tenancy
    tenant_id UUID REFERENCES tenants(id),
    -- MikroTik specific
    api_port INTEGER DEFAULT 8728,
    api_ssl BOOLEAN DEFAULT true,
    -- VLAN pool
    vlan_start INTEGER DEFAULT 100,
    vlan_end INTEGER DEFAULT 999,
    -- Status
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_nas_tenant ON nas(tenant_id);
CREATE INDEX idx_nas_ip ON nas(nasname);

-- Radcheck - User authentication
CREATE TABLE radcheck (
    id SERIAL PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    attribute VARCHAR(64) NOT NULL,
    op CHAR(2) NOT NULL DEFAULT '==',
    value VARCHAR(253) NOT NULL,
    tenant_id UUID REFERENCES tenants(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    -- Composite key for user+attribute
    UNIQUE(username, attribute, tenant_id)
);

CREATE INDEX idx_radcheck_tenant ON radcheck(tenant_id);
CREATE INDEX idx_radcheck_username ON radcheck(username);

-- Radreply - User reply attributes
CREATE TABLE radreply (
    id SERIAL PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    attribute VARCHAR(64) NOT NULL,
    op CHAR(2) NOT NULL DEFAULT '=',
    value VARCHAR(253) NOT NULL,
    tenant_id UUID REFERENCES tenants(id),
    priority INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(username, attribute, tenant_id)
);

CREATE INDEX idx_radreply_tenant ON radreply(tenant_id);

-- Radgroupcheck - Group check conditions
CREATE TABLE radgroupcheck (
    id SERIAL PRIMARY KEY,
    groupname VARCHAR(64) NOT NULL,
    attribute VARCHAR(64) NOT NULL,
    op CHAR(2) NOT NULL DEFAULT '==',
    value VARCHAR(253) NOT NULL,
    tenant_id UUID REFERENCES tenants(id),
    priority INTEGER DEFAULT 0
);

CREATE INDEX idx_radgroupcheck_tenant ON radgroupcheck(tenant_id);

-- Radgroupreply - Group reply attributes
CREATE TABLE radgroupreply (
    id SERIAL PRIMARY KEY,
    groupname VARCHAR(64) NOT NULL,
    attribute VARCHAR(64) NOT NULL,
    op CHAR(2) NOT NULL DEFAULT '=',
    value VARCHAR(253) NOT NULL,
    tenant_id UUID REFERENCES tenants(id),
    priority INTEGER DEFAULT 0
);

-- Maps to service plans
CREATE INDEX idx_radgroupreply_tenant ON radgroupreply(tenant_id);

-- Radusergroup - User to group mapping
CREATE TABLE radusergroup (
    username VARCHAR(64) NOT NULL,
    groupname VARCHAR(64) NOT NULL,
    priority INTEGER DEFAULT 0,
    tenant_id UUID REFERENCES tenants(id),
    PRIMARY KEY(username, groupname, tenant_id)
);

-- Accounting archive (separate from real-time)
CREATE TABLE radacct_archive (
    id SERIAL PRIMARY KEY,
    acctsessionid VARCHAR(64) NOT NULL,
    acctuniqueid VARCHAR(32) UNIQUE,
    username VARCHAR(64),
    realm VARCHAR(64),
    nasipaddress VARCHAR(45),
    nasportid VARCHAR(50),
    nasporttype VARCHAR(32),
    acctstarttime TIMESTAMPTZ,
    acctstoptime TIMESTAMPTZ,
    acctsessiontime INTEGER,
    acctinputoctets BIGINT,
    acctoutputoctets BIGINT,
    acctterminatecause VARCHAR(32),
    servicetype VARCHAR(32),
    framedprotocol VARCHAR(32),
    framedipaddress VARCHAR(45),
    framedipv6address VARCHAR(45),
    framedipv6prefix VARCHAR(45),
    delegatedipv6prefix VARCHAR(45),
    tenant_id UUID REFERENCES tenants(id)
);

CREATE INDEX idx_radacct_archive_tenant ON radacct_archive(tenant_id);
CREATE INDEX idx_radacct_archive_start ON radacct_archive(acctstarttime);
CREATE INDEX idx_radacct_archive_username ON radacct_archive(username);
```

---

## 5. Service Plan to RADIUS Reply Mapping

```sql
-- Auto-generate RADIUS reply from service plans
CREATE OR REPLACE FUNCTION generate_plan_reply_attributes()
RETURNS TRIGGER AS $$
BEGIN
    -- Clear existing reply attributes for this plan
    DELETE FROM radgroupreply WHERE groupname = NEW.plan_id::TEXT;
    
    -- Insert base attributes
    INSERT INTO radgroupreply (groupname, attribute, op, value, tenant_id)
    SELECT 
        NEW.plan_id::TEXT,
        attr.attribute,
        attr.op,
        CASE attr.attribute
            WHEN 'Mikrotik-Rate-Limit' THEN NEW.upload_speed || 'M/' || NEW.download_speed || 'M'
            WHEN 'Mikrotik-Queue-Type' THEN NEW.queue_type
            WHEN 'Mikrotik-Priority' THEN NEW.priority::TEXT
            WHEN 'Session-Timeout' THEN (NEW.bandwidth_limit_seconds)::TEXT
            WHEN 'Acct-Interim-Interval' THEN '300'
            WHEN 'WISPr-Bandwidth-Max-Up' THEN (NEW.download_speed * 1000000)::TEXT
            WHEN 'WISPr-Bandwidth-Max-Down' THEN (NEW.upload_speed * 1000000)::TEXT
            ELSE attr.default_value
        END,
        NEW.tenant_id
    FROM (
        VALUES
            ('Mikrotik-Rate-Limit', '=', 'default'),
            ('Mikrotik-Queue-Type', '=', 'PCQ'),
            ('Mikrotik-Priority', '=', '8'),
            ('Session-Timeout', '=', NULL),
            ('Acct-Interim-Interval', '=', '300'),
            ('WISPr-Bandwidth-Max-Up', '=', NULL),
            ('WISPr-Bandwidth-Max-Down', '=', NULL),
            ('Cache-Timeout', '=', '0')
    ) AS attr(attribute, op, default_value);
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_plan_reply_attributes
AFTER INSERT OR UPDATE ON service_plans
FOR EACH ROW
EXECUTE FUNCTION generate_plan_reply_attributes();
```

---

## 6. CoA (Change of Authorization) Implementation

### 6.1 CoA Workflow

```
┌──────────────────────────────────────────────────────────────────────────┐
│                         CoA WORKFLOW                                     │
├──────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  ┌─────────────┐      ┌─────────────┐      ┌─────────────┐              │
│  │  Billing    │      │ FreeRADIUS  │      │    NAS      │              │
│  │  Service    │      │   (CoA)     │      │ (MikroTik)  │              │
│  └──────┬──────┘      └──────┬──────┘      └──────┬──────┘              │
│         │                   │                   │                       │
│         │  1. CoA Request   │                   │                       │
│         │  (new limits)     │                   │                       │
│         │──────────────────▶│                   │                       │
│         │                   │  2. CoA Request   │                       │
│         │                   │  (forward)        │                       │
│         │                   │──────────────────▶│                       │
│         │                   │                   │                       │
│         │                   │  3. CoA ACK/NACK  │                       │
│         │                   │◀──────────────────│                       │
│         │                   │                   │                       │
│         │  4. Result Event  │                   │                       │
│         │◀───────────────────│                   │                       │
│                                                                          │
│  CoA Triggers:                                                           │
│  • FUP exceeded (reduce speed)                                          │
│  • Payment received (restore speed)                                     │
│  • Plan upgrade (increase speed)                                        │
│  • Service suspension (session terminate)                                │
│  • Grace period expired (disconnect)                                    │
└──────────────────────────────────────────────────────────────────────────┘
```

### 6.2 CoA Client Module

```go
// services/aaa-service/internal/radius/coa_client.go
package radius

import (
    "encoding/binary"
    "fmt"
    "net"
    "sync"
    "time"
)

// CoAClient implements RADIUS CoA protocol
type CoAClient struct {
    conn    *net.UDPConn
    secret  []byte
    timeout time.Duration
    mu      sync.Mutex
}

// CoARequest represents a Change of Authorization request
type CoARequest struct {
    NASIPAddress    net.IP
    NASIdentifier   string
    UserName        string
    AcctSessionID   string
    SessionTimeout  uint32
    DataLimit       uint64
    UploadRate      string // "5M" format for MikroTik
    DownloadRate    string
    QueueType       string
    Class           string // Original Class from Access-Accept
}

// NewCoAClient creates a new CoA client
func NewCoAClient(addr string, secret string, timeout time.Duration) (*CoAClient, error) {
    udpAddr, err := net.ResolveUDPAddr("udp", addr)
    if err != nil {
        return nil, fmt.Errorf("resolve UDP address: %w", err)
    }

    conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
    if err != nil {
        return nil, fmt.Errorf("listen UDP: %w", err)
    }

    return &CoAClient{
        conn:    conn,
        secret:  []byte(secret),
        timeout: timeout,
    }, nil
}

// SendCoA sends a CoA request and waits for response
func (c *CoAClient) SendCoA(req CoARequest) (*CoAResponse, error) {
    c.mu.Lock()
    defer c.mu.Unlock()

    // Build CoA packet
    packet := c.buildCoAPacket(req)

    // Send to RADIUS server
    serverAddr, err := net.ResolveUDPAddr("udp", c.conn.RemoteAddr().String())
    if err != nil {
        return nil, err
    }

    _, err = c.conn.WriteToUDP(packet, serverAddr)
    if err != nil {
        return nil, fmt.Errorf("send CoA: %w", err)
    }

    // Set read deadline
    c.conn.SetReadDeadline(time.Now().Add(c.timeout))

    // Read response
    buf := make([]byte, 4096)
    n, _, err := c.conn.ReadFromUDP(buf)
    if err != nil {
        return nil, fmt.Errorf("read CoA response: %w", err)
    }

    return c.parseCoAResponse(buf[:n])
}

// buildCoAPacket builds a RADIUS CoA-Request packet
func (c *CoAClient) buildCoAPacket(req CoARequest) []byte {
    // RADIUS packet header
    packet := make([]byte, 20)
    packet[0] = CodeCoARequest // 40
    
    // Identifier - use session hash
    packet[1] = c.generateIdentifier(req.AcctSessionID)
    
    // Length placeholder
    // packet[2], packet[3] = 0, 0
    
    // Request Authenticator (16 bytes)
    authenticator := c.generateAuthenticator(req)
    copy(packet[4:20], authenticator)

    offset := 20

    // User-Name
    offset = c.addAVP(packet, offset, AttrUserName, []byte(req.UserName))

    // Acct-Session-Id
    offset = c.addAVP(packet, offset, AttrAcctSessionID, []byte(req.AcctSessionID))

    // NAS-IP-Address (optional)
    if req.NASIPAddress != nil {
        offset = c.addAVP(packet, offset, AttrNASIPAddress, req.NASIPAddress.To4())
    }

    // NAS-Identifier
    if req.NASIdentifier != "" {
        offset = c.addAVP(packet, offset, AttrNASIdentifier, []byte(req.NASIdentifier))
    }

    // Session-Timeout (for speed reduction)
    if req.SessionTimeout > 0 {
        timeout := make([]byte, 4)
        binary.BigEndian.PutUint32(timeout, req.SessionTimeout)
        offset = c.addAVP(packet, offset, AttrSessionTimeout, timeout)
    }

    // Mikrotik-Rate-Limit (vendor-specific)
    if req.UploadRate != "" && req.DownloadRate != "" {
        rateLimit := fmt.Sprintf("%s/%s", req.UploadRate, req.DownloadRate)
        offset = c.addVendorAVP(packet, offset, VendorMikrotik, AttrMikrotikRateLimit, []byte(rateLimit))
    }

    // Queue-Type
    if req.QueueType != "" {
        offset = c.addVendorAVP(packet, offset, VendorMikrotik, AttrMikrotikQueueType, []byte(req.QueueType))
    }

    // Class (from original Access-Accept)
    if req.Class != "" {
        offset = c.addAVP(packet, offset, AttrClass, []byte(req.Class))
    }

    // Message-Authenticator
    ma := c.calculateMessageAuthenticator(packet, req)
    c.setMessageAuthenticator(packet, ma)

    // Set length
    binary.BigEndian.PutUint16(packet[2:4], uint16(offset))

    return packet[:offset]
}

// RADIUS CoA packet codes
const (
    CodeCoARequest    = 40
    CodeCoAACK        = 41
    CodeCoANAK        = 42
)

// RADIUS attribute types
const (
    AttrUserName         = 1
    AttrUserPassword     = 2
    AttrCHAPPassword     = 3
    AttrNASIPAddress     = 4
    AttrNASPort          = 5
    AttrServiceType      = 6
    AttrFramedProtocol   = 7
    AttrFramedIPAddress  = 8
    AttrFramedIPNetmask  = 9
    AttrRouting          = 10
    AttrFilterID         = 11
    AttrFramedRoute      = 12
    AttrReplyMessage     = 18
    AttrCallbackNumber   = 19
    AttrCallbackID       = 20
    AttrFramedRoute      = 22
    AttrState            = 24
    AttrClass            = 25
    AttrVendorSpecific   = 26
    AttrSessionTimeout   = 27
    AttrIdleTimeout      = 28
    AttrTerminationAction = 29
    AttrCalledStationID  = 30
    AttrCallingStationID = 31
    AttrNASIdentifier    = 32
    AttrProxyState       = 33
    AttrLoginLATService  = 34
    AttrLoginLATNode     = 35
    AttrLoginLATGroup    = 36
    AttrFramedAppleTalkLink = 37
    AttrNASPortType      = 61
    AttrAcctSessionID    = 44
    AttrAcctStatusType   = 40
)

// MikroTik Vendor ID
const VendorMikrotik = 14988

// addAVP adds an attribute-value pair to the packet
func (c *CoAClient) addAVP(packet []byte, offset int, attrType byte, value []byte) int {
    length := 2 + len(value) // type + length + value
    if offset+length > cap(packet) {
        newPacket := make([]byte, cap(packet)*2)
        copy(newPacket, packet[:offset])
        packet = newPacket
    }
    packet[offset] = attrType
    packet[offset+1] = byte(length)
    copy(packet[offset+2:], value)
    return offset + length
}
```

### 6.3 CoA Service Implementation

```go
// services/aaa-service/internal/coa/coa_service.go
package coa

import (
    "context"
    "encoding/hex"
    "fmt"
    "log"
    "sync"
    "time"
    
    "isp-billing/internal/radius"
    "isp-billing/internal/kafka"
    "isp-billing/internal/models"
    "isp-billing/internal/cache"
)

type CoAService struct {
    client          *radius.CoAClient
    producer        *kafka.Producer
    sessionCache    *cache.SessionCache
    coaConfig       *Config
    retryQueue      chan *CoATask
    shutdown        chan struct{}
    wg              sync.WaitGroup
}

type CoATask struct {
    RequestID   string
    SessionID   string
    UserName    string
    NASIP       string
    Action      CoAAction
    Parameters  map[string]string
    RetryCount  int
    CreatedAt   time.Time
}

type CoAAction string

const (
    ActionReduceSpeed  CoAAction = "reduce_speed"
    ActionRestoreSpeed  CoAAction = "restore_speed"
    ActionSuspend       CoAAction = "suspend"
    ActionDisconnect    CoAAction = "disconnect"
    ActionUpgrade       CoAAction = "upgrade"
    ActionDowngrade     CoAAction = "downgrade"
)

// NewCoAService creates a new CoA service
func NewCoAService(cfg *Config) (*CoAService, error) {
    client, err := radius.NewCoAClient(cfg.RadiusAddress, cfg.Secret, cfg.Timeout)
    if err != nil {
        return nil, fmt.Errorf("create CoA client: %w", err)
    }

    return &CoAService{
        client:       client,
        producer:     kafka.NewProducer(cfg.KafkaBrokers),
        sessionCache: cache.NewSessionCache(),
        coaConfig:    cfg,
        retryQueue:   make(chan *CoATask, 1000),
        shutdown:     make(chan struct{}),
    }, nil
}

// EnqueueTask adds a CoA task to the queue
func (s *CoAService) EnqueueTask(ctx context.Context, task *CoATask) error {
    // Validate task
    if err := s.validateTask(task); err != nil {
        return fmt.Errorf("validate task: %w", err)
    }

    // Generate request ID
    task.RequestID = s.generateRequestID()
    task.CreatedAt = time.Now()

    // Try immediate execution
    go s.processTask(task)

    // Publish event
    s.publishTaskEvent(ctx, task)

    return nil
}

// processTask processes a CoA task with retry logic
func (s *CoAService) processTask(task *CoATask) {
    defer s.wg.Done()
    s.wg.Add(1)

    maxRetries := s.coaConfig.MaxRetries
    retryDelay := s.coaConfig.RetryDelay

    for attempt := 0; attempt <= maxRetries; attempt++ {
        task.RetryCount = attempt

        // Build and send CoA request
        resp, err := s.sendCoARequest(task)
        if err != nil {
            log.Printf("CoA attempt %d failed: %v", attempt, err)
            
            if attempt < maxRetries {
                time.Sleep(retryDelay * time.Duration(attempt+1))
                continue
            }
            
            // Log final failure
            s.handleFailure(task, err)
            return
        }

        // Handle response
        if resp.IsSuccess() {
            s.handleSuccess(task, resp)
            return
        }

        // NAK received
        if attempt < maxRetries {
            time.Sleep(retryDelay * time.Duration(attempt+1))
            continue
        }

        s.handleFailure(task, fmt.Errorf("CoA NAK: %s", resp.ErrorMessage))
    }
}

// sendCoARequest sends a CoA request to the NAS
func (s *CoAService) sendCoARequest(task *CoATask) (*radius.CoAResponse, error) {
    // Get session from cache
    session, err := s.sessionCache.Get(task.SessionID)
    if err != nil {
        return nil, fmt.Errorf("get session: %w", err)
    }

    // Build request based on action
    req := s.buildCoARequest(task, session)

    // Send request
    return s.client.SendCoA(req)
}

// buildCoARequest creates the CoA request from task
func (s *CoAService) buildCoARequest(task *CoATask, session *models.Session) radius.CoARequest {
    req := radius.CoARequest{
        AcctSessionID: session.SessionID,
        UserName:      session.UserName,
        NASIPAddress:  session.NASIP,
    }

    switch task.Action {
    case ActionReduceSpeed:
        // Reduce to throttle rate
        req.UploadRate = task.Parameters["upload_throttle"]
        req.DownloadRate = task.Parameters["download_throttle"]
        req.QueueType = "PCQ"

    case ActionRestoreSpeed:
        // Restore to plan rate
        req.UploadRate = task.Parameters["upload_rate"]
        req.DownloadRate = task.Parameters["download_rate"]
        req.QueueType = "PCQ"

    case ActionDisconnect:
        // Set session timeout to 1 second (forces disconnect)
        req.SessionTimeout = 1

    case ActionUpgrade, ActionDowngrade:
        req.UploadRate = task.Parameters["upload_rate"]
        req.DownloadRate = task.Parameters["download_rate"]
        req.QueueType = task.Parameters["queue_type"]

    case ActionSuspend:
        req.SessionTimeout = 1
        req.DownloadRate = "64k"
        req.UploadRate = "64k"
    }

    return req
}

// handleSuccess logs successful CoA
func (s *CoAService) handleSuccess(task *CoATask, resp *radius.CoAResponse) {
    log.Printf("CoA success: session=%s action=%s request_id=%s", 
        task.SessionID, task.Action, task.RequestID)

    // Update session cache with new state
    s.sessionCache.UpdateFUPState(task.SessionID, task.Action)

    // Publish success event
    s.publishSuccessEvent(context.Background(), task, resp)
}

// handleFailure handles failed CoA
func (s *CoAService) handleFailure(task *CoATask, err error) {
    log.Printf("CoA failed: session=%s action=%s error=%v", 
        task.SessionID, task.Action, err)

    // Publish failure event for alerting
    s.publishFailureEvent(context.Background(), task, err)
}
```

---

## 7. Dynamic VLAN Assignment

### 7.1 VLAN Assignment Logic

```go
// services/aaa-service/internal/vlan/vlan_allocator.go
package vlan

import (
    "context"
    "fmt"
    "sync"
    
    "isp-billing/internal/db"
)

type VLANAllocator struct {
    db          *db.Database
    pools       map[uuid.UUID]*VLANPool
    mu          sync.RWMutex
}

type VLANPool struct {
    TenantID    uuid.UUID
    Start       int
    End         int
    allocated   map[int]bool
    mu          sync.Mutex
}

// AllocateVLAN assigns a VLAN for a session
func (a *VLANAllocator) AllocateVLAN(ctx context.Context, tenantID uuid.UUID, serviceType string) (int, error) {
    pool, err := a.getPool(tenantID)
    if err != nil {
        return 0, fmt.Errorf("get pool: %w", err)
    }

    pool.mu.Lock()
    defer pool.mu.Unlock()

    // Try to find free VLAN
    for vlan := pool.Start; vlan <= pool.End; vlan++ {
        if !pool.allocated[vlan] {
            // Check if in use in database
            inUse, err := a.checkVLANInUse(ctx, vlan)
            if err != nil {
                continue
            }
            if !inUse {
                pool.allocated[vlan] = true
                a.saveAllocation(ctx, vlan, serviceType)
                return vlan, nil
            }
        }
    }

    return 0, fmt.Errorf("no free VLANs available")
}

// ReleaseVLAN returns VLAN to pool
func (a *VLANAllocator) ReleaseVLAN(ctx context.Context, tenantID uuid.UUID, vlanID int) error {
    pool, err := a.getPool(tenantID)
    if err != nil {
        return err
    }

    pool.mu.Lock()
    delete(pool.allocated, vlanID)
    pool.mu.Unlock()

    return a.clearAllocation(ctx, vlanID)
}
```

---

## 8. MikroTik Integration Module

### 8.1 MikroTik Router API Client

```go
// services/nas-provisioner/internal/mikrotik/mikrotik.go
package mikrotik

import (
    "context"
    "encoding/binary"
    "fmt"
    "net"
    "sync"
    "time"
)

type Router struct {
    IP          net.IP
    Port        int
    Username    string
    Password    string
    conn        net.Conn
    loggedIn    bool
    mu          sync.Mutex
    timeout     time.Duration
}

type Command struct {
    Word string
    Args map[string]string
}

type Response struct {
    Words []Sentence
    Error error
}

type Sentence struct {
    Attributes map[string]string
    Done       bool
}

// NewRouter creates a new MikroTik router connection
func NewRouter(ip string, username, password string) (*Router, error) {
    addr := fmt.Sprintf("%s:%d", ip, 8728)
    
    conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
    if err != nil {
        return nil, fmt.Errorf("connect to %s: %w", addr, err)
    }

    r := &Router{
        IP:       net.ParseIP(ip),
        Port:     8728,
        Username: username,
        Password: password,
        conn:     conn,
        timeout:  30 * time.Second,
    }

    // Login
    if err := r.login(); err != nil {
        r.conn.Close()
        return nil, fmt.Errorf("login: %w", err)
    }

    return r, nil
}

// login performs MikroTik API login
func (r *Router) login() error {
    resp, err := r.Exec("/login", map[string]string{
        "name":     r.Username,
        "password": r.Password,
    })
    if err != nil {
        return err
    }

    // Check for challenge response
    for _, sentence := range resp.Words {
        if reply, ok := sentence.Attributes["=ret"]; ok {
            // Parse challenge, re-login with response
            challenge := decodeChallenge(reply)
            resp, err = r.Exec("/login", map[string]string{
                "name":     r.Username,
                "password": r.Password + challenge,
            })
            if err != nil {
                return err
            }
        }
    }

    r.loggedIn = true
    return nil
}

// Exec executes a MikroTik command
func (r *Router) Exec(word string, args map[string]string) (*Response, error) {
    r.mu.Lock()
    defer r.mu.Unlock()

    // Send command
    cmd := r.buildCommand(word, args)
    if _, err := r.conn.Write(cmd); err != nil {
        return nil, fmt.Errorf("write command: %w", err)
    }

    // Read response
    resp := &Response{}
    for {
        sentence, err := r.readSentence()
        if err != nil {
            return nil, fmt.Errorf("read response: %w", err)
        }

        if sentence.Attributes != nil {
            if errMsg, ok := sentence.Attributes["=ret"]; ok {
                if errMsg == "!done" {
                    resp.Done = true
                    break
                }
                // Check for trap (error)
                if errMsg == "!trap" {
                    return nil, fmt.Errorf("API error: %s", sentence.Attributes.get("message"))
                }
            }
            resp.Words = append(resp.Words, sentence)
        }

        if sentence.Done {
            break
        }
    }

    return resp, nil
}

// buildCommand builds API command packet
func (r *Router) buildCommand(word string, args map[string]string) []byte {
    var data []byte
    
    // Word length
    data = append(data, byte(len(word)))
    data = append(data, word...)
    
    // Arguments
    for k, v := range args {
        attr := fmt.Sprintf("=%s=%s", k, v)
        data = append(data, byte(len(attr)))
        data = append(data, attr...)
    }
    
    // End marker
    data = append(data, 0)
    
    return data
}

// readSentence reads a response sentence
func (r *Router) readSentence() (*Sentence, error) {
    sentence := &Sentence{Attributes: make(map[string]string)}
    
    for {
        lenByte := make([]byte, 1)
        if _, err := r.conn.Read(lenByte); err != nil {
            return nil, err
        }
        
        length := int(lenByte[0])
        if length == 0 {
            // End of sentence
            return sentence, nil
        }
        
        data := make([]byte, length)
        if _, err := r.conn.Read(data); err != nil {
            return nil, err
        }
        
        // Parse attribute
        if data[0] == '=' {
            pair := string(data[1:])
            if idx := indexByte(pair, '='); idx >= 0 {
                k := pair[:idx]
                v := pair[idx+1:]
                sentence.Attributes[k] = v
            }
        }
    }
}

// Queue management for MikroTik
func (r *Router) CreateQueue(name, target, rate string) error {
    _, err := r.Exec("/queue/simple/add", map[string]string{
        "name":     name,
        "target":   target,
        "rate":     rate,
        "priority": "8",
        "queue":    "PCQ-upload/PCQ-download",
    })
    return err
}

func (r *Router) UpdateQueue(name, rate string) error {
    // First find the queue
    resp, err := r.Exec("/queue/simple/print", map[string]string{
        "?name": name,
    })
    if err != nil {
        return err
    }

    if len(resp.Words) == 0 {
        return fmt.Errorf("queue %s not found", name)
    }

    id := resp.Words[0].Attributes["=.id"]
    
    _, err = r.Exec("/queue/simple/set", map[string]string{
        ".id": id,
        "rate": rate,
    })
    return err
}

func (r *Router) DeleteQueue(name string) error {
    resp, err := r.Exec("/queue/simple/print", map[string]string{
        "?name": name,
    })
    if err != nil {
        return err
    }

    if len(resp.Words) == 0 {
        return nil // Already deleted
    }

    id := resp.Words[0].Attributes["=.id"]
    
    _, err = r.Exec("/queue/simple/remove", map[string]string{
        ".id": id,
    })
    return err
}
```

---

## 9. Session Synchronization

```go
// services/aaa-service/internal/session/sync.go
package session

import (
    "context"
    "fmt"
    "log"
    "sync"
    "time"
    
    "isp-billing/internal/db"
    "isp-billing/internal/cache"
    "isp-billing/internal/kafka"
)

// SyncService handles session state synchronization
type SyncService struct {
    db          *db.Database
    cache       *cache.SessionCache
    producer    *kafka.Producer
    interval    time.Duration
    shutdown    chan struct{}
    wg          sync.WaitGroup
}

// SyncSessions periodically syncs sessions with database
func (s *SyncService) Start(ctx context.Context) {
    ticker := time.NewTicker(s.interval)
    defer ticker.Stop()

    for {
        select {
        case <-ticker.C:
            s.syncActiveSessions(ctx)
        case <-s.shutdown:
            return
        case <-ctx.Done():
            return
        }
    }
}

func (s *SyncService) syncActiveSessions(ctx context.Context) {
    // Get all active sessions from cache
    sessions := s.cache.GetActiveSessions()
    
    for _, session := range sessions {
        // Check if update needed
        if session.IsDirty() {
            if err := s.persistSession(ctx, session); err != nil {
                log.Printf("persist session error: %v", err)
                continue
            }
            session.ClearDirty()
        }
        
        // Check for stale sessions (no update > 10 min)
        if session.IsStale(10 * time.Minute) {
            s.handleStaleSession(ctx, session)
        }
    }
}

// Handle stale session - re-query from NAS
func (s *SyncService) handleStaleSession(ctx context.Context, session *Session) {
    log.Printf("Session stale: %s", session.SessionID)
    
    // Query MikroTik for current state
    state, err := s.queryNASState(ctx, session.NASIP, session.SessionID)
    if err != nil {
        log.Printf("NAS query failed: %v", err)
        // Mark for manual review
        s.flagForReview(ctx, session)
        return
    }
    
    // Update session from NAS response
    session.UpdateFromNAS(state)
    session.ClearStale()
}
```

---

## 10. PPPoE Authentication Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                       PPPoE AUTHENTICATION FLOW                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  CPE/Modem              NAS (MikroTik)        FreeRADIUS         Billing     │
│     │                        │                   │              │          │
│     │  1. PADI               │                   │              │          │
│     │───────────────────────▶│                   │              │          │
│     │                        │                   │              │          │
│     │  2. PADO               │                   │              │          │
│     │◀───────────────────────│                   │              │          │
│     │                        │                   │              │          │
│     │  3. PADR               │                   │              │          │
│     │───────────────────────▶│                   │              │          │
│     │                        │                   │              │          │
│     │  4. PADS               │                   │              │          │
│     │◀───────────────────────│                   │              │          │
│     │                        │                   │              │          │
│     │  5. LCP Echo Request   │                   │              │          │
│     │◀───────────────────────│                   │              │          │
│     │                        │                   │              │          │
│     │  6. LCP Echo Reply     │                   │              │          │
│     │───────────────────────▶│                   │              │          │
│     │                        │                   │              │          │
│     │  7. PAP Auth Request   │                   │              │          │
│     │───────────────────────▶│  Access-Request   │              │          │
│     │                        │──────────────────▶│              │          │
│     │                        │                   │  Validate     │          │
│     │                        │                   │────┐          │          │
│     │                        │                   │    │          │          │
│     │                        │                   │◀───┘          │          │
│     │                        │                   │              │          │
│     │                        │  Access-Accept    │              │          │
│     │                        │◀──────────────────│              │          │
│     │                        │                   │              │          │
│     │  8. Auth Success       │                   │              │          │
│     │◀───────────────────────│                   │              │          │
│     │                        │                   │              │          │
│     │  9. IPCP Request       │                   │              │          │
│     │───────────────────────▶│                   │              │          │
│     │                        │                   │              │          │
│     │ 10. IPCP Response      │                   │              │          │
│     │◀───────────────────────│                   │              │          │
│     │                        │                   │              │          │
│     │         [DATA TRANSFER]│                   │              │          │
│     │                        │                   │              │          │
│     │                        │ 11. Acct-Start    │              │          │
│     │                        │──────────────────▶│──────────────▶│          │
│     │                        │                   │              │          │
│     │                        │                   │  Create Session          │
│     │                        │                   │              │          │
│     │                        │ 12. Acct-Interim  │              │          │
│     │                        │ (every 5 min)     │              │          │
│     │                        │──────────────────▶│──────────────▶│          │
│     │                        │                   │              │          │
│     │                        │                   │  Update Usage, Check FUP │
│     │                        │                   │              │          │
│     │                        │                   │  [If FUP]    │          │
│     │                        │                   │  CoA Request │          │
│     │                        │                   │──────────────│          │
│     │                        │                   │              │          │
│     │ 13. Session Terminate  │                   │              │          │
│     │───────────────────────▶│                   │              │          │
│     │                        │ 14. Acct-Stop     │              │          │
│     │                        │──────────────────▶│──────────────▶│          │
│     │                        │                   │              │          │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 11. Configuration Files Index

```
infrastructure/
├── radius/
│   ├── config/
│   │   ├── radiusd.conf           # Main RADIUS server config
│   │   ├── clients.conf           # NAS device definitions
│   │   ├── proxy.conf             # Proxy to upstream RADIUS
│   │   ├── sql.conf               # Database configuration
│   │   └── eap.conf               # EAP methods (if needed)
│   ├── sites-enabled/
│   │   ├── isp-default            # Main virtual server
│   │   └── isp-coa                # CoA virtual server
│   ├── mods-enabled/
│   │   ├── sql                    # SQL module
│   │   ├── attr_filter            # Attribute filtering
│   │   └── rest                   # HTTP REST module
│   ├── policies.d/
│   │   ├── fup-policy.conf        # FUP enforcement policy
│   │   └── vlan-policy.conf       # VLAN assignment policy
│   └── dictionary/
│       ├── mikrotik               # MikroTik vendor attributes
│       └── isp-custom             # Custom ISP attributes
services/
├── aaa-service/
│   ├── cmd/
│   │   └── main.go
│   ├── internal/
│   │   ├── radius/                # RADIUS client/CoA
│   │   ├── coa/                   # CoA service
│   │   ├── session/              # Session management
│   │   └── vlan/                 # VLAN allocation
│   └── configs/
│       └── aaa.yaml
└── nas-provisioner/
    ├── cmd/
    │   └── main.go
    └── internal/
        └── mikrotik/              # MikroTik API client
```

---

**Next: Phase 4 - Database Architecture**

Shall I continue with the database schema design?