#!/bin/bash
# Kafka Topic Initialization Script

# Wait for Kafka to be ready
echo "Waiting for Kafka to be ready..."
sleep 30

# Create topics
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic billing-events --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic radius-accounting --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic usage-records --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic invoices --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic payments --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic notifications --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic alerts --partitions 3 --replication-factor 1 --if-not-exists
kafka-topics.sh --create --bootstrap-server kafka:9092 --topic customer-events --partitions 3 --replication-factor 1 --if-not-exists

echo "Kafka topics created successfully"

# List topics
kafka-topics.sh --list --bootstrap-server kafka:9092