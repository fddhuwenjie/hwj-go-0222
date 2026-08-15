# 礼品卡账户服务

这是一个只依赖 Go 标准库的礼品卡账户项目，提供命令行 JSON 流和 HTTP JSON 两种入口。服务支持制卡、激活、充值、消费、冻结、解冻、退款与到期失效，并以业务流水号保证资金操作幂等。

## 业务规则

- 新卡必须先激活才能发生资金变化。
- 消费不会使余额变为负数；同一业务流水号和相同参数重试返回原结果，参数变化会返回冲突。
- 退款必须引用一笔成功消费，一笔消费只能全额退款一次。
- 冻结期间只允许查询，充值、消费和退款均被拒绝。
- 当前时间到达 `expires_at` 时卡片立即失效，失效后只允许查询。
- 服务内的状态变更在同一互斥区完成，并发消费不会超扣。

HTTP 接口见 [docs/API.md](docs/API.md)，命令行示例见 [docs/CLI.md](docs/CLI.md)。

## 本地运行

```bash
GOTOOLCHAIN=local go test ./... -count=1
GOTOOLCHAIN=local go test -race ./... -count=1
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go build ./...
GOTOOLCHAIN=local go run ./cmd/giftcard serve -addr :8080
```

健康检查为 `GET /healthz`。

## Docker 构建与断网验收

项目锁定 Go 1.26.5 多架构基础镜像摘要，`go.mod` 的 language version 为 Go 1.21，并设置 `GOTOOLCHAIN=local`。脚本使用本地 buildx、基础镜像和构建缓存，不使用 `--no-cache`；缓存缺失时断网构建会直接失败，不会联网补取。

```bash
BUILDER=desktop-linux ./build_docker.sh giftcard:amd64 linux/amd64
BUILDER=desktop-linux ./build_docker.sh giftcard:arm64 linux/arm64

docker run --rm --platform linux/amd64 --network none giftcard:amd64 \
  bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN && go test ./... -count=1 && go build ./...'

docker run --rm --platform linux/arm64 --network none giftcard:arm64 \
  bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN && go test ./... -count=1 && go build ./...'
```

镜像保留 `/workspace` 下的完整源码与 Go 工具链，默认启动 `bash`，不需要 compose、额外入口脚本或环境配置文件。
