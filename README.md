# ISP Billing System - Docker Deployment

Enterprise ISP OSS/BSS platform for managing billing, customer accounts, network automation, and CRM functionality.

## 🚀 Quick Start

```bash
# Clone or navigate to the project
cd ISP-Billing

# Start all services
docker-compose up -d

# Check service status
docker-compose ps

# View logs
docker-compose logs -f api-gateway
```

## 📋 Services

| Service | Port | Description |
|---------|------|-------------|
| API Gateway | 8080 | Main entry point for all services |
| Billing Service | 8081 | Invoice generation, payments, plans |
| AAA Service | 8082 | Authentication & authorization |
| Network Automation | 8083 | Device management, MikroTik integration |
| CRM Service | 8084 | Customer management, tickets |
| Portal | 80 | Customer self-service dashboard |
| PostgreSQL | 5432 | Primary database |
| Redis | 6379 | Caching & sessions |
| ClickHouse | 8123 | Analytics & usage data |
| Kafka | 9092 | Event streaming |
| Prometheus | 9090 | Metrics collection |
| Grafana | 3000 | Dashboards |
| Adminer | 8080:8080 | Database management |

## 🔗 Access URLs

- **API Gateway**: http://localhost:8080
- **Customer Portal**: http://localhost:80
- **Grafana**: http://localhost:3000 (admin/admin)
- **Prometheus**: http://localhost:9090
- **Adminer**: http://localhost:8080 (PostgreSQL admin)
- **Kafka UI**: http://localhost:8085

## 📡 API Endpoints

### Billing Service
```bash
# List invoices
curl http://localhost:8080/billing/api/v1/invoices

# Get invoice
curl http://localhost:8080/billing/api/v1/invoices/{id}

# List service plans
curl http://localhost:8080/billing/api/v1/plans
```

### AAA Service
```bash
# Login
curl -X POST http://localhost:8080/aaa/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username": "admin", "password": "admin123"}'

# Register
curl -X POST http://localhost:8080/aaa/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username": "user1", "email": "user@test.com", "password": "pass123", "role": "customer"}'
```

### CRM Service
```bash
# List customers
curl http://localhost:8080/crm/api/v1/customers

# Create customer
curl -X POST http://localhost:8080/crm/api/v1/customers \
  -H "Content-Type: application/json" \
  -d '{"first_name": "John", "last_name": "Doe", "email": "john@example.com", "phone": "+1234567890"}'
```

### Network Automation
```bash
# List devices
curl http://localhost:8080/network/api/v1/devices

# Create device
curl -X POST http://localhost:8080/network/api/v1/devices \
  -H "Content-Type: application/json" \
  -d '{"name": "Router-01", "type": "router", "ip_address": "10.0.0.1"}'
```

## 🔧 Configuration

Environment variables can be configured in `docker-compose.yml`:

| Variable | Default | Description |
|----------|---------|-------------|
| DATABASE_URL | postgres://... | PostgreSQL connection string |
| REDIS_URL | redis://... | Redis connection string |
| JWT_SECRET | - | JWT signing secret |
| PORT | 8080 | Service port |

## 📊 Database Schema

### PostgreSQL Tables
- `tenants` - Multi-tenancy support
- `customers` - Customer accounts
- `users` - User authentication
- `service_plans` - ISP service plans
- `invoices` - Billing invoices
- `payments` - Payment records
- `devices` - Network equipment
- `tickets` - Support tickets
- `notifications` - Customer notifications
- `audit_logs` - System audit trail

### ClickHouse Tables
- `usage_records` - Traffic usage data
- `radius_accounting` - RADIUS session data
- `traffic_summaries` - Hourly aggregations
- `invoice_events` - Invoice analytics
- `login_events` - Security analytics

## 🧹 Maintenance

```bash
# Stop all services
docker-compose down

# Stop and remove volumes
docker-compose down -v

# Rebuild services
docker-compose up -d --build

# Restart specific service
docker-compose restart api-gateway

# Shell into PostgreSQL
docker-compose exec postgres psql -U isp_user -d isp_billing
```

## 🔒 Security Notes

1. **Change default passwords** in production
2. **Set strong JWT_SECRET** environment variable
3. **Enable SSL/TLS** for production deployments
4. **Configure firewall** rules appropriately
5. **Regular backups** of PostgreSQL and ClickHouse

## 📝 Service Plans

| Plan | Download | Upload | Price |
|------|----------|--------|-------|
| Bronze | 10 Mbps | 5 Mbps | $19.99/mo |
| Silver | 25 Mbps | 10 Mbps | $29.99/mo |
| Gold | 50 Mbps | 25 Mbps | $49.99/mo |
| Platinum | 100 Mbps | 50 Mbps | $79.99/mo |

## 🆘 Support

For issues or questions, create a support ticket through the customer portal or contact your system administrator.

---

**Version**: 1.0.0  
**License**: Proprietary