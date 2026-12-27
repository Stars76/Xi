<div align="center">

<img src="resources/icon.png" alt="汐" width="84" />

# 汐 · Xi

**一款纯 Go 原生渲染的桌面专注与待办应用：一张纸，一片用字符写成的海**

零 Electron · 零 WebView2 · 单可执行文件（~15 MB）· 数据只在你的电脑上

[![License: MIT](https://img.shields.io/badge/License-MIT-007CFF.svg)](LICENSE)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27+-00ADD8.svg)](go.mod)
[![Platform: Windows](https://img.shields.io/badge/Platform-Windows-0066D6.svg)](#安装与使用)

</div>

---

## 界面一览

![汐 · 专注钟：清晨的字符海，水位就是剩余时间](docs/screenshots/showcase.png)

| 今日事（纸白 × 海蓝） | 专注钟 · 蓝鲸浮出 |
| :---: | :---: |
| ![今日事](docs/screenshots/today-light.png) | ![专注钟 蓝鲸](docs/screenshots/focus-whale-light.png) |

| 深色 · 月夜与灯塔 | 年度统计 · 52 周专注热力图 |
| :---: | :---: |
| ![深海夜蓝灯塔](docs/screenshots/focus-night-dark.png) | ![年度热力图](docs/screenshots/stats-heatmap.png) |

| 日历 · 旁边就是那天的安排 | 每周统计 · 每天多少分钟，时间花在哪 |
| :---: | :---: |
| ![日历](docs/screenshots/calendar.png) | ![每周统计](docs/screenshots/stats-week.png) |

---

## 核心特性

- **极简原生架构**：基于 Go + [`github.com/egoist/mygo`](https://github.com/egoist/mygo)（Direct2D / D3D11 原生 GPU 渲染），不打包浏览器内核，冷启动迅捷、常驻轻量。
- **今日事待办工作台**：
  - 纸白底的页面抬头，底边一条潮水带：它是专注钟那片海的缩小版，待机时满水，专注时随剩余时间下降。
  - 一句话加任务：输入 `明天下午3点交周报` 或 `每周一例会 9:30`，日期、闹钟和重复一次设好，识别结果当场显示。
  - 支持子任务拆解、拖拽排序、未完自动顺延，以及底部可折叠「已完成」分组。
  - 每项任务的日期、闹钟与重复在同一处安排：可推到今天以后的任意一天，重复可选每天、工作日、每周几或每月几号。
  - 到点的提醒留在窗口顶上，直到处理：完成、开始专注，或者过一会儿再提醒。
  - 还没定日子的事放进“以后再说”；任务可以写备注、加步骤；粘贴一份清单，每行成一件任务。
  - 随手记：在任何程序里按下快捷键，写一句话、回车就记好了。
  - `Ctrl+F` 搜索所有日子的任务、步骤与备注；删除、改期等操作都能撤销，常用操作只用键盘就能完成。
- **专注钟与字符海**：
  - 整片海只由 `~ ≈ ≋` 三种字符连续铺成，水位就是剩余时间；背景是一张纸白，没有任何填色。
  - 支持可修改的多轮番茄计划、自定义专注与休息时长、每日专注目标，休息可跳过或延长；可弹出置顶小窗（与主窗共享同一片海），还能收成 `264×50` 的细条。
  - **天气决定海况**：晴、雨、雷雨、雾、雪各有自己的浪。雨是落下的字符，闪电是写在天海之间的一道折线，起雾时水面淡入雾中；可选 Open-Meteo 实况天气同步。
  - **昼夜靠光来表现**：清晨与黄昏有贴着海平线的太阳，夜里有月亮和星星，水面上有一道被照亮的光带；阴雨天没有日月。
  - **6 种彩蛋各有出处**：垂钓小船出现在晴或雾的白天，海盗船出现在雷雨中或入夜后，灯塔在夜里或雾与雷雨中点亮，极光属于专注满 50 分钟的晴夜，海豚在晴天专注时出现，蓝鲸在完成一轮专注后浮出。它们浮在真实的水面上，点击有回应，并记入图鉴。
- **立体声程序化天气环境音**：纯 Go 实时合成海浪、细雨、雷雨与微风 4 套立体声环境白噪音，专注计时自动淡入、暂停自动淡出，无需任何外部音频文件。
- **日历、统计与 Markdown 复盘**：
  - 日历直接展示每日专注分钟数与任务完成状态；点一天，旁边就是当天的安排，可以加任务、勾选，也能把任务拖到别的日子。
  - 统计页提供每日 24h 时间轴（支持手写补录与覆写），每周、每月的时段分布、每天的分钟数与各项任务用时，可以往前翻、与上一期比较，以及 52 周纯海蓝年度热力图。
  - 内置 Obsidian / Notion Markdown 复盘模板（每日复盘 / 单任务 / 周报），一键复制或导出 `.md`。
- **本地安全存储与桌面常驻**：
  - 数据全部存储在本地：原子写入，每天自动备份，可从任意一份备份恢复，一键导入 / 导出 JSON。
  - 支持系统托盘常驻、开机静默自启、全局快捷键、任务栏进度与右键菜单，并无缝兼容历史存档目录。

---

## 安装与使用

### 下载

需要 64 位的 Windows 10 或 11。前往 [Releases](https://github.com/Stars76/Xi/releases/latest) 下载其中一个，两种用的是同一份数据，可以随时互换：

| 文件 | 说明 |
| --- | --- |
| `Xi-setup.exe` | **安装版**：装在自己的用户目录，不需要管理员权限；有开始菜单与桌面快捷方式，可在 Windows 的“设置 → 应用”里卸载 |
| `Xi.exe` | **便携版**：单个文件，双击即可运行 |

程序没有代码签名，首次运行时 Windows 可能提示“Windows 已保护你的电脑”，点“更多信息 → 仍要运行”即可。想先核对文件，可以比较它的 SHA-256 与发布页上的 `checksums.txt`：

```powershell
Get-FileHash .\Xi-setup.exe
```

发布页里名为“预览版”的是随每次提交自动构建的最新版，可能不稳定。

### 更新与卸载

- **更新**：在“设置 → 数据与关于”里检查更新，下载新版后直接运行；正在运行的旧版会先保存并退出（3.1.0 及更早的版本要先从托盘图标的右键菜单退出）。每一版的变化见[更新日志](CHANGELOG.md)。
- **卸载**：安装版在 Windows 的“设置 → 应用”里卸载；便携版先在设置里关掉开机自启，再删除 `Xi.exe`。任务与记录会保留，不再需要时删除下面的数据文件夹即可。

### 数据与隐私

- 任务、记录与设置都在 `%AppData%\Xi`（设置页有“打开数据文件夹”），其中 `backups` 是每天的自动备份与导入前的备份，`logs` 是日志。换电脑时，用设置里的“导出备份”和“从文件恢复”。
- 只有两个功能会联网，默认都不开启：**实况天气**把你填写的城市名及其坐标发给 [Open-Meteo](https://open-meteo.com)；**检查更新**向 GitHub 查询最新的版本号。没有账号，没有统计，也不会自动下载。

### 快捷键

| 按键 | 作用 |
| --- | --- |
| `空格` | 开始 / 暂停 / 继续专注，小窗里也一样 |
| `Ctrl+N` | 新建任务，加到正在看的那一天 |
| `Ctrl+F` | 搜索任务、步骤与备注 |
| `Ctrl+1` … `Ctrl+5` | 今日事 / 专注钟 / 日历 / 统计 / 设置 |
| `Ctrl+Z` | 撤销上一步 |
| `Esc` | 关闭浮层或取消编辑，再按一次回到今日事 |
| 任务上：`空格` `F2` `Delete` `Alt+↑/↓` | 勾选、改标题、删除、调整顺序 |

设置里还可以启用三个在任何程序中都有效的全局快捷键：开始 / 暂停专注，记一件事，显示 / 隐藏主窗口。

### 启动参数

```powershell
# 静默启动到系统托盘（开机自启时使用）
.\Xi.exe --start-hidden

# 直接打开置顶小窗
.\Xi.exe --compact-timer

# 新建任务；开始或暂停专注（应用已在运行时，由它来执行）
.\Xi.exe --new-task
.\Xi.exe --toggle-timer

# 使用独立的数据目录（用于测试或多配置隔离）
.\Xi.exe --user-data .\my-data
```

---

## 从源码构建（Windows PowerShell）

环境要求：**Go 1.27+**（Windows amd64）

```powershell
# 1. 静态检查（含 mygo UI 框架检查）
go vet -tags mygo_nowebview ./...
go tool mygo vet

# 2. 运行全部单元测试
go test -tags mygo_nowebview -count=1 ./...

# 3. 编译单文件程序与安装包（产物位于 release\windows-amd64\ 下；加上 -skip-installer 则不生成安装包）
$env:GOFLAGS = "-tags=mygo_nowebview -buildvcs=false"
go tool mygo build
```

发布新版：改 `mygo.json` 与 `internal/uiapp/app.go` 里的版本号，在 `CHANGELOG.md` 顶部写上这一版的说明，然后推送同名标签（如 `v3.2.0`）。流程会在 Windows 上跑完测试，把安装、更新、卸载都试一遍，再发布。

---

## 目录结构

```text
Xi/
├── main.go                     # 单实例锁、CLI 参数、数据目录兼容与启动编排
├── mygo.json                   # MyGo 应用元数据（汐 / Xi）
├── CHANGELOG.md                # 更新日志，也是发布页上的说明
├── installer/                  # 安装包的补充脚本、配图与全流程检查
├── locales/                    # 框架自带文字的中文
├── resources/icon.png          # 应用图标
├── docs/screenshots/           # README 实景展示图
└── internal/
    ├── assets/                 # 嵌入的图标、托盘模板与开源许可
    ├── dateutil/               # 本地日期规范化、顺延差值与 HH:MM 闹钟解析
    ├── store/                  # Schema v2 本地存储引擎（原子写入、滚动备份、导入导出）
    ├── timer/                  # 专注钟状态机、多轮计划与任务闹钟调度
    ├── todo/                   # 今日事、子任务、重复任务与未完顺延
    ├── stats/                  # 日/周/月/年统计、24h 时间轴与 52 周热力图聚合
    ├── notes/                  # Obsidian / Notion Markdown 复盘模板引擎
    ├── sound/                  # 纯 Go 实时立体声环境白噪音与微音效合成
    ├── weather/                # Open-Meteo 实时天气查询客户端（可选开启）
    ├── release/                # 向 GitHub 查询最新版本
    └── uiapp/                  # 界面、字符海（海况、天气、昼夜、彩蛋）与托盘；设计规则见 design.go
```

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。程序里用到的其他开源软件及其许可证列在 [licenses.txt](internal/assets/licenses.txt)，应用里可在“设置 → 数据与关于”查看；增减依赖后，用 `XI_LICENSES=1` 跑一次 `go test -run TestLicenses .` 重新生成。
