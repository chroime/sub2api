# Grok 分组 403 重复请求保护实施计划

> **For agentic workers:** Use superpowers:subagent-driven-development for independent UI work and specification/code-quality review. Execute dependent backend tasks sequentially. Steps use checkbox syntax for tracking.

**Goal:** 在 Grok 分组中持久化配置重复 403 保护开关、匹配规则和 N/T/C 阈值。

**Architecture:** 独立 domain 配置负责默认值、复制与校验；service guard 负责按分组/规则/配置版本隔离的短期状态；现有分组 API、Ent 仓储、认证缓存和 Vue 表单透传配置。保持现有三个 HTTP 入口和本地 429 协议。

**Tech Stack:** Go、Ent、PostgreSQL JSONB、Vue 3、TypeScript、Vitest。

## 数据契约

分组字段 `grok_forbidden_replay_config`：未配置/null 表示兼容旧默认；显式对象如下：

```json
{
  "enabled": true,
  "revision": "server-generated-on-policy-change",
  "rules": [{
    "id": "default", "name": "重复 403", "enabled": true,
    "error_match": "all", "keywords": [], "request_match": "exact",
    "threshold": 1, "window_seconds": 60, "cooldown_seconds": 60
  }]
}
```

`error_match` 为 all/content_policy/keywords；`request_match` 为 exact/json。Revision 由服务端管理，前端可读但不能覆盖。最多 16 条规则，阈值 1–100，窗口 1–3600 秒，冷却 1–86400 秒。ID 唯一且最多 64 字符，名称最多 128 字符，自定义关键词最多 32 个、每个最多 256 字符。禁用规则也校验配置。

## Task 1：domain 配置与 guard 行为

Files：新增 `backend/internal/domain/grok_forbidden_replay.go` 及测试；修改 `backend/internal/service/grok_forbidden_replay_guard.go` 和测试。

- [x] 先加入默认、显式关闭、非法数字、重复 ID、关键词必填的配置回归，执行 `go test ./internal/domain -run GrokForbiddenReplay -count=1` 并确认缺失功能失败。
- [x] 实现配置结构、深拷贝、默认配置、严格校验。
- [x] 加入 guard 行为测试：关闭放行；2 次/10 秒触发，5 秒冷却；窗口过期；不同分组和 revision 隔离；两个规则命中取最长等待；关键词/内容匹配；JSON 语义匹配、重复键/非法 JSON 退回原文。
- [x] 实现 `NewGrokForbiddenReplayGuardWithConfig(apiKeyID, groupID, path, body, config)`，保留旧构造函数兼容；入口请求终态最多计一次，时间戳窗口和有上限的内存状态。
- [x] 上游状态记录扩展为携带错误分类信息，成功覆盖之前 403；不在日志存储请求或上游原文。
- [x] 执行 `go test ./internal/domain ./internal/service -run 'GrokForbiddenReplay|GrokContentPolicy' -count=1`，确认通过。

## Task 2：持久化与管理接口

Files：`backend/ent/schema/group.go`、新迁移 `296_group_grok_forbidden_replay.sql`、Ent 生成文件；`backend/internal/service/group.go`、`admin_service.go`、`admin_group.go`、`admin_group_duplicate.go`；`backend/internal/repository/group_repo.go`、`api_key_repo.go`；`backend/internal/handler/admin/group_handler.go`、`dto/types.go`、`dto/mapper.go` 及现有实际 mapper 文件。

- [x] 先补服务创建/编辑/省略/复制/版本轮换和 admin DTO 测试，确认没有透传时失败。
- [x] 增加 nullable JSONB 字段及 domain 别名和 Group 指针字段；`go generate ./ent` 后检查生成差异。
- [x] 省略更新保留原值；配置变化生成新 UUID；未变化保存保留 revision；非 Grok 分组不开放配置。
- [x] 仓储创建、更新、读回和 API Key group 投影完整透传，复制分组为新配置生成新 revision。
- [x] 保护规则只出现在管理员 DTO；普通用户 DTO 不披露内部配置。
- [x] 在隔离测试数据库验证新旧/空/禁用配置读回、幂等迁移和创建/更新。

## Task 3：认证缓存与 HTTP 入口

Files：`backend/internal/service/api_key_auth_cache.go`、`api_key_auth_cache_impl.go`、新缓存回归；`backend/internal/handler/grok_forbidden_replay_guard.go`、三个现有调用点及 handler 测试。

- [x] 先加入旧快照拒绝、深拷贝往返、关闭后 handler 放行的测试。
- [x] 升级认证快照版本，加入配置深拷贝；沿用分组保存的 cache invalidation。
- [x] 三个调用点传入绑定分组；日志增加 group_id/rule_id，沿用本地 429、Retry-After、Ops 业务限制标识。
- [x] 测试 recovered/disconnected、不同终态和非 Grok 平台回归。

## Task 4：管理员 UI

Files：新增 `frontend/src/components/admin/group/GroupGrokForbiddenReplaySettings.vue`、配置辅助 TS 文件和测试；修改 `frontend/src/views/admin/GroupsView.vue`、`frontend/src/types/index.ts` / 现有 group types、管理员 API 输入类型及中英 locale。

- [x] 新组件先写交互测试，覆盖总开关、规则增删/开关、全部字段编辑与校验、默认兼容及复制隔离。
- [x] 组件遵循已有分组样式；显示开启/关闭、三种错误匹配、两种请求匹配、阈值/窗口/冷却，说明不会暂停整个 Key。
- [x] 创建和编辑均仅 Grok 展示；初始化/重置/保存/编辑回填完整接入，禁止表单共享引用。
- [x] Vitest 验证实际 GroupsView API 保存与重新打开配置；执行相关测试、typecheck、build。

## Task 5：集成验收与交付

- [x] 执行相关 domain/service/repository/handler 测试和迁移测试；Go race 支持时验证计数并发。
- [x] 执行 `go test ./...`、`go vet ./...`、前端相关 Vitest 和 `pnpm build`；记录实际命令和结果。
- [x] 审查配置默认值、关闭语义、缓存失效、规则隔离和上游状态分类；修复评审发现的问题并复测。
- [x] 检查 UI 实际渲染，保留预览或截图供用户审阅。
- [x] 提交功能及验收说明。用户已授权合并 main、push 后更新 38，完整远端备份异地复制到 G:/backup/oreniva；全部工作完成并保存回执后休眠电脑。

## 已有基线

- 工作区 `C:/Users/Cracker/.codex/worktrees/channel-status-recent24/sub2api`，新分支 `codex/grok-group-403-policy-20261128`。
- 原有 `TestGrokForbiddenReplayGuard*` 已通过；保留原有未跟踪的 `.playwright-cli/`、`backend/scripts/__pycache__/`。
- Go 使用 E 盘 TEMP/TMP/GOCACHE/GOTMPDIR；所有生产操作仅已核实的只读采集。
