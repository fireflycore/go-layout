#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

# 一次解析整组版本，避免逐条 go get 时短暂降级其他框架依赖。
go get \
    github.com/fireflycore/go-consul@v0.4.8 \
    github.com/fireflycore/go-event-driven@v0.1.2 \
    github.com/fireflycore/go-micro@v1.7.6 \
    github.com/fireflycore/go-redis@v0.1.6 \
    github.com/fireflycore/go-utils@v0.3.10 \
    github.com/fireflycore/gormx@v1.0.10 \
    buf.build/go/protovalidate@v1.1.3 \
    github.com/google/uuid@v1.6.0 \
    github.com/google/wire@v0.7.0 \
    github.com/grpc-ecosystem/go-grpc-middleware@v1.4.0 \
    github.com/grpc-ecosystem/grpc-gateway/v2@v2.29.0 \
    github.com/hashicorp/consul/api@v1.31.2 \
    github.com/nats-io/nats.go@v1.56.0 \
    github.com/redis/go-redis/v9@v9.17.2 \
    go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc@v0.67.0 \
    go.uber.org/zap@v1.28.0 \
    google.golang.org/genproto/googleapis/api@v0.0.0-20260803160001-6ac0973c030d \
    google.golang.org/grpc@v1.83.2 \
    google.golang.org/protobuf@v1.36.11 \
    gorm.io/datatypes@v1.2.7 \
    gorm.io/driver/postgres@v1.6.0 \
    gorm.io/gorm@v1.31.1
