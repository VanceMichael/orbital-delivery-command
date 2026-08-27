# 官方 Go 镜像保留完整工具链，供隔离环境构建和测试
FROM golang:1.24.6-bookworm

WORKDIR /app

# 先下载并缓存当前 module 的真实依赖
COPY go.mod go.sum ./
RUN GOTOOLCHAIN=local go mod download

# 复制源码并预编译，容器内仍保留完整源码与 Go 工具链
COPY . .
RUN GOTOOLCHAIN=local go build ./...

CMD ["bash"]
