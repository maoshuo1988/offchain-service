# offchain-service (Gin + MetaMask 登录示例)

与 `CTFMarket/` 平级的 Go 链下中心化服务示例。

## 功能

- Gin Web 服务
- 一个 HTML 页面用于 MetaMask 钱包签名登录验证
- 后端验证 `personal_sign`（EIP-191）签名并写入 cookie session

## API

- `GET /` 登录验证页面
- `GET /api/auth/nonce?address=0x...` 获取 nonce + 待签名 message
- `POST /api/auth/login` 验签并登录（写 cookie）
- `GET /api/auth/me` 读取当前登录地址
- `POST /api/auth/logout` 退出

### Sepolia 查询余额（需要登录态）

- `GET /api/wallet/mockerc20/balance` 查询当前登录地址在 **Sepolia MockERC20** 的 `balanceOf`

## 运行

默认端口 `:8080`，可通过环境变量覆盖：`HTTP_ADDR=:18081`。

```bash
cd /home/dministrator/AlogeDesign/offchain-service
export RPC_URL=https://eth-sepolia.g.alchemy.com/v2/...
# 可选：不设置则用 CTFMarket/README.md 里的默认 MockERC20 地址
# export MOCK_ERC20=0x3e3a6c0190dd91e0b5d0729cea8a92c22d7465d6
GOPROXY=https://goproxy.cn,direct go mod tidy
go test ./...
go run ./cmd
```

浏览器打开：

- http://localhost:8080/

## 数据库（PostgreSQL + GORM）

服务启动时会尝试连接 PostgreSQL，并自动迁移 `users` 表；连接失败也不影响页面与登录流程（只是不会落库）。

默认读取环境变量，未设置时使用（来自 `.github/prompts/DB.md`）：

- `DB_HOST=127.0.0.1`
- `DB_PORT=5432`
- `DB_USER=appuser`
- `DB_PASSWORD=root`
- `DB_NAME=appdb`
