# 主管 MCP 精简模式与跨群回执

## 设计评审

以原主卡是否得到有效回执为验收依据。把命令数减少与调用次数减少分别验证。模型不应通过重新发消息来判断上次是否成功，也不能用“已读”替代业务确认。

| 原方案的风险 | 本次取舍 | 仍需注意 |
| --- | --- | --- |
| 一个通用写工具同时容纳审批、交付和执行 | 同类动作共享入口。只读、删除、委派、协作和真人决定各自保留授权边界。调用时再次检查具体动作的底层权限 | 目录是工具视图，旧名称仍可由兼容客户端调用 |
| 交付需“发文、取号、写卡、回读” | 同群正式文字成果和证据关联同事务提交，返回当前状态与版本 | 独立验收、拒绝和结案仍分步。附件仍走原有传输接口 |
| 审核签过后没有返回路径 | 建卡时显式绑定本人原群主卡，外部签卡也能产生回执。原群只收到本地主卡号与结果类型 | 无关联的历史卡不会按名称猜测或自动补挂 |
| 把阻塞主卡放回可执行列表可能越过停点 | 结果走非指挥通知，核对进度和解除阻塞是两件不同的事 | 仍需合法授权才能派工。未确认回执在原群快照中保留 |
| 跨群委派继承另一群长聊天的跳数 | 有效来源、唯一直属收件人、不同群且在主管私有工作区的正式委派从第 1 跳开始。普通聊天原样计数 | 上限、唤醒预算、组织关系、互叫限制和审批仍生效 |
| 即时超限后从未读入口重新获得指挥权 | 新消息将试点相关的跳数拦截按目标入库。收件箱、重试令牌和消息视图共同遵守 | 旧消息无历史拒绝凭证。不能对全部旧消息推断拦截结论 |

## 接入与回退

默认 HTTP 路径 `/mcp` 保留原目录。已配置 `repairPairs` 的主管使用有执行编号的 project/full 回合时，服务端在群详情提供 `compactTools`。支持此协议的 Listener 在原生 MCP 回合选择 `/mcp?profile=compact`。受限会话、普通 agent 长期令牌、旧版客户端及 coord 桥不切换目录。上游工具和本地文件工具独立计数。管理员现有开关同时约束目录展示和调用。

在 Listener 进程设置 `PICHAT_COMPACT_MCP=off` 可恢复旧的原生工具目录。此开关不撤销已创建的回执、数据库结构、接力拦截或文件排队。服务端升级涉及 SQLite 迁移 62，增加 mentions.hop_stopped、task_returns 与 task_create_keys。发布前备份数据库及程序。回退程序应保留新增数据，旧版不会消费新的回执或检查新拦截标记。生产部署属于 owner 保留项。

## 12 个内置入口

下表列出底层功能全部打开时的目录。每次取 `tools/list` 的实际 action 枚举。只传当前动作需要的字段。不要把其他操作的占位值填入同一个请求。

| 工具 | action | 基本用法 |
| --- | --- | --- |
| work_status | snapshot、tasks、team、alarms | 默认空对象，一次查本群卡片、异常、提醒及待核回执。其他动作沿用原查询语义 |
| task | create、update、deliver | 建卡、进度或独审、原子交付 |
| message | send、forward | 分别发消息和转发。send 默认本群 |
| lookup | messages、attachment | 按 query 搜群消息，或按 fileId 预览 |
| web | search、fetch | 按 query 搜网页或按 url 读取，不与内部查询混用 |
| recall | personal、project | 查个人或项目记忆 |
| remember | personal、project | 按指定范围写 content |
| forget | personal、project | 按指定范围删除 memoryId |
| delegate | 原参数 | 委派直属下属，保存任务和消息，按原规则安排一次检查 |
| swarm | 原参数 | 保留原来源校验、独审与协作生命周期 |
| wake_me | list、set、cancel | 单独设定或取消提醒。默认快照不会新建提醒 |
| ask_decision | 原参数 | 保留真人决定卡。RepoLead 的普通裁决仍由既有指挥渠道传递 |

## 一条完整的交接

**建卡**　原主卡已由 owner 直接交办给当前主管，处于活跃跟踪状态。主管在协调群收到有效指令后创建自己负责的核验卡。使用已知的主卡 ID 绑定回程，勿把其他群的 ID 放进公开正文。绑定失败会回滚建卡。

```json
{"action":"create","title":"独立核验","sourceSeq":42,"dependsOn":[],"returnTaskId":"t_original","reviewerId":"a_reviewer"}
```

**交付**　使用建卡回执中返回的真实 taskId 与 scopeVersion。仅限当前群、自己负责、尚未交付且未冻结的卡。失败不会单独发出文字。通过 `structuredContent` 核对 seq、deliverySeq、status、reviewRequired 和 duplicate。

```json
{"action":"deliver","taskId":"t_local","scopeVersion":1,"text":"已核对运行环境和数据指纹，差异见本群证据。"}
```

**返回与核对**　普通核验卡完成、转入阻塞或独审驳回时，在同一事务写入结果。预算不足时只重试到期的回执，原群收到 task_return 通知。移交、撤回、冻结、停跟、新方向等会使旧关联失效。通知不复制原件、跨群 ID 或私聊正文。支持受限 MCP 的客户端可以用 task_update 回写。受限回合无法调用工具的客户端，可在下一个合法主管回合通过 work_status 的 pendingReturns 找到未确认项。

```json
{"taskId":"t_original","returnSeq":77,"progress":"核验结果已收到，仍等待原约束解除。"}
```

精简目录用 task 的 update 动作附上述三项。returnSeq 是原群通知号，不能使用外群消息号。确认只提交进度，不能夹带 status、授权、审核或派工。确认写入与进度更新同事务提交。新证据可以触发后续一次核对。

**投递判读**　message 与 delegate 的结构化结果区分 posted、queued、not_woken、duplicate 和 recalled。多人消息逐项检查 woken 和 notWoken。已有卡片或 queued 均不能证明接单。同一执行、同一群、相同参数的精简建卡、发信、转发、委派和正式交付可复用原记录。同一执行换令牌时仍可去重。不同执行、改写参数和外部操作不承诺恰好执行一次。写入结果不明确时必须先对账。

本地文件桥按当前运行串行处理，排队总量上限 8，轮到时若已等待超过 45 秒则拒绝启动。调用方断开或回合结束后不启动排队的写操作。保留原目录隔离、认证与文件校验。

## 验证

在仓库根目录执行下列命令。端到端脚本使用临时服务、虚构账号和真实 Listener，替换模型回合。需要 Go 和 Node.js，无需线上权限。

```sh
go test ./internal/server -run '^TestCompact' -count=1 -v
go test ./... -count=1
node --test listener/*.test.mjs
go build -o /tmp/pichat-compact ./cmd/pichat
node scripts/mcp-compact.mjs /tmp/pichat-compact
node scripts/swarm-planning.mjs /tmp/pichat-compact
```

## 后续验证边界

此次覆盖显式绑定的普通任务交接。尚未把任意聊天、所有普通后台作业和 RepoLead 自然语言裁决统一成结构化自动派工。之前的人类决定、样本隔离及业务预算保持有效。线上有效性需要单独统计接单、确认耗时、重复执行和人工介入。不能从工具数量或模拟回合推算线上提速比例。
