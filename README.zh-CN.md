# go-style-guard

这是一个面向 Codex 的 Go 代码风格守卫 skill，采用“先报告后修改”的工作方式。

扫描分两步：

1. 先海选候选问题
2. 再按黑白名单过滤

默认不会自动改代码。

## 安装到 Codex

这个 skill 本质上是一个目录，安装方式是放到 `$CODEX_HOME/skills` 下。

### 方式 A：软链接（推荐）

```bash
mkdir -p "$CODEX_HOME/skills"
ln -s "/绝对路径/xvpn-core/skills/go-style-guard" "$CODEX_HOME/skills/go-style-guard"
```

### 方式 B：复制

```bash
mkdir -p "$CODEX_HOME/skills"
cp -R "/绝对路径/xvpn-core/skills/go-style-guard" "$CODEX_HOME/skills/go-style-guard"
```

安装后建议新开一个 Codex 会话，让 skill 被重新发现。

## 目录说明

- Skill 入口：`SKILL.md`
- 默认配置：`config/style_guard_rules.yaml`
- 用户叠加配置示例：`config/style_guard_user_overlay.example.yaml`
- 扫描器：`scripts/scan_style_guard.go`

## 运行命令

在仓库根目录执行：

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -out docs/style_guard_report.md
```

## 使用用户配置叠加

默认配置 + 你的 overlay：

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -user-config skills/go-style-guard/config/style_guard_user_overlay.example.yaml \
  -out docs/style_guard_report.md
```

列表项叠加规则：

- `item`：新增
- `"-item"`：从默认列表删除

注意：YAML 里 `-item` 建议加引号。

## 项目本地 Overlay（默认自动加载）

扫描器默认会在 `-root` 下自动加载项目本地覆盖文件（如果存在）：

- `.skill-go-style-guard-rules.yaml`（推荐）
- `.skill-go-style-gurard-rules.yaml`（兼容历史笔误）

如需关闭自动加载：

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -no-project-overlay
```

## 如何改配置

编辑 `config/style_guard_rules.yaml`：

- `scope`：扫描范围与排除规则
- `naming.receiver`：receiver 长度与 token 规则
- `naming.symbol`：符号 token 黑白名单
- `naming.local`：短局部变量白名单
- `scheduler`：允许 sleep/ticker/loop 的调度路径

## 推荐使用流程

1. 先跑扫描生成报告
2. 优先看报告里的 `Message Aggregation`
3. 调整黑白名单
4. 再跑一轮扫描
5. 确认后再单独进行代码改名/重构
