# otx — OneTrust Explorer

Go CLI for the OneTrust REST API. Mirrors the architecture of `ddx`/`jx`/`mbx`:
single binary, OAuth 2.0 client-credentials with token cache+refresh, JSON-first
output, TTY-aware tables via go-pretty, gjson `--jq` filter, structured error
envelope with deterministic exit codes, a stderr note when rows are left behind,
read-only by default with writes gated behind `--confirm` + write credentials.

**v1.0.0 — all six phases shipped.** 25 top-level command groups covering every
OneTrust REST endpoint group: auth, config, consent (CMP), ucpm, dsar,
assessment, workflow, user (SCIM 2.0), role, credential, org, webhook, attach,
export, auditlog, tprm, datamap, discovery, risk, audit, incident, policy, esg,
ethics, coi, plus a parallel `overview` fan-out across modules.

The commands call the endpoints of the public
[OneTrust API reference](https://developer.onetrust.com). The endpoints of some
commands are not in it (see [Undocumented endpoints](#undocumented-endpoints)).

## Install

```bash
go install github.com/nicolasacchi/otx/cmd/otx@latest
# or
git clone https://github.com/nicolasacchi/otx
cd otx && make install
```

## Authentication

OneTrust uses OAuth 2.0 client-credentials. Get a credential pair from
**Global Settings → Access Management → Client Credentials** in the OneTrust UI.

Resolution order (flag > env > config file):

1. `--client-id`, `--client-secret`, `--base-url` flags
2. `OTX_CLIENT_ID`, `OTX_CLIENT_SECRET`, `OTX_BASE_URL` env vars
3. Named project from `~/.config/otx/config.toml`

```bash
otx config add production-eu \
  --client-id     "..." \
  --client-secret "..." \
  --base-url      "https://app-eu.onetrust.com"

otx config doctor   # token exchange + granted scopes
```

### Write safety

`POST` / `PUT` / `PATCH` / `DELETE` commands refuse to run without `--confirm` (alias `--yes`).
They use the write-scoped credential pair (`write_client_id`/`write_client_secret`
in the config profile, or `OTX_WRITE_CLIENT_ID`/`OTX_WRITE_CLIENT_SECRET` env).
If none is set, they use the normal pair: otx does not stop the write, and
OneTrust refuses it only if that pair has no write scope. An API key is used for
reads and writes alike.
Without `--confirm` you get `kind:write_locked` (exit 6). With `--confirm` but
read-only credentials you get `kind:forbidden_scope` (exit 2).
With `--dry-run` (alone, no `--confirm` needed) a write prints `{dry_run, method, url, headers, body}`
(`headers` only for a header that names a data subject, with its value masked)
and exits 0 without sending the write; reads still run. A body over 4,096 bytes is cut: `body` is then a
string, with `body_truncated: true` and the full size in `body_bytes`. A write with neither flag is `write_locked`.

Retries: network errors and HTTP 5xx are retried only for idempotent methods
(GET/HEAD/PUT/DELETE/OPTIONS) and read-only POST queries (search/aggregate
endpoints; several lists are POST queries, and need no `--confirm`); a plain POST/PATCH is never replayed. HTTP 429 is retried for every
method; `Retry-After` waits are capped at 60s.

## Global flags

| Flag | Default | Purpose |
|------|---------|---------|
| `--client-id` | — | OAuth client_id |
| `--client-secret` | — | OAuth client_secret |
| `--base-url` | `https://app-eu.onetrust.com` | Tenant origin |
| `--project` | (default profile) | Named profile from config |
| `--json` | auto on pipe | Force JSON output |
| `--jq` | — | gjson path filter (NOT real jq) |
| `--limit` | 50 | Max rows of a paginated list (0 = unlimited) |
| `--rows` | — | Another form of `--limit`: N rows, or 0 for all when `--limit` is not given |
| `--quiet` | false | No notes on stderr |
| `--confirm`, `--yes` | false | Required for any write (`--yes` is an alias) |
| `--dry-run` | false | Print the intended write (method, URL, body) and exit 0 without sending it; reads still run |
| `--verbose` | false | Log requests/responses to stderr. In the URL, personal data is masked as for `--timing` (also in `--dry-run` previews and errors; a preview keeps numeric ids, and an error of a file download shows only the host), and so is a data subject identifier sent in a header |
| `--timing` | false | Print the duration of each HTTP request to stderr, retries and token requests included (`timing: GET <url without query> 200 123ms`). In the path, data subject identifiers, e-mail addresses and phone-like numbers are masked |

Time ranges: `consent receipt list`, `auditlog login-history` and
`auditlog activity search` take `--from` and `--to` as `1h`, `7d`, `now-2h`,
`2026-05-19` (00:00 UTC), RFC3339 or an epoch, and read them as UTC. `--from`
alone ends now. An invalid value stops the command with exit code 3. Other
commands do not have these flags, except for `export bulk create` (yyyy-mm-dd)
and `esg metric list` (yyyy-mm-dd).

## Commands

### `otx overview`

```bash
otx overview --window 24h
```

Parallel fan-out across modules — single-call snapshot. Each section runs
concurrently with its own error envelope on failure (so a partial outage
doesn't abort the call). Sections: `consent_receipts`, `dsar_open`,
`assessment_under_review`, `incidents_recent`, `vendors`, `auth`
(token expires_in), `scopes` (count granted).

Consent receipts, DSAR requests and recent incidents have no total in the API, so
otx counts them: above 1000 the section has 1000 and `"more": true`.

### `otx config`

```bash
otx config add <name> --client-id … --client-secret … [--base-url …] \
                      [--write-client-id …] [--write-client-secret …]
otx config remove <name>
otx config use <name>            # set as default profile
otx config list                  # all profiles, secrets masked
otx config current               # active profile + config path
otx config doctor                # OAuth token + granted scopes
```

### `otx auth`

```bash
otx auth token get            # masked bearer preview + expires_at
otx auth token get --reveal   # print the full bearer (default is masked)
otx auth token refresh        # invalidate cache and re-fetch (masked)
otx auth token validate       # does OneTrust accept the token?
otx auth scopes list          # OAuth scopes granted to current credentials
otx auth scopes check <scope> # true, false or "unknown"
```

OneTrust has no endpoint that lists scopes: otx reads them from the answer to the
token request. With an API key they are not known. `role scope list` and
`credential scope list` print the same list.

### `otx consent`

```bash
otx consent receipt list --from 24h
otx consent receipt list --data-subject-id <identifier>   # not together with --from/--to
otx consent receipt get <identifier>
otx consent receipt create --file body.json --confirm     # POST /request/v1/consentreceipts/identified
otx consent receipt bulk   --file body.json --confirm     # POST /request/v1/consentreceipts/bulk

otx consent purpose list
otx consent purpose get <purpose-id>

otx consent group list
otx consent group get <group-id>
otx consent group settings

otx consent collection-point list

otx consent subject list
otx consent subject get <identifier>
```

`<identifier>` is what identifies the data subject to OneTrust, for example an
e-mail address, not a UUID.

### `otx ucpm`

```bash
otx ucpm preference get <identifier>
otx ucpm preference update --preference-center <uuid> --data-subject-id <identifier> \
                           --file body.json --confirm
otx ucpm subject get <identifier>
otx ucpm subject create --data-subject-id <identifier> --file body.json --confirm
otx ucpm subject list
otx ucpm consent-group list
```

### `otx dsar`

```bash
otx dsar request list --status IN_PROGRESS
otx dsar request get <id>
otx dsar request create --template <web-form-template-uuid> --file body.json --confirm
otx dsar request cancel <id> --stage REJECTED --reason "duplicate" --confirm   # default stage: CANCELLED
otx dsar stage update <id> --stage COMPLETE --confirm
otx dsar subtask list <id>
otx dsar subtask complete <subtask-id> --confirm
otx dsar poll <id> --interval 5s --timeout 10m
```

`--language` (default `en-us`) chooses the language of the request data.

### `otx assessment` / `otx tprm` / `otx workflow`

```bash
otx assessment list --stage UNDER_REVIEW
otx assessment launch --file body.json --confirm
otx assessment workflow submit <id> --confirm
otx assessment workflow complete <id> --result <result-id> --comment "..." --confirm
otx assessment result list                                       # the result options
otx assessment link list <record-id> --reference-type INVENTORY  # assessments of a vendor, asset, ...
otx assessment link add <id> --to <id2>,<id3> --confirm
otx assessment risk list <id>
otx assessment risk create <id> --file body.json --confirm
otx assessment attachment upload <id> --section <id> --question <id> --file evidence.pdf --confirm

otx tprm vendor list --rows 0
otx tprm vendor get <id>
otx tprm vendor link-child <parent> <child> --confirm
otx tprm assessment list --vendor <id>
otx tprm questionnaire send --file body.json --confirm
otx tprm score get <vendor-id>

otx workflow workflow export <workflow-name>
otx workflow workflow import --file workflow.json --confirm
otx workflow workflow {list,get,create}
otx workflow task {list,create,complete}
otx workflow approval {list,approve,reject}
```

### `otx datamap` / `otx discovery` / `otx risk`

```bash
otx datamap inventory list --type vendors   # or assets, processing-activities, entities
otx datamap inventory upsert-by-ref --type vendors --file body.json --confirm
otx datamap link list <inv-id> --type assets    # the assets linked to the item
otx datamap link add <inv-id> --file links.json --confirm
otx datamap link remove <inv-id> <inventory-association-id> --confirm
otx datamap ropa generate --confirm
otx datamap ropa export
otx datamap classification {list,create}
otx datamap schema get --type processing-activities

otx discovery scan create --file scan.json --confirm
otx discovery scan list --data-source <id>      # default: the jobs of all data sources
otx discovery poll <job-id> --interval 10s --timeout 60m
otx discovery classify submit <job-id> --file data.json --confirm
otx discovery detector {list,create}

otx risk it-risk {list,get,create,update}
```

### `otx audit` / `otx incident` / `otx policy`

```bash
otx audit workpaper {list,get,create}
otx audit finding {list,get,create,update}
otx audit plan {list,get}

otx incident list --stage IN_PROGRESS
otx incident create --file body.json --confirm
otx incident update <id> --file body.json --confirm   # needs name, incidentTypeName, orgGroupId
otx incident workflow-advance <id> --to RESOLVED --confirm

otx policy policy {list,get,create,update}      # --compliance-type standards for other documents
otx policy notice {list,get}
otx policy template list
```

### `otx user` (SCIM 2.0) / `otx role` / `otx credential` / `otx org` / `otx webhook`

```bash
otx user list --filter 'userName eq "alice"'
otx user create --file scim-user.json --confirm
otx user update <id> --file patch.json --confirm
otx user group add-user <group-id> --user-ids <id1>,<id2> --confirm
otx user schema list

otx role list
otx role assign <role-id> --user <user-id> --org <organization-id> --confirm
otx role revoke <role-id> --user <user-id> --org <organization-id> --confirm
otx role scope grant <role-id> CONSENTMANAGER_WRITE --confirm
otx role scope revoke <role-id> AUDIT_READ --confirm

otx credential client {list,create,delete}
otx credential api-key {list,create,delete}     # legacy; warn-on-use

otx org {list,get,create}
otx org delete <external-id> --target <external-id> --confirm   # --target receives the objects

otx webhook subscribe --file body.json --confirm
otx webhook event {list,replay}
```

### `otx attach` / `otx export` / `otx auditlog`

```bash
otx attach upload --file evidence.pdf --ref <record-uuid> --type 50 --confirm   # max 64MB; types in --help
otx attach download <id> --out file.bin
otx attach subject-zip <identifier>                 # downloads .zip (or --data-subject-id <identifier>)

otx export bulk create --type CONSENT_RECEIPTS --from 2026-05-01 --to 2026-05-19 \
                       --await --out receipts.csv --confirm
otx export bulk list --limit 10                     # newest first
otx export bulk status <id>
otx export bulk download <id> --out file.csv
otx export poll <id> --timeout 30m                  # exit 1 when the job failed, expired or was cancelled

otx auditlog login-history --from 24h
otx auditlog activity search --user <id> --action edit   # changes made to one user
```

### `otx esg` / `otx ethics` / `otx coi`

```bash
otx esg metric list --from 2026-01-01 --to 2026-06-30     # ⚠ deprecated June 2025
otx esg framework list
otx esg report generate --file body.json --confirm

otx ethics case {list,get,update}
otx ethics hotline-config get

otx coi disclosure {submit,list,get}
otx coi approval {list,approve}
```

### Undocumented endpoints

The endpoints of these commands are not in the public API reference (checked in
December 2026). Their `--help` says so, and they can be missing on your tenant:

`webhook *`, `ethics *`, `coi *`, `credential client *`, `credential api-key *`,
`role scope grant|revoke`, `workflow workflow list|get|create`,
`workflow task list`, `workflow approval *`, `datamap ropa *`,
`tprm questionnaire qra-suggest`, `audit workpaper create`, `audit finding *`,
`policy policy update`, `policy template list`, `discovery scan results`,
`discovery classify *`, `esg metric get`, `esg framework list`, `esg report *`.

When the tenant has no such route, the error is `kind:not_publicly_documented`
(exit 6). For the other commands it is `no_endpoint`, or `non_json_response` when
OneTrust answers with its web page (exit 4): the module is not active on the
tenant, or OneTrust no longer serves the path. The ID is not the cause.

## Output

- **TTY** → go-pretty table (where a column definition exists).
- **Pipe / `--json` / `--jq`** → indented JSON.
- **`--jq`** is gjson syntax. Array projection: `#.{id:Id, name:Name}`. Index:
  `0.Id`. Filter: `#(Status=="Active")#`.

- **Incomplete lists**: stdout stays a bare array. When more rows exist, stderr
  says `note: showing 50 of 120 rows, more exist; ...`. When the API itself stops
  before its own total, the note says so instead. `--quiet` hides the note.

- **Jobs that do not complete**: `export poll`, `export bulk create --await`,
  `discovery poll` and `dsar poll` print the job on stdout and exit with 1. Only
  COMPLETED is a success; for a DSAR a rejected request is not one either.
- **Consent receipts** come newest first. The API holds the last 90 days and
  accepts 24 hours per request, so otx reads a longer range day by day.

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Generic / network; an awaited job that did not complete |
| 2 | Auth failed / forbidden scope |
| 3 | Validation error (400, 409, 422) |
| 4 | Not found (404), or no such API route on the tenant |
| 5 | Rate limited (429) |
| 6 | Deprecated endpoint / not publicly documented / write-locked |
| 7 | Async-job timeout |

A blank argument or text flag, such as `consent receipt get "$ID"` with the variable unset, exits 3 before any
request: it is never read as "not given". Only `--jq` and the credential
flags (`--client-id`, `--client-secret`, `--api-key`) may be blank.

## Architecture

```
cmd/otx/main.go
internal/client/        HTTP client, OAuth token provider, retries, pagination
internal/commands/      One file per command group (Cobra)
internal/config/        TOML multi-profile loader with read/write credential split
internal/output/        TTY detect, go-pretty tables, gjson filter, JSON envelope
```

## License

MIT
