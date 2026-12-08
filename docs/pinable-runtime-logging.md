# PinableWork 运行时日志

平台 API / Worker 与 CLI Runner 使用 mlog 记录进程启动、就绪、关闭和分类后的关键失败。此日志不包含任务输出、请求正文、凭据或连接地址；部署原有的标准错误诊断和容器日志仍可照常读取，MCP 命令输出不变。

- Compose 默认：`${LOOPFORGE_DATA_DIR}/logs`（已挂载的数据目录）。
- 本机平台：`~/.agentflow/logs`；本机 Runner：`~/.agentflow-runner/logs`。自定义 Runner 状态文件时，使用其所在目录下的 `logs/`。
- 可通过 `PINABLE_WORK_LOG_DIR` 覆盖；用 Compose 时请指定容器内可写的已挂载路径。
- 文件名为 `agentflow-<PID>.log` 或 `agentflow-runner-<PID>.log`，格式为 JSON Lines。按进程分别轮转（10 MB、3 个备份、备份最多 7 天），避免热切换时多个进程写入同一文件。由部署侧定期清理已退出进程的旧文件。
