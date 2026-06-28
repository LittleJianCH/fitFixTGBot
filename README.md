# FIT Fix Telegram Bot

Telegram Bot 用于修复 Magene C706 等国产码表生成的 FIT 文件：将 GCJ-02（火星坐标系）坐标纠偏为 WGS-84，方便上传 Strava。

所有功率、心率、海拔、时间等数据原样保留，只修改 GPS 坐标。

## 快速开始

### 1. 创建 Telegram Bot

在 Telegram 搜索 **@BotFather**，发送 `/newbot`，按提示创建后获取 Token。

### 2. 运行

```bash
# 本地运行
export TG_BOT_TOKEN="你的Token"
go run .

# Docker
docker run -d --restart=always \
  -e TG_BOT_TOKEN="你的Token" \
  ghcr.io/用户名/fitfixtgbot:master
```

### 3. 群组使用

Bot 直接支持群组聊天。需要关闭隐私模式：

1. 在 @BotFather 发送 `/setprivacy` → 选择你的 bot → **Disable**
2. 将 bot 拉入群组即可

## 文件命名

发送 `a.fit` → 返回 `a_fix.fit`（自动添加 `_fix` 后缀）。

## 项目结构

```
fitFixTGBot/
├── main.go                 # Telegram Bot 入口
├── gcjfix/                 # 独立坐标修复模块（零外部依赖）
│   ├── gcjfix.go           # GCJ-02 ↔ WGS-84 + FIT 二进制解析器
│   └── gcjfix_test.go      # 单元测试
├── Dockerfile              # 多阶段构建（golang → alpine）
├── .github/workflows/      # GitHub Actions 自动构建
└── go.mod
```

## 技术细节

- **坐标转换**：Krasovsky 1940 椭球参数，迭代逼近反解，残差 < 1e-9°（亚毫米）
- **FIT 解析**：纯 Go 标准库实现最小化 FIT 协议解析器，无需第三方 FIT 库
- **CRC 校验**：输出文件自动重算 CRC-16/CCITT

## 本地开发

```bash
cd fitFixTGBot
go test ./gcjfix/ -v    # 运行测试
go vet ./...             # 代码检查
go build .               # 编译
```

## CI/CD

推送到 GitHub 仓库后，GitHub Actions 自动构建 Docker 镜像并发布到 `ghcr.io`。详见 `.github/workflows/docker-build.yml`。
