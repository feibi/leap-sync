# 架构

- `internal/engine` 负责同步规划、冲突处理和文件复制。每个目标独立保存快照，同步时先汇总到源，再分发到健康目标。
- `internal/scheduler` 负责文件监听、防抖和定时同步。
- `internal/store` 使用 SQLite 保存规则、目标、快照、冲突和日志。
- `internal/platform` 负责云盘路径识别、便携路径转换和目标目录标记。
- `internal/ui` 提供桌面界面和规则管理。

目录目标使用 `.leap-sync-marker` 确认目标仍可用。目标不可用或触发批量删除保护时，其他目标继续同步。
