#!/bin/bash
set -e

PROTO_DIR="./api"
OUT_DIR="./api"
GOOGLEAPIS_DIR="./third_party/googleapis"

protoc -I "$PROTO_DIR" \
       -I "$GOOGLEAPIS_DIR" \
       --go_out "$OUT_DIR" \
       --go_opt paths=source_relative \
       --go-grpc_out "$OUT_DIR" \
       --go-grpc_opt paths=source_relative \
       --grpc-gateway_out "$OUT_DIR" \
       --grpc-gateway_opt logtostderr=true \
       --grpc-gateway_opt paths=source_relative \
       --openapiv2_out "$OUT_DIR" \
       --openapiv2_opt logtostderr=true \
       "$PROTO_DIR/blog.proto"
