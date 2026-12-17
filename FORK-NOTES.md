# RewFa 对 New API 的修改说明

本仓库是 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 的 fork，
用于 RewFa API 的部署（www.rewfa.com / api.rewfa.com）。

本说明按范围列出本 fork 相对上游的全部改动，便于上游核对与同步。

## 修改内容

### 1. 新增语言：维吾尔语（ug）与哈萨克语（kk，阿拉伯字母）

| 文件 | 改动 |
|---|---|
| `web/src/i18n/locales/ug.json` | 新增维吾尔语语言包（7838 条键）。 |
| `web/src/i18n/locales/kk.json` | 新增哈萨克语（阿拉伯字母）语言包（7838 条键）。 |
| `web/src/i18n/config.ts` | 注册 `ug`、`kk`：import、`resources`、`supportedLngs`。 |
| `web/src/i18n/languages.ts` | `INTERFACE_LANGUAGE_OPTIONS` 新增 `ug`（ئۇيغۇرچە）与 `kk`（قازاقشا）。 |
| `web/src/context/direction-provider.tsx` | `ug` / `kk` 默认方向为 `rtl`。 |
| `web/src/styles/index.css` | RTL 样式与 Noto Naskh Arabic 字体声明。 |
| `web/src/assets/fonts/NotoNaskhArabic-Arabic.woff2` | 自托管字体文件。 |

未覆盖的词条按 i18next 规则回退英文。

### 2. 后端与数据

- `model/user.go`：`users.access_token` 列声明由 `char(32)` 放宽为 `varchar(128)`。
  本 fork 的历史 SQLite 数据中存在 64 位十六进制 `access_token` 值；
  PostgreSQL 下 `char(32)` 无法保存该值，SQLite 不受影响。只放宽列宽，不改业务逻辑。
- `controller/entitlement.go`、`model/entitlement.go`、`router/relay-router.go`、`model/main.go`：
  权益核销 API（`GET /v1/entitlements`、`POST /v1/entitlements/redeem`；幂等键、条件扣减
  `users.quota`、写入 `entitlement_redemptions` 记录）。属 RewFa 业务扩展，非上游功能。
- `controller/topup.go`、`model/topup.go`：CNY 充值金额口径（100–10000、最多两位小数、CNY 按人民币金额入账）；
  对应测试 `controller/topup_amount_test.go`、`controller/topup_quota_limit_test.go`。

### 3. 前端钱包

- `web/src/features/wallet/index.tsx`、`web/src/features/wallet/components/recharge-form-card.tsx`、
  `web/src/features/wallet/lib/format.ts`：CNY 展示与充值输入（最多两位小数）。

### 4. 构建与部署

- `.github/workflows/rewfa-image.yml`：构建 `ghcr.io/rewfa-ceo/rewfa-api-ug` 镜像。

## 许可证合规（AGPL-3.0 第 13 条）

上游以 GNU AGPL-3.0 授权。本项目通过网络向用户提供服务，属于 §13「远程网络交互」情形，
因此向所有使用者开放对应源码：

- 本仓库（含全部修改）：https://github.com/RewFaAI/new-api-rewfa
- 上游项目：https://github.com/QuantumNous/new-api
- 许可证全文：见仓库根目录 `LICENSE`

上游版权声明保留在每一个被修改的文件头部。若需闭源商用，应按上游说明联系
support@quantumnous.com 获取商业授权。

## 与上游同步

上游更新后执行 rebase。语言包为新增文件与配置追加；其余后端改动为小范围修改，
冲突范围限于上述列出的文件。
