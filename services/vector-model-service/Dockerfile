FROM golang:1.24-alpine AS builder
WORKDIR /app
ENV GOPROXY=https://mirrors.aliyun.com/goproxy,https://proxy.golang.org,direct
COPY kit/kit-go/go.mod kit/kit-go/go.sum ./kit/kit-go/
COPY kit/kit-go/gateway/go.mod kit/kit-go/gateway/go.sum ./kit/kit-go/gateway/
COPY platform/registry-service/go.mod platform/registry-service/go.sum ./platform/registry-service/
COPY platform/registry-service/api/go.mod platform/registry-service/api/go.sum ./platform/registry-service/api/
COPY platform/gateway-service/go.mod platform/gateway-service/go.sum ./platform/gateway-service/
COPY services/vector-model-service/go.mod services/vector-model-service/go.sum ./services/vector-model-service/
RUN cd services/vector-model-service && go mod download
COPY kit/kit-go/ ./kit/kit-go/
COPY platform/registry-service/ ./platform/registry-service/
COPY platform/gateway-service/ ./platform/gateway-service/
COPY services/vector-model-service/ ./services/vector-model-service/
RUN cd services/vector-model-service && go build -o /bin/vector-model-service ./cmd

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /bin/vector-model-service .
COPY --from=builder /app/services/vector-model-service/config ./config
COPY --from=builder /app/services/vector-model-service/migrations ./migrations
EXPOSE 8080
CMD ["./vector-model-service"]
