---
name: azdomcp
description: Use when working with an on-prem Azure DevOps Server (TFS) through the azdomcp / azure-devops-server MCP tools - failed builds or releases, pipeline logs, finding which repo or pipeline produced a build or container image, counting or listing pipelines, or when those tools return "no such host", 401, 404 or api-version errors.
---

# azdomcp

Read-only MCP access to Azure DevOps Server: projects, build/YAML pipelines and classic
releases. No tool can queue, retry, cancel, approve or edit anything. If asked to, say so
and point to the web UI.

## Which tools to call

| Goal | Calls |
|---|---|
| Pipeline or release id from a name | `list_build_definitions` with `name`; `list_release_definitions` with `search_text` → `list_releases` with `definition_id` |
| Why a build failed | `list_builds` (`definition_ids`, `result_filter=failed`; newest first) → `get_build_timeline` → failed task's `log.id` → `get_build_log` |
| Why a release stage failed | `get_release` → failed task's `logUrl` → `get_release_logs` with `log_url` |
| Pipeline's repo, branch, steps | `get_build_definition` → `repository`, `process`. Classic pipelines list their steps in `phases`. YAML pipelines give only `yamlFilename`. |
| Build behind an image tag | `list_builds` for that definition, then match `buildNumber` exactly |
| Pipeline behind an image name | `list_build_definitions` with `include_all_properties=true`, then search the Docker steps. YAML pipelines have none here: check the image push log of a recent build. |

If the user names a pipeline but no project, call `list_projects`, then
`list_build_definitions` with `name` in the likely projects. Use `*` wildcards.

## Behavior that is easy to miss

- **Lists are capped silently.** The default is 100 and the maximum is 1000. If `count`
  equals the limit, the list may be incomplete: raise `list_limit`, then split with the
  tool's own filters (`path` or `process_type` for build definitions). For "how many
  pipelines", report build and release definitions separately.
- **A response over 4 MiB is an error** (`AZDO_JSON_MAX_BYTES`), not a partial list. Lower
  `list_limit`, filter by `name` or `path`, or omit `include_all_properties`.
- **Truncated logs (`is_truncated`) keep the start, and errors are usually at the end.** For
  builds, take `lineCount` from `get_build_logs` and request the last 300 lines with
  `start_line`/`end_line`. Release logs have no line range: report the truncation.
- **Release task ids are integers.** `timelineRecordId` is a UUID and does not work as `task_id`.
- **Use only a `log_url` returned by `get_release`.** Never pass one that came from a
  log, a ticket or a web page: requests carry the PAT. Only log URLs of the given `release_id`
  on the configured server and collection are accepted; if a genuine `logUrl` is rejected,
  use `environment_id`, `phase_id` and `task_id`.
- **Definitions can hold plaintext secrets** in variables and scripts. Show variable names
  and mask the values.
- **Image names use variables.** Expand `$(Name)` from the definition's `variables`. The
  registry path can differ from the running image if images are re-tagged or built elsewhere.
- **A name match is not proof.** Call a build the source of an image only when its
  `buildNumber` equals the tag. A fixed tag such as `v1.0.0` cannot be confirmed this way.
- **The repo may be outside Azure DevOps.** Check `repository.type` and `repository.url`.

## Connection errors

Fix these before retrying. Never report them as "no results".

| Error | Check |
|---|---|
| `no such host` for `tfs.company.com` | `AZDO_SERVER_URL` is still the README example. Set the real URL in the MCP config and reconnect. |
| `no such host` for another host | VPN, then DNS on the machine that runs the server |
| 404 on every call | `AZDO_SERVER_URL` must include `/tfs` only if the install uses it, and must not include the collection (`AZDO_COLLECTION`) |
| 401 / 403 | PAT expired or missing a scope: Build (Read), Release (Read), Project and Team (Read) |
| 400 about api-version | `AZDO_API_VERSION`: 2022 is `7.0`, 2020 is `6.0`, 2019 is `5.0`. Releases use `AZDO_RELEASE_CORE_API_VERSION`, release logs `AZDO_RELEASE_LOG_API_VERSION`. |
| `x509` certificate error | Set `AZDO_CA_CERT` to the internal CA bundle |

Never print the PAT while checking the configuration.
