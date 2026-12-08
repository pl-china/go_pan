# Go Pan API 接口文档

## 1. 基本信息

- API 版本：v1
- 默认服务地址：`http://localhost:9090`
- 请求和响应格式：JSON
- 所有业务接口都通过响应体中的 `code` 表示业务结果。除 Access Token 过期返回 HTTP 401 外，注册、登录、刷新和大多数鉴权失败仍返回 HTTP 200。

浏览器跨域调用前，需要将前端域名配置到服务端环境变量 `CORS_ALLOWED_ORIGINS`，多个域名用英文逗号分隔，例如：

```text
CORS_ALLOWED_ORIGINS=localhost,app.example.com
```

配置值只匹配精确域名，不包含协议、端口或路径；匹配时忽略请求 Origin 的协议和端口。例如配置 `example.com` 会允许 `http://example.com` 和 `https://example.com:8443`，但不会允许 `api.example.com`。该配置没有内置默认值；未配置时，不带 `Origin` 的请求仍可调用，但带未配置域名的 `Origin` 请求会被拒绝。

浏览器发起跨域 `fetch` 或 XHR 时会自动附带 `Origin`，前端代码无需也不能手动设置该请求头。由于配置按域名匹配，请将前端页面的主机名（例如 `localhost`）加入白名单。浏览器跨域请求需要启用凭据，例如 Fetch 使用 `credentials: "include"`，以接收和发送 Refresh Token Cookie。

统一响应格式：

```json
{
  "code": 0,
  "msg": "Success",
  "data": {}
}
```

`msg` 和 `data` 在为空时可能被省略。

## 2. 鉴权方式

### 2.1 Access Token

登录成功后，客户端取得 `access_token`。调用受保护接口时，在请求头中携带：

```http
Authorization: Bearer <access_token>
```


Access Token 有效期最长为 15 分钟；实际有效期不会超过所属会话的过期时间。后端验证签名、令牌类型和会话状态。

### 2.2 Access Token 过期后的处理

受保护接口返回 HTTP `401` 且 `code: 1004` 时，表示 Access Token 已过期。客户端应调用刷新接口：

- 浏览器端：使用凭据模式发送请求，服务端从 Refresh Token Cookie 中读取令牌。
- 原生客户端：在 JSON 请求体中发送当前的 `refresh_token`。

刷新成功后，保存新的 Access Token 并重试原请求。原生客户端还应保存新的 Refresh Token。若刷新返回 `code: 1003`，Refresh Token 无效、已过期或会话已失效，需要重新登录；浏览器端的无效 Cookie 会被清除。

目前 Refresh Token 和会话的有效期是从登录时开始计算的固定 15 天。成功刷新会轮换 Refresh Token ID，但不会延长会话过期时间。

### 2.3 浏览器与原生客户端的令牌传递

- 登录请求的 `client_type` 为 `web` 时，服务端通过 `refresh_token` Cookie 返回 Refresh Token，并从 JSON 中省略该字段。Cookie 使用 `Secure`、`HttpOnly`、`SameSite=Lax`，路径为 `/go-pan/v1/public/refresh`。
- 其他 `client_type` 使用 JSON 返回 Access Token 和 Refresh Token。
- 刷新请求优先使用 `refresh_token` Cookie；没有该 Cookie 时，服务端从 JSON 请求体读取 `refresh_token`。
- 浏览器 JavaScript 无法直接读取 `HttpOnly` Refresh Token；跨域登录和刷新请求需要使用 `credentials: "include"`。

## 3. 注册

### `POST /go-pan/v1/public/reg`

无需鉴权。

请求头：

```http
Content-Type: application/json
```

请求体：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `name` | string | 否 | 用户显示名称 |
| `account` | string | 是 | 登录账户 |
| `pwd` | string | 是 | 密码 |

示例：

```json
{
  "name": "Alice",
  "account": "alice@example.com",
  "pwd": "your-password"
}
```

成功响应中的 `data` 是用户信息。`auth` 和 `accounts` 字段不会返回。

```json
{
  "code": 0,
  "msg": "Success",
  "data": {
    "uid": "user-id",
    "name": "Alice",
    "created_time": 1795875398963,
    "updated_time": 1795875398963
  }
}
```

时间字段为 Unix 毫秒时间戳。

## 4. 登录

### `POST /go-pan/v1/public/login`

无需鉴权。

请求体：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `account` | string | 是 | 登录账户 |
| `pwd` | string | 是 | 密码 |
| `login_type` | integer | 是 | 当前要求为非零 int8；代码未定义可选值，也未在登录服务中使用具体值 |
| `client_type` | string | 是 | 客户端类型，保存到会话记录中 |

示例：

```json
{
  "account": "alice@example.com",
  "pwd": "your-password",
  "login_type": 1,
  "client_type": "web"
}
```

登录成功时，`data` 包含 `token` 和 `userInfo`：

```json
{
  "code": 0,
  "msg": "Success",
  "data": {
    "token": {
      "access_token": "<access-token>",
      "refresh_token": "<refresh-token>",
      "token_type": "Bearer",
      "expires_in_ms": 900000
    },
    "userInfo": {
      "uid": "user-id",
      "name": "Alice",
      "created_time": 1795875398963,
      "updated_time": 1795875398963
    }
  }
}
```

- `client_type` 为 `web` 时，Refresh Token 通过 Cookie 返回，JSON 中省略 `token.refresh_token`；其他客户端类型的 JSON 响应包含该字段。
- `expires_in_ms` 是 Access Token 的有效时长，单位为毫秒；通常不超过 900000。
- 用户信息中的 `created_time`、`updated_time` 是 Unix 毫秒时间戳。

## 5. 刷新 Token

### `POST /go-pan/v1/public/refresh`

无需 Access Token 鉴权。服务端会验证 Refresh Token，并轮换该会话的 Refresh Token ID。

请求体：

```json
{
  "refresh_token": "<refresh-token>"
}
```

成功响应的 `data` 是新的 TokenPair：

```json
{
  "code": 0,
  "msg": "Success",
  "data": {
    "access_token": "<new-access-token>",
    "refresh_token": "<new-refresh-token>",
    "token_type": "Bearer",
    "expires_in_ms": 900000
  }
}
```

浏览器客户端使用凭据模式发送请求，不需要 JSON 请求体；服务端从 Cookie 读取 Refresh Token。刷新成功后，新的 Refresh Token 写入 Cookie，响应 `data` 中只包含 Access Token。

原生客户端在 JSON 请求体中提交 `refresh_token`。刷新成功后，响应 `data` 包含新的 Access Token 和 Refresh Token；客户端应保存新令牌，并用新的 Refresh Token 替换旧值。

## 6. 文件接口

### `GET /go-pan/v1/getmyfiles`

需要在请求头中携带有效 Access Token。接口不需要请求体。查询参数如下：

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `parent_id` | string | 否 | 父文件夹的 `fid`；省略或传空字符串时查询根目录。传入文件夹 ID 时返回该目录下的文件和子文件夹 |
| `page` | integer | 否 | 页码，从 `1` 开始，默认 `1` |
| `limit` | integer | 否 | 每页数量，默认 `50`，范围为 `1` 至 `100` |

服务端按 `updated_time` 降序排列（最新在前）；更新时间相同时按文件名升序排列。不计算总数，服务端根据页码和每页数量计算查询偏移量；`has_more` 表示是否还有下一页。

```http
GET /go-pan/v1/getmyfiles?parent_id=folder-id&page=2&limit=50
Authorization: Bearer <access-token>
```

接口只返回当前用户 `file_status = 1` 且 `deleted_time IS NULL` 的记录。成功时 `data.files` 是本页内容。文件与文件夹都会返回；`file_key` 仅用于分享，不参与列表查询或分页。

```json
{
  "code": 0,
  "msg": "Success",
  "data": {
    "files": [
      {
        "file_type": 2,
        "file_key": "file-key",
        "name": "example.txt",
        "ext": "txt",
        "mime_type": "text/plain",
        "size_bytes": 1024,
        "is_starred": false,
        "file_status": 1,
        "version": 1,
        "created_time": 1795875398963,
        "updated_time": 1795875398963
      }
    ],
    "has_more": true
  }
}
```

### `POST /go-pan/v1/upload`

该路由也需要有效 Access Token。当前上传处理尚未将文件元数据写入 `file.file` 表，因此上传流程产生的文件不会出现在上述列表中。

## 7. 错误码

| code | 含义 | 客户端处理建议 |
| ---: | --- | --- |
| `0` | 成功 | 处理 `data` |
| `1000` | 参数无效 | 检查请求体和必填字段 |
| `1003` | 禁止访问或 Token 无效 | 检查 Refresh Token；通常需要重新登录 |
| `1004` | Access Token 已过期 | 调用刷新接口，成功后重试原请求 |
| `2001` | 用户注册失败 | 提示用户或稍后重试 |
| `2002` | 用户登录失败 | 检查账户和密码 |
| `5000` | 服务端错误 | 稍后重试或提示联系服务端 |

注册、登录、刷新和大多数 JWT 鉴权业务错误通过 HTTP 200 返回。Access Token 过期（`code: 1004`）返回 HTTP 401。
