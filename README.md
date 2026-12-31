# writerobot-core

写字机应用的共享 Go 核心：**桌面版 `WriteRobotGo` 与 Android 版共用这一份代码**。两个平台的 UI（Wails 桌面前端 / Android WebView 页面）各自独立，只通过本模块共享算法与协议实现。

## 包

| 包 | 说明 |
|---|---|
| `engine` | `.gfont` 字体解析/写出（QQ TEA、ZIP 字形、贝塞尔采样）、统一排版管线（横线/方格/表格/自定义线条、软换行分页、标点规则、逐字字号/对齐）、G-code 生成、GRBL 协议状态机（`ok` 流控、暂停/继续/停止、TCP 与 Win32 串口）、轨迹模拟校验、固件参数、项目文件、绿色路径设置 |
| `engine/pymath` | 与 MT19937 / `getrandbits` 语义一致的确定性随机流 |
| `engine/uuid` | UUID 生成 |
| `wifidev` | GRBL over WiFi：地址规范化、局域网 `/24` 并发探测、状态查询 |

## 被谁引用

两个使用方都在同一父目录（`trae_projects/`）下，用 `replace` 指向本模块，无需发布版本：

```go
// write_robot/go-wails/go.mod 与 write-robot-android/core/go.mod
require github.com/QIANQIAN-QIU/writerobot-core v0.0.0
replace github.com/QIANQIAN-QIU/writerobot-core => ../../writerobot-core
```

- 桌面版：`../write_robot/go-wails`（Wails v2 壳 + 桌面 UI）
- Android 版：`../write-robot-android`（原生 Android WebView 壳 + gomobile 绑定）

## 测试

```bash
go test ./...
go vet ./...
```

`engine` 的字体测试会从 `../../write_robot/gfont/*.gfont` 读取本地字体文件；不存在时自动跳过。
