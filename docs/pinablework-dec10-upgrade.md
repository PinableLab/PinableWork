# PinableWork 2026-12-10 上游合并：数据库升级

适用起点：PinableWork `0100429`，上游：Tencent/LoopForge `0bc5e43`。生产存储仍为 MySQL。合并源码不执行数据库升级。

## 升级顺序

1. 先按原有运维流程备份数据库并在隔离副本演练。确保存储空间充足；首次启动补列建表可能需要等待元数据锁。
2. 使用原部署流程启动新二进制并等待 `/api/health`。启动 AutoMigrate 补齐活动分片、助手记忆偏好、需求附件和通知 @ 成员字段。
3. 继续执行原有的 schema/seed 安装步骤。`scripts/install-schema-extensions.sh` 包含 `044_product_delivery_review_rework.sql`；即使此前已经应用 054–056，仍须允许这份较低编号的脚本执行。044 只调整未自定义相应节点的内置产品方案模板。
4. 可选 SQL 与启动 DDL 等效；要单独执行时按完整文件名识别，不要按数字编号重新执行旧的 Desktop 脚本：
   - `054_assistant_activity_chunks.sql`
   - `055_assistant_skills_memory.sql`
   - `056_issue_attachments.sql`
   - `056_notification_delivery_mentions.sql`

不要重新应用旧的 `056_desktop_project_delivery.sql`，它不属于此次变更。升级后核对现有 Desktop 派单、交付状态与回执、助手偏好、以及内置模板返工节点；有异常暂停上线并使用备份恢复，不删除现有表或猜测回滚 SQL。
