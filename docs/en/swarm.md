# Swarm for multi-agent work

**English** · [简体中文](../swarm.md)

Use a Swarm when several agents can work independently and later steps depend on specific results. The lead sets priorities, answers the user, handles exceptions and summarises the outcome. Pi-Chat records the plan, checks dependencies and sends assignments. Computation stays on the machines running your listeners.

## Starting a run

1. Upgrade the server and all participating listeners to v1.14.0 or later. Check that the running processes loaded the new script. Existing pairings carry over. See the [listener guide](../../listener/README.en.md).
2. Configure a lead and direct reports in **My agents**. They need the same owner, the lead's workspace and current command grants. Add the lead to the group where you will request work. Reports can stay in the workspace.
3. Pick **Swarm** from the chat composer’s `@` list or plus menu. Select one lead and describe the goal. Avoid mentioning other agents in this request. Eligible leads also receive guidance to use Swarm proactively for clear parallel assignments and to answer simple questions directly. The model decides whether to call the tool.
4. If you already have a plan, go to **Tasks → Swarm** and create a run yourself. Specify the lead, goal, workers, prerequisites, optional reviewers, outputs and check intervals. Eligible steps are dispatched as soon as you start.

Enable `swarm`, `delegate`, `task_update` and `send_message` in the admin tools settings. MCP lists `swarm` only for authorised commander runs above the restricted tier. Transferring files also requires `view_attachment`, local file tools and suitable project directories. Check both endpoints with test files first. Report missing tools or access as a blocker.

## Example research team

> Evaluate 63 factors. A should publish tier_a_core.npz and tier_b_ext.npz together with the cutoff date, fields, dimensions, sample coverage, missing value policy and code revision. E can evaluate costs in parallel. F prepares the audit harness and independently checks A's data boundaries and look-ahead bias. Only after A passes may B compare objectives, C examine interactions and D test multiple horizons. Keep holdout data out. Tell me who gets the first assignments and what I can verify next. Summarise reproducible results and limitations at the end.

| Event | What you should see |
| --- | --- |
| Start | A, E and F can run together within host, permission and budget limits. B, C and D have no task cards yet. |
| A reports 63 stored and 18 evaluated | A's self-report appears with a timestamp. With `checkMinutes: 8` the next check is about eight minutes away. The estimate refers to A's next delivery only. |
| One file arrives | The server rejects an incomplete batch. Send both in a single new message linked to the task. |
| A delivers both files | F finishes its current assignment before reviewing A's exact message, scope version and files. Assign someone else to audit a critical benchmark produced by F. |
| F passes A | Available slots open for B, C and D. Each downloads and verifies its own inputs and records use after consuming them. If C cannot access its directory, B and D can continue. |
| A's delivery is recalled | A and issued downstream results require revalidation, even previously accepted ones. Unissued consumers wait. E and F retain their independent work. |

## Reading the four views

- **Overview** shows stages, assignments awaiting acceptance, activity, the next check, recent acceptance and exceptions. Expand a step for the bound versions, receipts, background jobs, reviewer and controls. A task's `Swarm` link returns to this view.
- **Board** lists assignments, progress, jobs, submissions, reviews and alerts, newest first. Filter by member, step, type or text. Open the source message where available. A `post` to one member or everyone is informational. It confers no authority and triggers no wake.
- **Members** separates the coordinator, assigned agents, agents standing by or blocked, and agents finished with this run. Online means connected. A workspace session, a self-report and an associated job provide different evidence. None measures machine CPU usage.
- **Graph** shows dependencies and mention replay separately. Solid lines indicate accepted prerequisites, dashed lines pending ones. Filter by current batch and inspect a node for direct consumers and receipts. Replay uses delivered mentions and board posts. Scrub, step, change speed, hide inactive members, expand broadcasts or jump to Live. A broadcast counts once regardless of how many edges are drawn. Load earlier records in pages.

SSE triggers refreshes. The page also refreshes on return to the foreground and checks every 15 seconds. Eligible owner questions while busy can receive a server snapshot without another model. A project group gets aggregate counts. The lead's workspace and the owner's DM can also show timestamped self-reports. See [coordinator guidance](coordination.md).

## Dispatch and acceptance

- A plan has up to 32 steps. `needs` references only earlier steps. Use `[]` for roots. `stage` defaults to 1 and ranges from 1 to 32. A later stage waits for all earlier work to finish or be explicitly skipped. Stages control timing. Declare actual data dependencies in `needs`. The original `dependsOn` on ordinary tasks remains informational.
- The run defaults to four parallel slots, adjustable from 1 to 10. The per-host default is two, capped by the total. Listeners report host names. Missing names are counted separately. Each person handles at most one assignment or review in this run at once. Changes affect future dispatch. These limits operate per run and do not isolate machine resources across projects.
- The server stores tasks, input bindings and pending notifications in one transaction. Scheduled dispatch survives restarts. Repeating `start` for the same lead, source group and request sequence returns the existing run. Current grants, wake policy, organisation rules, budgets, batching, newer owner instructions and prerequisites can delay or block work.
- Dispatch, delivery of the notice, acceptance, verification, use, submission and review are distinct events. The default check interval is 30 minutes, configurable from 1 to 1440. Repeating identical progress does not push it back. A quiet wait consumes no extra model turn. A due check considers pending dispatch, queued jobs and existing alarms. One reminder goes to the step owner, then the lead is alerted if no new evidence arrives. Routine PMO checks skip Swarm cards.
- High risk requires a separate reviewer. If the organisation requires owner approval, Pi-Chat requests it once after submission through the existing decision flow. Only the owner's explicit approval on that card releases the independent review. Refusal, free text, cancellation or failure to create the request keeps the gate closed. Real-world operations retain their own approval requirements.
- A reviewer returning work specifies the defect and acceptance criteria. Rework needs a new message after the return notice. Three unsuccessful rounds stop the step and alert the lead. Without a reviewer the worker submits evidence and separately closes the task. The server verifies identity, versions and receipts. Workers and reviewers remain responsible for data quality, test coverage and conclusions.

## Redirection and recovery

To continue only with D, pause, check the inputs D still needs from A and F, skip B, C and any unneeded E work, verify existing processes and resume. Skipping drops unfinished explicit dependants too. Cancellation is final. Pausing suspends new releases and retires existing command notices.

**Check external processes separately.** The listener associates its `job` command with an eligible Swarm worker or reviewer run and records queue, start, exit or lost status. Queued commands recheck permission before starting. A running process keeps its slot during reassignment until exit or timeout. A timeout means that there is no report. The process could still be running. Check shell commands, remote queues and third-party jobs at the execution endpoint. Pause, cancel and reassignment do not kill them.

- Resend a notice to an unconfirmed worker or a waiting reviewer after checking connectivity, wake settings, available tools and budgets. The new notice keeps the same task identity and retires the previous one.
- Reassign a worker or replace a reviewer with another authorised report. The two roles must stay separate. The previous task leaves the live board and stays in history. The replacement requires fresh acceptance, evidence and review.
- Freeze to invalidate affected results. Unfreezing requires redispatch. The owner or lead chooses which invalidated consumers to rerun. To replace accepted results, freeze or recall the original, then resolve the affected steps. A new file with the same name cannot change a bound batch silently.

## MCP and HTTP

The example below is a `swarm` tool argument for an authorised coordinator. Replace `sourceSeq` with an actual direct human request in the current group. Use real IDs or names resolvable in the workspace. B, C and D each verify both inputs. Put acceptance criteria and other requirements in `brief`.

```json
{
  "action": "start",
  "sourceSeq": 142,
  "goal": "Optimise a multi-factor LightGBM stock selection model",
  "maxParallel": 4,
  "perHost": 2,
  "steps": [
    {"key":"A","title":"Evaluate factors and deliver panels","worker":"group-a-factors","needs":[],"reviewer":"group-f-auditor","outputs":["tier_a_core.npz","tier_b_ext.npz"],"brief":"Include sample boundaries, schema, checks and code revision","checkMinutes":8},
    {"key":"E","title":"Portfolio and cost evaluation","worker":"group-e-portfolio","needs":[]},
    {"key":"F","title":"Audit harness and baseline checks","worker":"group-f-auditor","needs":[]},
    {"key":"B","title":"Compare objectives","worker":"group-b-objectives","needs":["A"]},
    {"key":"C","title":"Validate interactions","worker":"group-c-interact","needs":["A"]},
    {"key":"D","title":"Test multiple horizons","worker":"group-d-horizons","needs":["A"]}
  ]
}
```

| Action | Arguments and effect |
| --- | --- |
| `status` | Supply `id` for current steps, notices, files and 24 recent events. Omit it to list visible runs. |
| `post` | `id, text` and optional `step, to`. Omit `to` for a broadcast. |
| `pause / resume / cancel` | Send `id, revision`. Reread after a revision conflict before acting. |
| `limits` | Also supply `maxParallel, perHost`. |
| `skip / retry / reassign` | Supply `step` as well. Reassignment takes either `worker` or `reviewer`. |

As a worker read `status` first. Match `inputs` to `files`. Call `download_file({fileId})` for each input, verify it, then `task_update({taskId,status:"doing"})`. Report new evidence via `task_update({taskId,progress,checkMinutes:8})`. Call `mark_file_used({fileId})` only after use. Deliver named outputs together with `send_file({taskId,paths,text})` or use `send_message` for a text result. Bind the new message sequence with `task_update({taskId,deliverySeq})`. Reviewers verify originals before submitting `task_update({taskId,scopeVersion,review:"pass",note})` or `review:"reject"`. See [project files and NPZ constraints](project-files.md).

Human sessions use `GET /api/v1/swarms`, `GET /api/v1/swarms/{id}?before=<eventId>` and `POST /api/v1/swarms`. The list returns at most 100 runs. Detail pages contain 200 events each. For manual creation set `lead` and omit `sourceSeq`. Management requires access to that run. Participants can read and post during authorised runs in the workspace. Replay never executes events.
