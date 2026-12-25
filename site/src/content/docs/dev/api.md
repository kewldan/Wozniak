---
title: HTTP API
description: Where the contract lives, how to try it and the parts used most.
---

- [Interactive reference](https://wozniak.m3105.ru/api/docs) on the team stand.
  Every server has its own at `/api/docs`, without internet access.
- [`api/openapi.yaml`](https://github.com/kewldan/Wozniak/blob/main/api/openapi.yaml)
  is the contract between `jobrun`, the server and the panel.
- [`api/agent.yaml`](https://github.com/kewldan/Wozniak/blob/main/api/agent.yaml)
  is what the server reads from an agent.
- [`api/README.md`](https://github.com/kewldan/Wozniak/blob/main/api/README.md)
  has request examples, error codes, delivery rules and code generation.

## Send an event

```sh
curl -i http://localhost:8080/api/v1/events \
  -H "Authorization: Bearer $WOZNIAK_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "type": "finish",
    "job_id": "nightly-backup",
    "run_id": "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
    "occurred_at": "2026-11-20T03:00:05.020Z",
    "host": "vm-01",
    "exit_code": 2,
    "duration_ms": 4608,
    "message": "command exited with code 2"
  }'
```

| Field | Event | Meaning |
|-------|-------|---------|
| `type` | both | `start` or `finish` |
| `job_id` | both | Job ID from `config/jobs.yaml` |
| `run_id` | both | UUID of the run, the same in both events |
| `occurred_at` | both | Clock of the job's machine, for display only |
| `host` | both, optional | Name of the job's machine |
| `exit_code` | finish | `0`–`255`; `128 + N` after signal `N` |
| `duration_ms` | finish | Run time measured by the sender |
| `message` | both, optional | Up to 1024 characters |
| `resources` | finish, optional | CPU time and memory, Linux only |

`201` means stored and `200` with `"duplicate": true` means already stored. A
finish without a start is accepted.

## Read the state

Read endpoints need no token.

```sh
curl -s http://localhost:8080/api/v1/jobs
curl -s 'http://localhost:8080/api/v1/jobs/nightly-backup/runs?status=failed&order=oldest'
```

The run history takes `status`, `late`, `order`, `limit` and `cursor`. Send the
same filters and order with the cursor.

Errors use `application/problem+json` with a stable `code`.

## Change the contract

1. Edit `api/openapi.yaml`.
2. Run `make api-lint` and `make generate-api`.
3. In `web/`, regenerate the panel types:

   ```sh
   bunx openapi-typescript@7.13.0 ../api/openapi.yaml -o src/lib/api-types.ts
   ```

CI fails when generated files do not match, and a test compares every route and
answer of the server with the contract.
