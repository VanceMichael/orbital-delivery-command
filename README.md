# Orbital Delivery Command

商业卫星出口交付协同平台，面向运营人员、合规审查员和任务控制员管理海外客户整星交付。系统将客户任务、出口审查、载荷修订、集成窗口、发射资源、里程碑、遥测验收和异常处置组织成可审计的持久化状态流。

## 能力

- SQLite 真实关系持久化、版本 migration、外键、唯一约束和跨实体事务。
- 任务、合规、载荷、里程碑和异常状态机，以及窗口与发射容量的条件预留。
- 持久化后台任务租约、退避重试、取消、永久失败和进程重启恢复。
- 随机服务端会话、过期、退出撤销和差异化角色鉴权。
- 稳定 JSON 错误码、请求 ID、结构化日志、panic recovery、健康和就绪检查。

## 本地运行

```bash
go mod download
GOTOOLCHAIN=local go run ./cmd/server
```

默认监听 `:8080`，数据库写入 `./data/orbital.db`。生产环境必须通过 `ORBITAL_BOOTSTRAP_PASSWORD` 设置至少 12 位的初始密码。

## 测试

```bash
GOTOOLCHAIN=local go test ./... -count=1
GOTOOLCHAIN=local go test -race ./... -count=1
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go build ./...
```

## Docker

```bash
docker build --platform linux/amd64 -t orbital-delivery-command:amd64 .
docker build --platform linux/arm64 -t orbital-delivery-command:arm64 .
docker run --rm --platform linux/amd64 -p 18080:8080 orbital-delivery-command:amd64
```
