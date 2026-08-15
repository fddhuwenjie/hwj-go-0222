# HTTP JSON 接口

服务默认监听 `:8080`，所有响应均为 JSON。金额使用整数最小货币单位，时间使用 RFC 3339。

| 方法 | 路径 | 请求体 | 说明 |
|---|---|---|---|
| `POST` | `/cards` | `{"id":"card-1","expires_at":"2035-01-01T00:00:00Z"}` | 制卡 |
| `GET` | `/cards` | 无 | 按卡号排序列出卡片 |
| `GET` | `/cards/{id}` | 无 | 查询卡片与流水 |
| `POST` | `/cards/{id}/activate` | 无 | 激活 |
| `POST` | `/cards/{id}/recharge` | `{"business_no":"topup-1","amount":100}` | 充值 |
| `POST` | `/cards/{id}/consume` | `{"business_no":"order-1","amount":30}` | 消费 |
| `POST` | `/cards/{id}/refund` | `{"business_no":"refund-1","consume_business_no":"order-1"}` | 全额退款 |
| `POST` | `/cards/{id}/freeze` | 无 | 冻结 |
| `POST` | `/cards/{id}/unfreeze` | 无 | 解冻 |

错误响应包含稳定的 `code` 和可读的 `message`。余额不足返回 `422`，资源不存在返回 `404`，状态或流水冲突返回 `409`，非法参数返回 `400`。
