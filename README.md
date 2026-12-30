# GitBook CLI (Go 重写版)

一个基于 Go 语言重写的 GitBook 命令行工具，提供简洁高效的 GitBook 常用操作。

## 项目背景

GitBook CLI 是一个已被废弃的 JavaScript 项目。虽然社区有贡献者基于 TypeScript 进行了重写，但使用体验仍不够理想。本项目使用 Go 语言和简单的前端技术，对 GitBook 的常用操作进行了重新实现，旨在提供更稳定、更快速的工具体验。

## 特性

- 🚀 **高性能**: 基于 Go 语言，启动速度快，资源占用低
- 📦 **轻量级**: 单一二进制文件，无需 Node.js 环境
- 🔧 **简单易用**: 保持与原生 GitBook CLI 相似的命令接口
- 📚 **功能完整**: 支持书籍初始化、本地预览、静态构建、电子书导出等核心功能
- 🎨 **现代化界面**: 简洁美观的前端预览界面

## 安装

### 从源码构建

```bash
git clone https://github.com/hitzhangjie/gitbook.git
cd gitbook/gitbook
go build -o gitbook
```

### 使用 Go 安装

```bash
go install github.com/hitzhangjie/gitbook@latest
```

## 快速开始

### 初始化一个 GitBook 项目

```bash
gitbook init
```

这将在当前目录创建一个新的 GitBook 项目，包含：
- `book.json` - 书籍配置文件
- `README.md` - 书籍介绍
- `SUMMARY.md` - 目录结构

### 本地预览

```bash
gitbook serve
```

启动本地开发服务器，默认在 `http://localhost:4000` 预览你的书籍。支持热重载，修改文件后自动刷新。

#### 阅读设置

点击左侧目录栏顶部的设置按钮可以打开阅读设置面板：

| 设置 | 说明 |
|------|------|
| 左侧章节目录宽度 | 调整左侧章节目录栏的宽度 |
| 右侧本章目录宽度 | 调整右侧当前章节目录栏的宽度 |
| 记住每章的阅读位置 | 默认开启。开启时重新打开读过的章节会回到上次停下的位置；关闭后每次都从章节开头显示 |

这些选择保存在本机浏览器的 `localStorage` 中，下次打开自动恢复；点击「重置设置」可恢复默认值。

阅读位置本身按章节记录在浏览器当前标签页的 `sessionStorage` 中：同一标签页内切换章节、刷新页面都会保留，关闭标签页后清空，服务端不会记录任何阅读进度。关闭「记住每章的阅读位置」时会同时清除已记录的阅读位置。

以上阅读界面和设置同样适用于 `gitbook build` 生成的静态站点。

### 构建静态网站

```bash
gitbook build [book] [output]
```

将 GitBook 项目构建为静态网站，输出到指定目录。

### 导出电子书

支持导出为多种格式：

```bash
# 导出 PDF
gitbook pdf [book] [output]

# 导出 EPUB
gitbook epub [book] [output]

# 导出 MOBI
gitbook mobi [book] [output]
```

### PlantUML 渲染（实验特性）

该特性默认关闭，不影响现有功能。开启后，Markdown 中的 PlantUML 图会在构建时渲染为 SVG，`gitbook serve` 和 `gitbook build` 均生效。

在 `book.json` 中开启：

```json
{
  "pluginsConfig": {
    "plantuml": {
      "enabled": true
    }
  }
}
```

也可以把 `"plantuml"` 加入 `"plugins"` 数组来开启。支持以下写法：

- ```` ```plantuml ```` 或 ```` ```puml ```` 代码块；
- 独立的 `@startuml ... @enduml` 代码块（与 VSCode PlantUML 插件的识别方式一致，源码文件本身无需改动）。

渲染后端可选：

| 配置 | 说明 |
|------|------|
| `renderer: "auto"`（默认） | 如果找到本地 `plantuml.jar` 且系统有 Java，则本地渲染；否则请求 PlantUML 服务 |
| `renderer: "local"` | 使用本地 `java -jar plantuml.jar` 渲染，离线可用、源码不外发 |
| `renderer: "server"` | 请求 PlantUML HTTP 服务渲染 |

可配置项及默认值：

```json
{
  "pluginsConfig": {
    "plantuml": {
      "enabled": true,
      "renderer": "auto",
      "server": "https://www.plantuml.com/plantuml",
      "jar": "/path/to/plantuml.jar",
      "timeout": "15s"
    }
  }
}
```

- `jar` 可配置为相对于书籍根目录的路径；不配置时 `auto` 会依次查找书籍根目录下的 `plantuml.jar` 和 `/usr/share/java/plantuml.jar`。
- `server` 可指向自建的 PlantUML Server（或兼容服务）；默认使用公共服务器 `https://www.plantuml.com/plantuml`，**这会把 PlantUML 源码发送到第三方服务**，涉及私有内容时请改用本地渲染或自建服务。
- 环境变量 `GITBOOK_PLANTUML_ENABLED`、`GITBOOK_PLANTUML_RENDERER`、`GITBOOK_PLANTUML_SERVER`、`GITBOOK_PLANTUML_JAR` 会覆盖配置文件中的对应项。

行为说明：

- **渲染失败自动回退**：当服务不可达、超时、语法错误或本地 jar 缺失/执行失败时，构建不会失败，而是回退为显示原始 PlantUML 代码块，并提供「复制源码」按钮，便于拷贝到其他工具中处理。
- **渲染成功时**：SVG 输出到 `_book/static/plantuml/<hash>.svg`，页面通过相对路径引用；图片右上角有低干扰的「查看源码」按钮，点击后展开可复制的原始代码。在 VSCode 中预览生成的 HTML 时也能正常显示。
- 渲染结果会按源码做内存缓存，`gitbook serve` 热重载时不会重复请求。

实现说明：PlantUML 官方渲染器是 Java 实现，目前没有可用的纯 Go 渲染库；本特性使用标准库实现了 PlantUML 的 raw DEFLATE + 自定义 Base64 URL 编码直接请求 HTTP 服务，或在配置后调用本地 `java -jar plantuml.jar`，不引入额外 Go 依赖。

### D2 渲染（实验特性）

该特性默认关闭，不影响现有功能。开启后，Markdown 中的 D2 图会在构建时渲染为 SVG，`gitbook serve` 和 `gitbook build` 均生效。

在 `book.json` 中开启：

```json
{
  "pluginsConfig": {
    "d2": {
      "enabled": true
    }
  }
}
```

也可以把 `"d2"` 加入 `"plugins"` 数组来开启。支持 ```` ```d2 ```` 和 ```` ```d2lang ```` 代码块。

可配置项及默认值：

```json
{
  "pluginsConfig": {
    "d2": {
      "enabled": true,
      "layout": "dagre",
      "theme": "default",
      "pad": 16,
      "timeout": "15s"
    }
  }
}
```

- `layout`：**布局引擎**，可选 `dagre`（D2 默认）、`elk` 或 `tala`；不配置时遵循 D2 源码中的 `vars.d2-config.layout-engine`，最终默认使用 `dagre`。注意这里不是 D2 源码里的 `layout: grid/sequence/...` 等图内布局模式。
- `theme`：主题，可填主题名称（如 `Grape Soda`、`grape-soda`）或数字 ID（默认 `0`，即 `Neutral Default`）；不配置时遵循 D2 源码中的主题配置。
- `pad`：图表内容四周的留白像素数，默认 `16`（D2 原生默认是 `100`，在文档中会让小图显得很大、留白过多）；设为 `0` 可完全去掉留白，设为 `100` 可恢复 D2 原生效果。
- `timeout`：单张图的渲染超时时间，默认 `15s`。
- 环境变量 `GITBOOK_D2_ENABLED`、`GITBOOK_D2_LAYOUT`、`GITBOOK_D2_THEME`、`GITBOOK_D2_PAD`、`GITBOOK_D2_TIMEOUT` 会覆盖配置文件中的对应项。

行为说明：

- **完全进程内渲染**：通过 D2 官方 Go 库 `d2lib` 在 `gitbook` 进程内完成解析、布局和 SVG 生成，**不需要安装 `d2` 二进制**，也不依赖任何外部服务；离线可用，源码不会外发。
- **渲染失败自动回退**：当语法错误、配置了不支持的主题/布局或超时等导致渲染失败时，构建不会失败，而是回退为显示原始 D2 代码块，并提供「复制源码」按钮。
- **渲染成功时**：SVG 输出到 `_book/static/d2/<hash>.svg`，页面通过相对路径引用；SVG 会写入自然像素宽高，页面只在容器放不下时按比例缩小，避免小图被拉伸放大；图片右上角有「查看源码」按钮，点击后展开可复制的原始代码。
- 渲染结果会按源码做内存缓存，`gitbook serve` 热重载时不会重复渲染。

实现说明：D2 没有单独的二进制调用路径，统一使用 Go 库 `github.com/d2lang/d2/d2lib`（v0.12.1）进程内渲染，`dagre`、`elk`、`tala` 三种布局引擎均内置在该库中，无需安装任何外部插件或 `d2` 二进制。由于该版本要求 Go 1.27.4+，项目构建环境需使用 Go 1.27.4 或更高版本（Go 1.21+ 默认的 `GOTOOLCHAIN=auto` 会自动下载所需工具链）。出于安全考虑未启用 D2 的文件 import（`...@file`），图中内容请直接写在代码块内。

## 命令说明

| 命令 | 说明 | 用法 |
|------|------|------|
| `init` | 初始化一个新的 GitBook 项目 | `gitbook init [directory]` |
| `serve` | 启动本地预览服务器 | `gitbook serve [book]` |
| `build` | 构建静态网站 | `gitbook build [book] [output]` |
| `pdf` | 导出为 PDF 格式 | `gitbook pdf [book] [output]` |
| `epub` | 导出为 EPUB 格式 | `gitbook epub [book] [output]` |
| `mobi` | 导出为 MOBI 格式 | `gitbook mobi [book] [output]` |
| `version` | 显示版本信息 | `gitbook version` |

## 项目结构

```
gitbook/
├── gitbook/              # 主程序
│   ├── main.go          # 入口文件
│   ├── commands/        # 命令实现
│   │   ├── cmd_init.go
│   │   ├── cmd_serve.go
│   │   ├── cmd_build.go
│   │   ├── cmd_pdf.go
│   │   ├── cmd_epub.go
│   │   ├── cmd_mobi.go
│   │   └── cmd_version.go
│   ├── book/            # 书籍配置和解析
│   ├── builder/          # 静态网站构建器
│   ├── server/           # 本地预览服务器
│   └── ebook/            # 电子书生成器
└── README.md
```

## 技术栈

- **后端**: Go 1.27.4+
- **前端**: 原生 JavaScript + CSS
- **依赖管理**: Go Modules
- **命令行框架**: Cobra

## 开发

### 环境要求

- Go 1.27.4 或更高版本（D2 依赖要求）

### 构建

```bash
cd gitbook
go build -o gitbook
```

### 运行测试

```bash
go test ./...
```

## 贡献

欢迎提交 Issue 和 Pull Request！

## 许可证

本项目采用 MIT 许可证。

## 致谢

本项目基于已废弃的 GitBook CLI 2.3.2 版本重写，感谢原项目及其社区贡献者的工作。

