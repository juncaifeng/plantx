FROM golang:1.24-alpine AS builder
WORKDIR /app
ENV GOPROXY=https://mirrors.aliyun.com/goproxy,https://proxy.golang.org,direct
COPY kit/kit-go/go.mod kit/kit-go/go.sum ./kit/kit-go/
COPY kit/kit-go/gateway/go.mod kit/kit-go/gateway/go.sum ./kit/kit-go/gateway/
COPY platform/registry-service/api/go.mod platform/registry-service/api/go.sum ./platform/registry-service/api/
COPY tools/plantx-registrar/go.mod tools/plantx-registrar/go.sum ./tools/plantx-registrar/
RUN cd tools/plantx-registrar && go mod download
COPY kit/kit-go/ ./kit/kit-go/
COPY platform/registry-service/ ./platform/registry-service/
COPY tools/plantx-registrar/ ./tools/plantx-registrar/
RUN cd tools/plantx-registrar && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/plantx-registrar .

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata && adduser -D -H plantx
COPY --from=builder /bin/plantx-registrar /usr/local/bin/plantx-registrar
USER plantx
ENTRYPOINT ["/usr/local/bin/plantx-registrar"]
