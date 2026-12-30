#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export GOWORK=off

# 一次解析模板依赖和共用驱动，避免逐条升级时降级其他模块。
# go-micro v1.8.0 沿用 SDK 默认资源的 Schema，本次统一使用 OTel SDK v1.47.0。
go get \
    buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go@v1.36.12-20261204210525-474a40234d2e.2 \
    buf.build/go/protovalidate@v1.4.1 \
    github.com/fireflycore/go-consul@v0.6.1 \
    github.com/fireflycore/go-control-contract@v0.1.1 \
    github.com/fireflycore/go-event-driven@v0.1.7 \
    github.com/fireflycore/go-micro@v1.8.0 \
    github.com/fireflycore/go-redis@v0.1.7 \
    github.com/fireflycore/go-utils@v0.3.11 \
    github.com/fireflycore/gormx@v1.1.4 \
    github.com/go-sql-driver/mysql@v1.11.0 \
    github.com/google/wire@v0.7.0 \
    github.com/grpc-ecosystem/go-grpc-middleware@v1.4.0 \
    github.com/grpc-ecosystem/grpc-gateway/v2@v2.35.0 \
    github.com/hashicorp/consul/api@v1.35.1 \
    github.com/jackc/pgx/v5@v5.14.0 \
    github.com/jackc/puddle/v2@v2.2.4 \
    github.com/klauspost/compress@v1.21.0 \
    github.com/nats-io/nats.go@v1.56.0 \
    github.com/prometheus/client_golang@v1.25.0 \
    github.com/redis/go-redis/v9@v9.24.1 \
    github.com/shirou/gopsutil/v4@v4.26.11 \
    go.opentelemetry.io/contrib/bridges/otelzap@v0.21.0 \
    go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc@v0.72.0 \
    go.opentelemetry.io/otel@v1.47.0 \
    go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc@v0.23.0 \
    go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc@v1.47.0 \
    go.opentelemetry.io/otel/exporters/prometheus@v0.69.0 \
    go.opentelemetry.io/otel/sdk/log@v1.47.0 \
    go.opentelemetry.io/otel/sdk/metric@v1.47.0 \
    go.uber.org/zap@v1.28.0 \
    google.golang.org/genproto/googleapis/api@v0.0.0-20261214173527-5f09e1c32006 \
    google.golang.org/grpc@v1.86.0 \
    google.golang.org/protobuf@v1.36.12 \
    gorm.io/driver/postgres@v1.6.3 \
    gorm.io/gorm@v1.31.2
