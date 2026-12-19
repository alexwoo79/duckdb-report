# DuckDB Report Studio 安装与运行环境

本文档面向直接使用 GitHub Release 的用户，也包含从源码构建和准备报告运行时的步骤。

## 1. 支持平台

- macOS 13 或更高版本，Universal 包同时支持 Apple Silicon 与 Intel。
- Windows 10/11 x64，需要 Microsoft Edge WebView2 Runtime。
- Linux x64，需要 GTK 3 与 WebKitGTK 4.1。发布包面向 Ubuntu 24.04、Debian 13、Fedora 40+、Arch Linux 等同代或更新的 glibc 发行版。
- 应用内置 DuckDB 2.0 和前端资源，不要求用户单独安装 DuckDB 或 Node.js。

## 2. 从 Release 安装

从 [Releases](https://github.com/alexwoo79/duckdb-report/releases) 下载对应压缩包：

- `duckdb-report-v*-macos-universal.zip`
- `duckdb-report-v*-windows-amd64-setup.exe`（推荐）
- `duckdb-report-v*-windows-amd64.zip`
- `duckdb-report-v*-linux-amd64.zip`

macOS：

1. 解压后把 `duckdb_report.app` 移入“应用程序”。
2. 当前发布包未做 Apple Developer 公证。首次启动请右键应用并选择“打开”。

Windows：

1. 推荐运行 `duckdb-report-*-windows-amd64-setup.exe`。安装器按当前用户安装，不需要管理员权限，并提供桌面快捷方式、开始菜单入口和卸载程序。
2. 安装器会在缺少 WebView2 Runtime 时自动启动 Microsoft 官方引导安装程序。
3. 安装或升级时若应用仍在运行，安装器会提示先关闭应用再继续，避免覆盖失败。
4. 如需免安装使用，可解压 `duckdb-report-*-windows-amd64.zip` 后运行 `duckdb_report.exe`。
5. 当前发布包未做代码签名，SmartScreen 可能要求选择“更多信息”后确认运行。

Linux：

1. 解压 `duckdb-report-*-linux-amd64.zip`。
2. 确认已安装 GTK 3 与 WebKitGTK 4.1：

   ```bash
   # Ubuntu 24.04 / Debian 13
   sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0

   # Fedora
   sudo dnf install gtk3 webkit2gtk4.1

   # Arch Linux
   sudo pacman -S gtk3 webkit2gtk-4.1
   ```

3. 运行解压后的可执行文件：

   ```bash
   ./duckdb_report
   ```

应用默认工作区位于：

```text
macOS:   ~/Library/Application Support/duckdb_report
Windows: %APPDATA%\duckdb_report
Linux:   ${XDG_CONFIG_HOME:-~/.config}/duckdb_report
```

只有该默认工作区会初始化示例数据、SQL、模板和旧版工作流文件。通过设置页选择的其它目录
不会生成目录骨架；`workspace.duckdb`、SQL、QMD、报告和运行
目录只在实际需要时按需创建。

可以通过设置页切换工作区，或使用环境变量临时覆盖：

```text
DUCKDB_REPORT_HOME=/path/to/workspace
```

## 3. 报告运行时

应用本体和 SQL 工作台只需要内置 DuckDB。以下组件仅在使用 Quarto、R、Python 或 PDF 报告时需要。

### Quarto

所有 QMD 报告都需要 Quarto 1.8 或更高版本，并确保 `quarto` 位于 `PATH`。

从 [Quarto 下载页](https://quarto.org/docs/get-started/) 安装，安装后验证：

```bash
quarto --version
```

### Python 报告

需要 Python 3.10 或更高版本、Jupyter，以及示例 QMD 使用的包：

```bash
python3 -m pip install jupyter duckdb pandas matplotlib
python3 -m jupyter --version
```

Windows 可将 `python3` 替换为 `python` 或 `py`。

Linux 的系统 Python 可能被发行版标记为 externally managed。使用 `uv` 创建应用专用环境时：

```bash
uv venv --python /usr/bin/python3 ~/.local/share/duckdb-report/jupyter
uv pip install --python ~/.local/share/duckdb-report/jupyter/bin/python \
  jupyterlab ipykernel duckdb pandas matplotlib
~/.local/share/duckdb-report/jupyter/bin/python -m ipykernel install \
  --user --name duckdb-report --display-name "Python (DuckDB Report Studio)"
```

应用会自动发现这个 Linux Jupyter 环境，无需修改系统 Python。

### R 报告

需要 R 4.2 或更高版本。启动 R 后安装依赖：

```r
install.packages(c(
  "DBI", "duckdb", "dplyr", "ggplot2",
  "knitr", "ragg", "scales", "rmarkdown"
))
```

R 样例通过 `ragg_png` 图形设备生成图表，不依赖 XQuartz、`libSM` 或 Cairo DLL。

验证：

```bash
Rscript --version
```

### PDF 与中文字体

Quarto 使用内置 Typst 生成 PDF，不强制安装 LaTeX。PDF 可使用与操作系统匹配的中文字体：

- macOS：PingFang SC
- Windows：Microsoft YaHei
- Linux：Noto Sans CJK SC

应用会把当前系统对应的字体名注入报告模板。若系统缺少建议字体，请安装 `Noto Sans CJK SC`，或在 QMD 的 `params` 中设置 `report_font`。

只有自定义 XeLaTeX/LaTeX 模板才需要 TeX 发行版。Linux 可安装用户级 TinyTeX 与中文排版包：

```bash
Rscript -e 'tinytex::install_tinytex(add_path = TRUE)'
tlmgr install collection-latexrecommended xecjk
```

## 4. 内置资源

发布程序内嵌以下资源，用户不需要从源码目录复制：

- Vue 前端生产构建。
- `example/` 月度销售示例数据、SQL 和 QMD。
- `internal/workspace/starters/` 基础模板、SQL 与示例销售数据。
- `build/appicon.png`、`build/appicon.icns` 与 `build/windows/icon.ico`。

运行后产生的资源位于工作区：

```text
data/                 导入与示例数据
sql/                  用户 SQL
templates/            QMD 模板及 assets
runs/<run-id>/        报告、QMD、日志和 analysis.duckdb
exports/              报告与数据库发布包
workspace.duckdb      当前工作库
```

## 5. 从源码构建

准备：

- Go 1.26+
- Node.js 20+
- Wails 2.13.0（`make` 会自动运行固定版本，无需单独安装 CLI）
- 对应平台 C 编译器

Linux 还需要 GTK 3 与 WebKitGTK 4.1 开发包。Ubuntu 24.04/Debian 13：

```bash
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

Fedora：`sudo dnf install gcc pkg-config gtk3-devel webkit2gtk4.1-devel`。Arch Linux：`sudo pacman -S base-devel pkgconf gtk3 webkit2gtk-4.1`。

安装 Wails：

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
```

获取并构建：

```bash
git clone https://github.com/alexwoo79/duckdb-report.git
cd duckdb-report
make test
make build
```

macOS 输出：

```text
build/bin/duckdb_report.app
```

构建 macOS Universal 包：

```bash
wails build -platform darwin/universal -trimpath -ldflags="-s -w"
```

Windows 原生构建：

```powershell
make build-windows
```

Windows 输出：

```text
build\bin\duckdb_report.exe
build\bin\duckdb-report-cli.exe
build\bin\duckdb_report-amd64-installer.exe
```

`make build-windows` 会先构建 Windows CLI，再调用 Wails 的 NSIS 模块生成按当前用户
安装的 setup。NSIS 使用 LZMA 固体压缩，安装器内同时包含桌面程序与 CLI。也可以直接运行：

```powershell
wails build -platform windows/amd64 -nsis -installscope user -webview2 download -trimpath -ldflags="-s -w"
```

直接调用 Wails 前需要先执行 `make build-windows-cli`，确保 `build\bin\duckdb-report-cli.exe`
存在；同时需要安装 NSIS 3.x，并提供 `makensis.exe`。

macOS 也支持交叉构建 Windows x64。先安装 MinGW-w64 与 NSIS：

```bash
brew install mingw-w64 makensis
make build-windows
```

Linux 可安装 `gcc-mingw-w64-x86-64` 与 `nsis` 后运行同一命令。DuckDB 的 Windows
静态库依赖 CGO，`make build-windows` 会显式设置 `CGO_ENABLED=1`，并在 macOS/Linux
上使用 `x86_64-w64-mingw32-gcc/g++`；可通过 `WINDOWS_CC` 和 `WINDOWS_CXX` 覆盖编译器路径。

Linux 原生构建：

```bash
make build-linux
```

Linux 输出：

```text
build/bin/duckdb_report
build/bin/duckdb-report-cli
```

也可以直接运行 `GOTOOLCHAIN=go1.26.0 wails build -platform linux/amd64 -tags webkit2_41 -trimpath -ldflags="-s -w"`。`make` 与 GitHub Actions 默认使用 WebKitGTK 4.1，并固定 Wails 2.13 已验证的 Go 1.26 工具链；`make` 会通过 Go 运行项目固定的 Wails CLI，不依赖系统 `wails` shim。若目标系统只有 WebKitGTK 4.0，可在 Linux 原生环境使用 `make dev LINUX_WEBKIT_TAGS=webkit2_40` 或 `make build-linux LINUX_WEBKIT_TAGS=webkit2_40`。

构建独立 CLI：

```bash
make build-cli
```

发布包中的 CLI 可直接用于 Agent、脚本和定时任务：

```bash
duckdb-report-cli --workspace /path/to/workspace status --json
duckdb-report-cli --workspace /path/to/workspace doctor --json
duckdb-report-cli --workspace /path/to/workspace query \
  --file examples/monthly_sales/sql/03_pivot.sql --json
duckdb-report-cli --workspace /path/to/workspace query \
  --sql 'SELECT $region AS region' --param region=华东 --json
duckdb-report-cli --workspace /path/to/workspace query-page list --json
duckdb-report-cli --workspace /path/to/workspace query-page run <id> \
  --param start_date=2026-01-01 --json
duckdb-report-cli --workspace /path/to/workspace render \
  --template examples/monthly_sales/reports/monthly_sales_python.qmd \
  --query "SELECT * FROM region_category_pivot" --format html --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --format svg --output exports/er-diagram.svg --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --view workflow --format svg \
  --output exports/er-diagram-workflow.svg --json
duckdb-report-cli --workspace /path/to/workspace er-diagram \
  --format png --output exports/er-diagram.png --scale 2 --json
```

CLI 与桌面应用不能同时写入同一个 `workspace.duckdb`。运行 CLI 前应关闭对应窗口。

桌面端 Diagram 页分为“字段关系”和“整体流程”两个视图；字段关系只显示当前选中表的
直接物理外键，不读取 `ER_DIAGRAM`。CLI 默认 `--view fields` 汇总整个工作区的物理
外键，可用 `--table <名称>` 聚焦单表；`--view workflow` 独占读取完整 `ER_DIAGRAM`
清单，按表级来源 → 目标展示流程层次。`--theme dark|light` 切换主题，PNG 可用
`--scale 1..4` 调整清晰度。PNG 默认自动探测系统 CJK 字体，也可用
`--font /path/to/font.ttf` 指定。
桌面端“全部字段 / 精简字段”只切换字段显示，保留已拖动位置；可用“暂存布局”保存当前
坐标、缩放、平移与展开状态，并通过“恢复暂存”重新应用。暂存按工作区、表与视图隔离。

`query-page` 读取工作区 `query-pages.json` 中已保存的只读查询页，并复用桌面端的参数默认值、
类型转换和结果限制。创建、编辑和删除页面仍在桌面界面中完成；`query --param` 适合一次性
命名参数查询，SQL 中可使用显式类型转换，例如 `CAST($value AS INTEGER)`。

`doctor` 会直接检查工作区内 SQL 的语法、QMD 报告资源与运行时依赖，不读取旧工作流
配置。加入 `--explain` 会检查 SQL 查询计划绑定；`--strict`
会把 warning 作为失败返回。

Agent 场景直接使用仓库内的两套 Skill：

- [DuckDB SQL Analytics Skill](../skill/duckdb-sql-analytics/SKILL.md)：SQL 分析模式、
  R/Python 高级分析、Studio 3.0 工作区与 CLI 调用协议。
- [Excel Config Extractor Skill](../skill/excel-config-extractor/SKILL.md)：复杂 Excel 结构探查、
  声明式 YAML 提取、批量校验和结果输出；仅在用户明确要求特定复杂 Excel 收集或检查时
  调用，普通规则表格仍使用 DuckDB/pandas/Polars。

安装到 Codex：

```bash
mkdir -p "${CODEX_HOME:-$HOME/.codex}/skills"
cp -R skill/. "${CODEX_HOME:-$HOME/.codex}/skills/"
```

Release 与手动触发的三平台包都包含：

```text
duckdb_report       # macOS 为 .app，Windows 为 .exe
duckdb-report-cli   # macOS 为调用 app 内二进制的启动脚本
skill/duckdb-sql-analytics/
skill/excel-config-extractor/
README.md
docs/INSTALL.md
LICENSE
```

手动触发 `Release` 工作流时，默认会创建 `snapshot-<short-sha>` 预发布页面并上传三个 ZIP 与
Windows setup、`checksums.txt`。若只需要 Actions Artifact，可在触发时关闭 `publish_release`。

从 macOS 或 Linux 交叉编译 Windows 需要 MinGW-w64 与 NSIS。仓库的 GitHub Actions
Release 流程仍使用原生 Windows Runner 构建，避免本地工具链差异影响正式发布。

## 6. 常见问题

### 报告按钮被禁用

确认 QMD 中的代码块类型与已安装运行时一致：

- Python 代码块需要 Python、Jupyter 和 `jupyter` 命令。
- R 代码块需要 `Rscript`。
- QMD 在报告运行目录中直接读取自动生成的只读 `analysis.duckdb` 快照。

### PDF 中文显示为方框

确认系统已安装 Microsoft YaHei、PingFang SC 或 Noto Sans CJK SC。也可以在 QMD 的
`params` 或运行环境中覆盖字体：

```yaml
params:
  report_font: "Noto Sans CJK SC"
```

### Windows 无法启动

先确认 WebView2 Runtime 已安装。若界面出现 DuckDB 文件锁错误，请关闭重复启动的应用实例后再打开。

### Linux 无法启动或缺少 WebKitGTK

发布包动态依赖 GTK 3 与 WebKitGTK 4.1。可根据发行版安装 `libgtk-3-0t64`、`libwebkit2gtk-4.1-0`（Ubuntu/Debian），或 `gtk3`、`webkit2gtk4.1`（Fedora/Arch）。没有可用图形会话的服务器环境无法启动桌面界面。旧发行版如果只提供 WebKitGTK 4.0，需要自行从源码使用 `webkit2_40` 标签构建。

### Quarto 能执行但应用显示未找到

确保在启动应用前，`quarto`、`python3` 或 `Rscript` 已加入当前用户的 `PATH`。macOS 从 Finder 启动时不会读取交互式 shell 的临时 PATH 修改。
