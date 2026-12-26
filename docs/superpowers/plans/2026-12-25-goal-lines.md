# Automatic goal tracking

The Workstreams tab follows a deliverable across updates, delegation, review and rework. A person can see the primary report, current risk and next check separately. Opening details marks an update as read. Answering a question still requires a reply in its original conversation.

## Identification

The agent handling the request decides whether it requires ongoing follow-up. Its normal task tools carry the expected outcome, a next verification condition or time, and the source message. The server checks that an agent's source is a live direct request to that agent in the same conversation. A human-created task can serve as its own source. A reminder supplies only the scheduled wake time. A one-off or supporting task can have a reminder without becoming a primary goal.

For active or blocked goals without an explicit checkpoint, migration 52 and subsequent report writes look for a distinct earlier progress report at least 24 hours before the current report. Both reports must come from the creator, assignee or lead. This is an automatic fallback for sustained work. Missing historical reports can leave a goal in the ordinary list. Clearing an active checkpoint suppresses inference until an explicit check is added again. The read path always rechecks the original request and membership.

The flowchart shows the latest explicit stage labels from the primary task, its highest-priority visible blocker or reported concern and the next verification condition. The current step can include a measurement. The previous and next steps are optional. An older unstructured report contributes only an excerpt and explicit health tags. Raw reports remain available in details. The user expands Assignments and reviews to draw visible parent links, with up to four leaves per view. The old prefix grouping remains available under How it works.

Migration 53 adds the current report's optional flow and a flag for progress superseded by a change to the goal. The server updates both alongside progress in the original task write. A different unstructured report, reassignment, review, closure or reopening clears old stage labels. A change of reviewer alone preserves the report. The overview omits flow data. The detail query returns it only for the authorized root without loading additional history.

Migration 54 separates follow-up from task status in the checkpoint record. A task owner or authorized agent can mark a tracked goal paused or taken over on explicit human instruction. The workstream moves out of active work. Its jobs, alarms and approvals remain under their existing controls. An explicit restart retires the earlier check until confirmed again. A delayed handoff cannot restart tracking.

For visible linked tasks, one batched query selects the latest transition and progress. The list and flowchart show the newest execution update and up to one separate acceptance, delivery, completion or recovery with attribution. A newer primary report supersedes these excerpts. The next check stays unconfirmed until the owner records or reaffirms it. Details retain the underlying reports. No background run or chat classification is needed.

The primary task ID is stable across title changes and reopening. Only explicit subtask, dispatch, review and rework relations establish ancestry. A shared title, source message or prerequisite cannot merge outcomes. A single agent and a group of collaborators use the same rules. Routine jobs remain ordinary tasks unless the agent incorrectly links them to a qualifying request and supplies follow-up evidence. Older tasks without sufficient evidence stay in the ordinary list.

## Permissions and cost

The server checks current membership at every hop and rechecks the membership snapshot before returning. A private intermediate conversation hides its descendants, including their activity times, events and risks. The same task controls govern changes, freezes and final acceptance.

The overview reads the indexed checkpoints in the viewer's groups, then follows the readable paths. The browser coalesces task events. The detail view refreshes when the selected path changes. Flowcharts load only on request. The feature introduces no scheduled model calls or periodic polling.

## Local verification

- [x] Go tests cover direct requests, recall, single-assistant conversations, personal questions, same-name tasks, delegation through private groups, completion, reopening, risk timestamps, task controls and migration from version 50. The automatic fallback also covers an unprefixed direct request, a burst of edits, explicit opt-out, background work and a superseded delivery.
- [x] Listener tests cover both prompt languages and the fresh task context. Browser unit tests cover per-account read markers, detail invalidation, reported phases, stale goals, risk and verification labels, explicit branches, deep chains and large forks.
- [x] Chromium exercised the embedded web app with synthetic accounts at 320, 390, 768 and 1360 CSS pixels. Switching between a drawer and its diagram reused the same detail response. Additional live updates verified that six unrelated edits made one additional summary request and no additional detail request.
- [x] Two consecutive web builds produced identical distribution files.

In a local HTTP test with four goals, adding 10,000 ordinary tasks and 20,000 unrelated events changed median summary latency from 2.93 ms to 3.06 ms over 60 requests per case, excluding three warm-ups. The larger case returned 2,582 bytes and had a p95 of 4.13 ms. The detail response with five visible sources had a median of 3.65 ms and a p95 of 4.15 ms over 24 requests. These measurements cover a single synthetic account on loopback. Production latency and the agent's classification accuracy still require observation.
