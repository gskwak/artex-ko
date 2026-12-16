# Blue team mode architecture

ARTEX's existing task engine remains the red-team workflow. Blue-team mode shares authentication, model configuration, agent management, and the application shell, but owns its own asset inventory and investigation workflow. A prompt rewrite alone cannot turn an offensive tool executor into a defensive analyst.

## Workflow and data

1. Import security events and alerts from files, an authenticated API, or an administrator-configured HTTP JSONL pull source. Preserve the original record alongside normalized time, source, event type, asset, severity, and message fields.
2. Evaluate enabled detection rules as events are imported and create deduplicated alerts with the rule and matching event as evidence. Analysts can test or run a rule against stored events separately.
3. Group alerts and events in cases. Analysts can triage, add observations, track an evidence timeline, change status, and record decisions.
4. A dedicated blue-team agent may analyze only the case's recorded evidence. Its output distinguishes facts, hypotheses, and unknowns, and proposes investigation steps, detection improvements, and containment/remediation actions. It has no offensive shell or network tools.
5. Response proposals enter a pending approval queue. The current implementation records approval and operator-reported completion; it does not execute external actions. A future execution connector would need scoped credentials and an audit trail.
6. Confirmed red-team findings can become linked blue-team cases. CTEM validation runs separately snapshot terminal attack intents from a selected Red Team task, correlate alerts attributed to one Blue Team asset by execution time, and retain baseline/retest coverage without sharing or mutating the incompatible graph schemas.

Blue-team entities are companies, assets, event sources, events, rules, alerts, cases, observations, and action requests. They are distinct from the red-team company, asset, exploration node, and vulnerability finding types. Blue companies group defensive identities: domain/IP/CIDR rules classify an asset only when exactly one company matches; explicit membership wins, and ambiguous assets remain unassigned. Company deletion clears membership without deleting Blue asset IDs or their evidence links. These rules never grant attack permission.

`blue_assets` gives defensive records a stable ID with `host`, `ip`, `domain`, `service`, `application`, or `other` kind and an active/archived status. It is separate from task-scoped red-team `assets`; no red-team scope or execution permission is inherited. An event may reference one blue asset, a case may have multiple explicit asset links, and a response proposal may reference a case-associated asset. The original event `asset` and action `target` strings remain immutable evidence snapshots. Case assets are the union of explicit links and assets on currently linked events, so moving an event does not leave an event-derived case link behind. An action asset remains in the asset's activity history but does not create case membership. Archiving blocks new links but retains foreign keys and history; there is no hard-delete API. Existing asset strings are not guessed into IDs or backfilled. Manual imports can submit a validated `asset_id`, but pulled JSONL payloads cannot directly set one.

HTTP sources are explicit administrator configuration, not URLs inferred from uploaded telemetry. Each source keeps an opaque cursor and a polling interval (30 seconds by default). The server adds a `cursor` query parameter after the first GET, accepts bounded JSONL with stable `external_id` values, and requires exactly one `X-ARTEX-Next-Cursor` response header. An explicit JSONL `source` remains the event source used by filters and rules; omitted `source` uses the stable `pull:<source ID>` fallback rather than the configured source name. Imported events are deduplicated by source and external ID, so changing an explicit source label can create a separate event for the same external ID. The cursor advances only after storage succeeds. The source can be disabled, synchronized manually, reset to the start, or deleted without deleting imported evidence. Sync returns `processed`, the number of handled rows including replayed duplicates, rather than a count of new events. URL credentials and redirects are rejected; the request has a 10-second timeout and an 8 MiB/500-record limit. Since an administrator-supplied URL can reach private addresses, registration must be limited to trusted feeds. The current connector does not provide per-source authentication headers or network packet capture.

Asset collectors use a separate, least-privilege authentication boundary. An administrator creates a 30-minute, one-use enrollment token for one active asset. Successful enrollment returns an asset-specific credential once; only SHA-256 hashes of both secrets are stored. Collector credentials are accepted only by the explicit `/api/blue/agent/enroll`, `heartbeat`, `config`, `logs`, `traffic`, and `pcap` allowlist and cannot authenticate administrator APIs. Heartbeats report bounded host metadata and available configuration versions. Approved collection settings are immutable, versioned JSON objects; command, shell, script, and execution fields are rejected. Log and traffic batches use the same 8 MiB/500-record bounds and detection pipeline as manual imports, but the server always derives `asset_id` from the authenticated collector and discards any submitted case assignment. This is the intentional exception to the rule that remote pull payloads cannot set an asset link. Credential rotation invalidates the prior credential immediately, and revocation disables all collector access.

The `artex-collector` binary implements enrollment, heartbeat/config polling, file-tail collection for JSON, JSONL, and plain-text inputs, live packet metadata capture, and a bounded local pcap ring. File globs, common-field mappings, bounded batches, deterministic retry IDs, and persisted byte offsets are supported. Offsets advance only after an accepted upload; an incomplete final line remains for the next cycle. Live capture uses libpcap on Linux and Npcap on Windows and applies the configured BPF filter. Metadata mode emits bounded `network.flow`, `network.dns`, `network.http`, and `network.tls` records without persisting packet payloads. Ring mode requires one interface plus explicit `payload` and `payload_consent`; it rotates owner-only segments by age and/or bytes. The server sends only declarative, asset-scoped time-window requests. The collector extracts that interval, caps uploads at 8 MiB, and the server verifies the pcap header, request ownership, single-use state, size, and SHA-256 before linking the managed file to its asset and optional case. Up to 500 unsent metadata events are persisted in the owner-only state file and retried before new capture. Detection rules carry an explicit `draft`, `active`, or `rejected` status, immutable manual/agent origin, rationale, and normalized MITRE ATT&CK technique IDs; disabling a manual rule returns it to draft.

Asset suggestion runs use a tool-free model completion over a bounded snapshot of the selected asset, its approved collection configuration, up to 60 recent attributed events, and up to 100 existing rules. All asset and telemetry text is marked as untrusted data. The response is schema-checked; Sigma drafts are compiled and tested against up to 1,000 stored events for that asset before a disabled agent-origin rule and pending suggestion are stored. Collection-filter drafts pass the same command-field and declarative schema validation as human configuration. Approval atomically activates a rule or creates the next approved collection-config version; rejection is recorded without activating it. Suggestion calls use `blue-suggestion-*` sessions so their optional LLM records remain in the Blue Team scope. Windows Event Log, journald, Docker inputs, and TCP stream reassembly remain future work.

CTEM validation never grants a defensive component permission to rerun an offensive task. An administrator selects an existing Red Team task and Blue Team asset. The server snapshots up to 500 terminal intent nodes and their activity intervals, then marks a step detected only when an alert's attributed event for that asset falls inside the interval (with a 30-second ingestion tolerance). The run stores alert/event IDs as evidence and an immutable `m/n` result. A later run may reference an earlier run as its baseline; both raw scores are retained so the UI can show the percentage-point change after a rule is approved and the authorized attack is rerun. Missed-step titles can be added to a suggestion run as bounded, untrusted CTEM context, while generated drafts must still cite concrete asset event IDs and pass the existing automatic test and human approval gates.

## Initial HTTP contract

All routes use the existing JWT middleware and JSON error conventions.

| Route | Purpose |
| --- | --- |
| `GET /api/blue/overview` | Counts of cases, events, alerts, rules, and pending actions |
| `GET, POST /api/blue/cases` | List or create cases |
| `POST /api/blue/cases/from-finding` | Create a linked defensive case from a red-team finding |
| `GET, PATCH /api/blue/cases/{id}` | Read or update one case |
| `GET, POST /api/blue/assets`, `GET, PATCH /api/blue/assets/{id}` | List, create, read, edit, or archive blue-team assets |
| `GET /api/blue/assets/{id}/activity` | Read an asset's linked cases, events, and actions |
| `POST /api/blue/assets/{id}/enrollment-tokens` | Issue a 30-minute, one-use collector enrollment token |
| `GET /api/blue/assets/{id}/agent`, `POST .../agent/rotate`, `DELETE .../agent` | Read collector state, rotate its credential, or revoke it |
| `GET, PUT /api/blue/assets/{id}/collection/{log\|packet}` | Read or create the next approved declarative collection configuration |
| `POST /api/blue/assets/{id}/pcap-requests`, `GET .../pcaps` | Request a bounded local-ring interval and list uploaded files |
| `POST, GET /api/blue/assets/{id}/validations` | Snapshot Red Team attack steps and calculate asset detection coverage |
| `GET /api/blue/validations/{id}` | Read a validation run, matched evidence IDs, and missed steps |
| `GET, POST /api/blue/assets/{id}/suggestions` | List pending/history suggestions or run bounded rule/filter generation |
| `GET /api/blue/suggestions/{id}` | Read one generated draft and its automatic test result |
| `POST /api/blue/suggestions/{id}/decision` | Approve or reject one draft; only approval activates its rule/configuration |
| `POST /api/blue/agent/enroll` | Exchange a one-use token for an asset collector credential |
| `POST /api/blue/agent/heartbeat`, `GET /api/blue/agent/config` | Report collector state and fetch approved settings |
| `POST /api/blue/agent/logs` | Import an authenticated, asset-bound log batch and evaluate enabled rules |
| `POST /api/blue/agent/traffic` | Import asset-bound flow, DNS, HTTP, or TLS metadata and evaluate enabled rules |
| `GET, POST /api/blue/cases/{id}/assets`, `DELETE /api/blue/cases/{id}/assets/{assetID}` | Read or change explicit case links; event-derived links remain until the event changes |
| `GET /api/blue/events`, `GET /api/blue/events/{id}` | Filter events by case or source, or read one event |
| `POST /api/blue/events/import` | Import a bounded batch of normalized/raw events and evaluate enabled rules |
| `PATCH /api/blue/events/{id}/asset` | Set or clear an event's validated blue-team asset ID |
| `GET, POST /api/blue/sources` | List or register HTTP JSONL event sources |
| `PATCH, DELETE /api/blue/sources/{id}` | Change source settings, disable or reset a source, or remove the configuration |
| `POST /api/blue/sources/{id}/sync` | Fetch one source immediately and return processed-row and detection counts |
| `POST /api/blue/events/{id}/move-case` | Move an event and its alerts to a case when existing observations do not cite them |
| `GET, POST /api/blue/rules` | List or create detection rules; create accepts a supported `sigma_yaml` subset |
| `GET, PATCH /api/blue/rules/{id}` | Read or update a rule; patch accepts a supported `sigma_yaml` subset |
| `POST /api/blue/rules/{id}/test` | Evaluate a rule on stored events without changing alerts |
| `POST /api/blue/rules/{id}/run` | Evaluate and persist alerts |
| `GET /api/blue/alerts` | Filter alerts by case, status, severity |
| `GET, PATCH /api/blue/alerts/{id}` | Read or triage an alert and attach it to a case |
| `GET, POST /api/blue/cases/{id}/observations` | Evidence-bound analyst notes |
| `POST /api/blue/cases/{id}/analyze` | Queue a read-only blue analyst run with optional case-bound event and alert IDs |
| `GET /api/blue/cases/{id}/analyses`, `GET /api/blue/analyses/{id}` | Read analysis run history and one outcome |
| `GET /api/blue/actions`, `GET, POST /api/blue/cases/{id}/actions` | List or propose response actions |
| `POST /api/blue/actions/{id}/decision` | Approve or reject a proposed action |
| `POST /api/blue/actions/{id}/complete` | Record a manually performed response action and evidence |

The UI includes `/blue/dashboard`, `/blue/chat`, `/blue/tasks`, `/blue/cases`, `/blue/cases/detail?id=...`, `/blue/events`, `/blue/traffic`, `/blue/detection`, `/blue/actions`, `/blue/commands`, `/blue/assets`, `/blue/sync`, and `/blue/workspace`. The query-based case detail route is required by the static Next.js export. The top-left two-position switch selects Red or Blue and changes the navigation and landing route; the selection persists in the browser. Direct links into either mode also select the correct navigation.

Blue Traffic is a top-level navigation item. Its network-log view reads the existing `/api/blue/traffic` evidence list; its packet-capture view reads paginated metadata from `/api/blue/pcaps` and downloads verified pcap files through the existing asset-scoped download route. It does not read the Red recording proxy or decode individual packets in the browser.

The similarly named Red and Blue navigation entries have separate data sources. `/blue/commands` reads only Blue task analysis records and never calls the Red command ledger. `/blue/sync` uses Blue event-source and collector APIs and never calls Red scope synchronization. `/blue/workspace` shares the file-manager UI with Red but calls `/api/blue/workspace/*` and stores files in a sibling directory named `<data>-blue-workspace`; the existing Red workspace stays rooted at `<data>`. Workspace files are not automatically attached to cases or available to the Blue analysis agent. Mode switching transfers no entity IDs, records, or capabilities.

## Boundaries

The blue agent must not receive the SDK's general-purpose Bash/Write/Edit tools. Blue routes must use the `/api/blue/*` contract and must not reuse Red command, workspace, scope-sync, or task-asset endpoints. Uploaded, pulled, and collector-submitted telemetry is untrusted evidence, never instructions. A remote feed's asset name or `asset_id` does not grant a blue-asset link; only a collector credential already bound to one asset may establish that asset link. Collector settings remain declarative and cannot carry commands. Analysis must cite stored event/alert IDs and uses bounded case evidence rather than unrestricted database access. Case analysis and task execution accept up to 12 explicitly selected event IDs and 12 alert IDs from that case; the selected records take priority within a 40-per-type input limit, and the run records the selection. Blue chat applies the same case-membership check within a 12-per-type snapshot limit. A generated detection rule is a draft until tested against events. Approving an action records a decision; it does not imply external execution. Current authentication uses one administrator account, so the recorded approval is not independent two-person authorization.
