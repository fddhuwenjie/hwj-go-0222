# 命令行 JSON 流

`cli` 模式逐行读取 JSON 命令并逐行输出结果，同一进程内共享内存状态，适合脚本和演示。

```bash
cat <<'JSON' | GOTOOLCHAIN=local go run ./cmd/giftcard cli
{"operation":"create","card_id":"card-1","expires_at":"2035-01-01T00:00:00Z"}
{"operation":"activate","card_id":"card-1"}
{"operation":"recharge","card_id":"card-1","business_no":"topup-1","amount":100}
{"operation":"consume","card_id":"card-1","business_no":"order-1","amount":30}
{"operation":"refund","card_id":"card-1","business_no":"refund-1","consume_business_no":"order-1"}
{"operation":"get","card_id":"card-1"}
JSON
```

支持的 `operation` 为 `create`、`activate`、`recharge`、`consume`、`freeze`、`unfreeze`、`refund`、`get` 和 `list`。
