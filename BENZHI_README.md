# BENZHI_README

这是一个面向商业卫星出口任务的 Go 后端平台，用于协同合规审查、载荷版本、集成发射资源、交付里程碑和遥测验收。

## 标准构建、运行和测试命令

进入容器后执行：

```bash
# 编译
cd /app && GOTOOLCHAIN=local go build ./...

# 启动
cd /app && GOTOOLCHAIN=local go run ./cmd/server

# 测试
cd /app && GOTOOLCHAIN=local go test ./... -count=1
```

## Docker 构建和进入容器

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh orbital-delivery-benzhi-amd64 linux/amd64
./build_benzhi_docker.sh orbital-delivery-benzhi-arm64 linux/arm64
docker run --rm -it --platform linux/amd64 orbital-delivery-benzhi-amd64
docker run --rm -it --platform linux/arm64 orbital-delivery-benzhi-arm64
```
