#!/bin/sh
# Health check script for API Gateway
wget --spider -q http://localhost:8080/health || exit 1