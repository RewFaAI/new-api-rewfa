# RewFa 对 New API 的修改说明

本仓库是 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 的 fork，
用于 RewFa API 的部署（www.rewfa.com）。

## 修改内容（全部为新增语言，不触碰业务逻辑）

| 文件 | 改动 |
|---|---|
| `web/src/i18n/locales/ug.json` | 新增维吾尔语语言包。首批 61 条核心界面词条；未覆盖的词条按 i18next 规则回退英文。 |
| `web/src/i18n/config.ts` | 注册 `ug`：新增 import、加入 `resources`、加入 `supportedLngs`。 |
| `web/src/i18n/languages.ts` | `INTERFACE_LANGUAGE_OPTIONS` 新增 `{ code: 'ug', label: 'ئۇيغۇرچە' }`。 |

未修改：后端 Go 代码、计费逻辑、渠道与鉴权、前端其余部分。

## 许可证合规（AGPL-3.0 第 13 条）

上游以 GNU AGPL-3.0 授权。本项目通过网络向用户提供服务，属于 §13「远程网络交互」情形，
因此向所有使用者开放对应源码：

- 本仓库（含全部修改）：https://github.com/RewFa-CEO/rewfa-api-ug
- 上游项目：https://github.com/QuantumNous/new-api
- 许可证全文：见仓库根目录 `LICENSE`

上游版权声明保留在每一个被修改的文件头部。若需闭源商用，应按上游说明联系
support@quantumnous.com 获取商业授权。

## 与上游同步

上游更新后执行 rebase。三个改动点均为**追加式**（新文件 + 数组末尾加一项），
冲突概率低。`ug.json` 只需重新对齐上游新增的 key。

## 构建

按上游 `Dockerfile` 构建，无需额外参数：

```bash
docker build -t rewfa/new-api:ug .
```

## PostgreSQL 兼容修正（2026-12-16）

- model/user.go：users.access_token 列声明由 char(32) 放宽为 varchar(128)。
  旧数据中存在 64 位十六进制令牌，PostgreSQL 下 char(32) 会在 AutoMigrate 时截断该值，
  SQLite 不受影响。本改动只放宽列宽，不改业务逻辑。

## 权益核销 API（2026-12-16 / T-019）

- GET /v1/entitlements：返回调用令牌所属用户的真实余额（users.quota / used_quota 直接读库，无 demo 兜底）。
- POST /v1/entitlements/redeem：请求体 {"amount": 正整数, "reason": "可选", "idempotency_key": "可选"}；
  幂等键也可通过 Idempotency-Key 请求头传入。单事务内按 (user_id, idempotency_key) 去重并条件扣减
  users.quota（quota >= amount 才扣），写入 entitlement_redemptions 记录。
  同一幂等键重复提交不二次扣减，返回原记录（replayed=true）；余额不足 402；参数错误 400；同键不同金额 409。
- 新增文件：model/entitlement.go、controller/entitlement.go；修改：router/relay-router.go（注册路由，走 TokenAuth）、
  model/main.go（AutoMigrate 增加 EntitlementRedemption）。无业务逻辑改动，除新增只读+核销接口。