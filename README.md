# clusterctl

**clusterctl** is the ClusterControl lifecycle management CLI. It manages clusters, projects, packages, deployments, and secrets against the [ClusterControl](https://clustercontrol.co) API.

## Installation

### Homebrew

```bash
brew install dotdevlabs/tap/clusterctl
```

### go install

```bash
go install github.com/dotdevlabs/clusterctl@latest
```

### Install script

Downloads the latest release binary, verifies the checksum, and installs to `/usr/local/bin`:

```bash
curl -sSfL https://raw.githubusercontent.com/dotdevlabs/clusterctl/main/scripts/install.sh | sh
```

To pin a specific version or change the install directory:

```bash
VERSION=v0.1.0 INSTALL_DIR=~/.local/bin \
  curl -sSfL https://raw.githubusercontent.com/dotdevlabs/clusterctl/main/scripts/install.sh | sh
```

Supports Linux and macOS (amd64/arm64). Windows users should use `go install` or download the `.zip` from the [releases page](https://github.com/dotdevlabs/clusterctl/releases).

### Download a release

Pre-built binaries for Linux, macOS (Intel + Apple Silicon), and Windows are available on the [releases page](https://github.com/dotdevlabs/clusterctl/releases).

## Authentication

```bash
# Store a named context with a bearer token
clusterctl auth login --name prod --url https://api.clustercontrol.co --token <token>

# Or set token directly via environment variable (uses the default server, https://clustercontrol.co)
export CLUSTERCTL_TOKEN=<your-token>
```

The built-in server address is `https://clustercontrol.co`. To override it without a stored context (for example a local or staging instance), set `CLUSTERCTL_BASE_URL`:

```bash
export CLUSTERCTL_BASE_URL=https://staging.example.com
```

Named contexts are stored in `~/.config/atmt/clusterctl.yaml`. Switch between them with:

```bash
clusterctl context list
clusterctl context select <name>
```

The active context can be overridden per-command with `--context <name>` or `CLUSTERCTL_CONTEXT`.

## Global flags

| Flag | Description |
|------|-------------|
| `--json` | Output raw JSON envelope (`{data, pagination}`) |
| `--format` | Go template for custom output |
| `--context` | Named context to use |
| `--dry-run` | Print the request body without making API calls |
| `--verbose` | Verbose HTTP logging |

## Commands

> **Pagination**: All `list` subcommands automatically follow the server's `links.next` pagination links and return the complete result set across all pages. There is no need to pass page parameters manually.

### status

Check the running API server's deploy info (unauthenticated).

```bash
clusterctl status
```

### auth

```bash
clusterctl auth login --name <ctx> --url <base-url> --token <token>  # store a named context
clusterctl auth whoami                                                # print authenticated identity (table: ORGANIZATION, OWNER, TOKEN)
clusterctl auth whoami --json                                         # machine-stable JSON envelope
```

### registrations

Register a new organization and receive an API bearer token (unauthenticated).

```bash
clusterctl registrations create --owner-email <email> --label <token-name>
```

### clusters

```bash
clusterctl clusters list
clusterctl clusters get <id>
clusterctl clusters create --cluster-type <virtual|imported> [--name <name>] \
  [--parent-cluster-id <id>] [--kubeconfig <yaml>] [--gitops-repo-url <url>] \
  [--k8s-base-hostname <hostname>] [--kubeconfig-export-namespace <ns>] \
  [--cluster-issuer-name <name>] [--ingress-class-name <name>] \
  [--cluster-blueprint-id <id>]                  # blueprint: virtual clusters only
clusterctl clusters update <id> [--k8s-base-hostname <hostname>] \
  [--kubeconfig-export-namespace <ns>] [--cluster-issuer-name <name>] \
  [--ingress-class-name <name>] [--gitops-repo-url <url>] [--kubeconfig <yaml>]
clusterctl clusters delete <id>
clusterctl clusters health-check <id>
clusterctl clusters flux-bootstrap <id>          # trigger Flux bootstrap (POST)
clusterctl clusters flux-bootstrap-status <id>   # read Flux bootstrap status (GET)
clusterctl clusters provisioning <id>            # read provisioning status for a virtual cluster
clusterctl clusters retry-provisioning <id>      # retry provisioning for a failed virtual cluster (POST)
clusterctl clusters expose <id>                  # expose a virtual cluster via host ingress
```

> **Note:** `clusters update` accepts only infrastructure-level fields. Cluster name and type cannot be changed after creation.

### cluster-blueprints

Alias: `blueprints`. `clusters get` and `clusters list --json` show `cluster_blueprint_id`.

```bash
clusterctl cluster-blueprints list
clusterctl cluster-blueprints get <id>
clusterctl cluster-blueprints create --name <name> --blueprint-type <managed|virtual> \
  [--description <text>] [--region <region>] [--node-pools <json-array|@file>] \
  [--addons <json-array|@file>] [--flux-controller-cpu-request <100m>] \
  [--default-for-virtual-clusters] [--vcluster-default-values <json-object|@file>]
clusterctl cluster-blueprints update <id> [same options] [--clear-vcluster-default-values]
```

On `update`, options that are not given are not sent, so the stored values stay unchanged.
`--default-for-virtual-clusters=false` unmarks the default; `--clear-vcluster-default-values` sends `{}`.
Invalid JSON, or JSON of the wrong top-level type, is rejected before any request is sent.

Create a virtual blueprint with default vCluster values and mark it as the organization default,
then create a cluster from it:

```bash
clusterctl cluster-blueprints create --name default-virtual --blueprint-type virtual \
  --default-for-virtual-clusters \
  --vcluster-default-values '{"controlPlane":{"backingStore":{"etcd":{"deploy":{"enabled":true}}}}}'
clusterctl clusters create --cluster-type virtual --name my-vcluster \
  --parent-cluster-id <parent-id> --cluster-blueprint-id <blueprint-id>
```

### projects

```bash
clusterctl projects list
clusterctl projects get <id>
clusterctl projects create --name <name> [--v-cluster-id <id>] [--github-pat-id <id>]
clusterctl projects update <id> [--name <name>] [--v-cluster-id <id>] [--github-pat-id <id>]
clusterctl projects delete <id>
```

### packages

```bash
clusterctl packages list
clusterctl packages get <id>
clusterctl packages create --name <name> [--description <desc>] [--source-type <git|oci|helm>] \
  [--source-url <url>] [--source-branch <branch>] [--source-path <path>] \
  [--source-chart <chart>] [--source-tag-pattern <pattern>] \
  [--tags <comma-list-or-json-array>] \
  [--render-mode <slug>] [--clear-render-mode]
clusterctl packages update <id> [--name <name>] [--description <desc>] \
  [--source-type <type>] [--source-url <url>] [--source-branch <branch>] \
  [--source-path <path>] [--source-chart <chart>] [--source-tag-pattern <pattern>] \
  [--tags <comma-list-or-json-array>] \
  [--render-mode <slug>] [--clear-render-mode]
clusterctl packages delete <id>
```

**`packages create` / `packages update`** — Use `--render-mode <slug>` to select an existing deployment template (use `clusterctl templates list` to find available slugs). Use `--clear-render-mode` to explicitly reset a package to source-native rendering (sends `null`). The two flags are mutually exclusive. Omitting both flags leaves any existing render mode unchanged on update, or sets source-native on create.

#### packages releases

```bash
clusterctl packages releases list <package_id>
clusterctl packages releases get <package_id> <release_id>
```

### templates

Manage deployment templates available to your organization.

```bash
clusterctl templates list
clusterctl templates get <id>
clusterctl templates create --slug <slug> --name <name> \
  [--description <desc>] [--inputs <json-or-@file>] [--manifest-files <json-or-@file>]
clusterctl templates update <id> \
  [--description <desc>] [--clear-description] \
  [--inputs <json-or-@file>] [--manifest-files <json-or-@file>]
```

The `list` and `get` responses include `inputs` (typed input definitions) and `manifest_files` (filename → YAML content map) in machine-readable output.

**`templates create`** — Creates a new deployment template. `--slug` and `--name` are required. `--inputs` accepts a JSON array or a `@file` path; `--manifest-files` accepts a JSON object mapping filenames to YAML content strings or a `@file` path. Invalid JSON is rejected before any network call. Use `--dry-run` to inspect the request body without sending it.

**`templates update`** — Updates an existing template by ID. Only supplied flags are sent; unset fields are omitted and do not overwrite existing values. Use `--clear-description` to explicitly null out the description. A successful update prints re-render metadata (`rerendered_deployments`, `rerender_errors`); any re-render errors are shown as warnings in table mode.

**File-based input** — Both `--inputs` and `--manifest-files` on `create` and `update` accept a `@`-prefixed path to a JSON file (e.g. `--inputs @inputs.json`). This avoids shell-escaping issues with multiline YAML content inside manifest files.

### package-update-policies

Package update policies control automatic package updates for an organization, a project or a deployment.

```bash
clusterctl package-update-policies list
clusterctl package-update-policies create --updatable-type <Organization|Project|Deployment> --updatable-id <id> \
  [--enabled[=false]] [--scope <patch|minor|major>] [--allow-prerelease[=false]] \
  [--min-release-age-hours <n>] [--check-cadence-hours <n>] \
  [--maintenance-window-start <HH:MM>] [--maintenance-window-end <HH:MM>] \
  [--maintenance-window-days <day,day>] [--health-timeout-minutes <n>] \
  [--auto-rollback[=false]] [--security-auto-remediate[=false]] [--max-auto-update-attempts <n>]
clusterctl package-update-policies get <id>
clusterctl package-update-policies update <id> [any of the options above]
clusterctl package-update-policies delete <id>
```

Each option is the kebab-case name of an attribute of the API contract and is sent with that name and type. `update` sends only the options you give and needs at least one. `--updatable-type` and `--scope` accept only the values listed; any other value is rejected before a request is sent. An empty `--maintenance-window-start` or `--maintenance-window-end` clears that value. `list`, `get`, `create` and `update` show every attribute, in table and `--json` output (an attribute the API does not return is `null`).

### deployments

```bash
clusterctl deployments list
clusterctl deployments get <id>    # response includes is_auto_blocked and is_pinned fields
clusterctl deployments create --project-id <id> --name <name> --namespace <namespace> \
  --package-name <name> --package-version <ver> [--cluster-id <id>] \
  [--values-override <yaml>] [--environment-preset <name>] [--is-ai] \
  [--scaling-mode <fixed|hpa>] [--scaling-profile <name>] \
  [--min-replicas <n>] [--max-replicas <n>] [--desired-replicas <n>] \
  [--cpu-target-utilization <pct>] [--memory-target-utilization <pct>] \
  [--cpu-request <qty>] [--cpu-limit <qty>] \
  [--memory-request <qty>] [--memory-limit <qty>] \
  [--placement-policy <name>] \
  [--canary-enabled] [--canary-step-weight <pct>] [--canary-interval <dur>] \
  [--canary-max-weight <pct>] [--canary-success-threshold <0-1>] \
  [--canary-error-threshold <0-1>] [--canary-latency-p99-ms <ms>] \
  [--node-selector <json>] [--tolerations <json>] \
  [--template-extra-resources <json>] [--template-values <json>]
clusterctl deployments update <id> [--project-id <id>] [--cluster-id <id>] [--name <name>] \
  [--namespace <namespace>] [--package-name <name>] [--package-version <ver>] \
  [--values-override <yaml>] [--environment-preset <name>] [--is-ai] \
  [--scaling-mode <fixed|hpa>] [--scaling-profile <name>] \
  [--min-replicas <n>] [--max-replicas <n>] [--desired-replicas <n>] \
  [--cpu-target-utilization <pct>] [--memory-target-utilization <pct>] \
  [--cpu-request <qty>] [--cpu-limit <qty>] \
  [--memory-request <qty>] [--memory-limit <qty>] \
  [--placement-policy <name>] \
  [--canary-enabled] [--canary-step-weight <pct>] [--canary-interval <dur>] \
  [--canary-max-weight <pct>] [--canary-success-threshold <0-1>] \
  [--canary-error-threshold <0-1>] [--canary-latency-p99-ms <ms>] \
  [--node-selector <json>] [--tolerations <json>] \
  [--template-extra-resources <json>] [--template-values <json>]
clusterctl deployments delete <id>
```

> **Note:** `--package-version` is required for `deployments create`. `--cluster-id` is optional. The `get` response includes `is_auto_blocked` (true when automatic updates are blocked by a package update policy) and `is_pinned`.

**Complex JSON flags** accept inline JSON strings:

| Flag | Type | Example |
|------|------|---------|
| `--node-selector` | JSON object | `'{"kubernetes.io/os":"linux"}'` |
| `--tolerations` | JSON array | `'[{"key":"dedicated","operator":"Equal","value":"gpu","effect":"NoSchedule"}]'` |
| `--template-extra-resources` | JSON object (filename → YAML string) | `'{"extra.yaml":"apiVersion: v1\nkind: ConfigMap\n..."}'` |
| `--template-values` | JSON object (arbitrary key-value inputs) | `'{"image_repository":"ghcr.io/foo/bar","port":8080}'` |

#### deployments update-runs

```bash
clusterctl deployments update-runs list <deployment_id>
clusterctl deployments update-runs get <deployment_id> <run_id>
```

#### deployments pin / unpin

Pin a deployment to its current package version (blocks automatic updates):

```bash
clusterctl deployments pin <deployment_id>
clusterctl deployments unpin <deployment_id>
```

#### deployments package-update

```bash
clusterctl deployments package-update get <deployment_id>    # preview: effective policy and its source, pin state, current and next eligible version
clusterctl deployments package-update apply <deployment_id>  # apply a pending package update
```

#### deployments rollout

Trigger a manual rollout for a deployment:

```bash
clusterctl deployments rollout <deployment_id>
```

#### deployments revisions

List the recorded image revisions and their health for a deployment:

```bash
clusterctl deployments revisions <deployment_id>
```

#### deployments rollback

Roll back a deployment to a previous healthy revision. Without `--revision`, the API selects the most recent healthy revision. A successful rollback places a hold on image automation (Flux) until the hold is released.

```bash
clusterctl deployments rollback <deployment_id>
clusterctl deployments rollback <deployment_id> --revision <revision_id>
clusterctl deployments rollback <deployment_id> --reason "latency spike"
```

| Flag | Description |
|------|-------------|
| `--revision` | ID of a specific revision to target (default: previous healthy) |
| `--reason` | Human-readable reason for the rollback |

#### deployments rollback release

Release the image-automation hold placed by a rollback, resuming Flux automation:

```bash
clusterctl deployments rollback release <deployment_id>
```

### secrets

Secrets are scoped to a project. All secrets subcommands require `--project-id`.

```bash
clusterctl secrets list --project-id <id>
clusterctl secrets create --project-id <id> --secret-name <k8s-secret-name> --key <key> [--value <value>]
clusterctl secrets update <id> --project-id <id> [--secret-name <k8s-secret-name>] [--key <key>] [--value <value>]
clusterctl secrets delete --project-id <id> <secret-id>
clusterctl secrets materialize --project-id <id>
```

A ClusterControl project secret maps to a Kubernetes Secret entry: `--secret-name` is the target Kubernetes Secret name and `--key` is the key within its data map. Multiple entries with the same `--secret-name` and different `--key` values are grouped into a single Kubernetes Secret on `materialize`.

`secrets update` changes an existing secret entry in place. At least one of `--secret-name`, `--key`, or `--value` is required; only supplied flags are sent and only those attributes are changed. The secret value is never printed in command output.

```bash
# Add two keys to the same Kubernetes Secret
clusterctl secrets create --project-id <id> --secret-name app-secrets --key DATABASE_URL --value <url>
clusterctl secrets create --project-id <id> --secret-name app-secrets --key SECRET_KEY_BASE --value <key>

# Add a separate secret
clusterctl secrets create --project-id <id> --secret-name cloudflared-token --key TUNNEL_TOKEN --value <token>
```

### ai

```bash
# Print the full AI reference and common workflows
clusterctl ai

# Emit the machine-readable reference (commands, flags with required marked, workflows) as JSON
clusterctl ai --json
```

Each flag in the JSON reference carries `enum` (the allowed values of closed-set flags such as `--cluster-type`, `--source-type`, `--scaling-mode`) and, for flags whose value is JSON (e.g. `--node-selector`, `--tolerations`, `--inputs`), a JSON Schema in `schema`.

Common workflows included:
- **Verify identity and service status** — auth whoami, status
- **Provision a vCluster** — auth, create virtual cluster, check provisioning, health-check
- **Create a package then a deployment** — register a Helm chart, browse releases, deploy
- **Manage project secrets** — create, update, and materialize project secrets to target clusters
- **Check deployment auto-block status and remove a pin** — get deployment (is_auto_blocked/is_pinned), unpin
- **Review and manage package update policies** — list, create, get, update policies
- **Trigger a deployment rollout and inspect update runs** — package-update apply, update-runs list/get, rollout
- **Roll back a deployment and release the hold** — deployments revisions, rollback, rollback release
- **Browse available deployment templates** — templates list/get
- **Create and update a deployment template** — templates create (with inputs/manifest-files), templates update (partial update, re-render metadata)

### version

```bash
clusterctl version
clusterctl version --json   # machine-stable JSON output
```

## Examples

```bash
# List all clusters as JSON
clusterctl clusters list --json

# Create a virtual cluster nested under a parent
clusterctl clusters create \
  --name my-vcluster \
  --cluster-type virtual \
  --parent-cluster-id 9f8e7d6c-...

# Deploy a package to a cluster (--package-version is required)
clusterctl deployments create \
  --project-id abc123 \
  --cluster-id def456 \
  --name my-deployment \
  --namespace default \
  --package-name promtail \
  --package-version 1.2.0

# Deploy with HPA scaling, resource limits, and extra template resources
clusterctl deployments create \
  --project-id abc123 \
  --cluster-id def456 \
  --name my-app \
  --namespace production \
  --package-name my-app \
  --package-version 2.0.0 \
  --scaling-mode hpa \
  --min-replicas 2 \
  --max-replicas 10 \
  --cpu-request 250m \
  --cpu-limit 500m \
  --memory-request 256Mi \
  --memory-limit 512Mi \
  --node-selector '{"kubernetes.io/os":"linux"}' \
  --template-extra-resources '{"extra-config.yaml":"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: extra\n"}'

# Materialize secrets in a project
clusterctl secrets materialize --project-id abc123

# Dry-run a create to inspect the request body
clusterctl clusters create --name test --cluster-type imported --dry-run
```

## Development

### Prerequisites

- Go 1.21+
- [golangci-lint](https://golangci-lint.run/usage/install/)

### Build

```bash
go build ./...
```

### Test

```bash
go test ./... -race
```

### CI

```bash
bin/ci
```

Runs: `gofmt` · `go vet` · `golangci-lint` · `go test -race` (≥70% coverage gate, includes API spec conformance) · `go build` · API spec drift check

The test suite includes two complementary API spec conformance checks in `cmd/conformance/`:

- **Forward conformance** (`TestOperationCoverage`): every operation published in `docs/api_spec.yaml` must map to a CLI command. Adding a new spec operation without implementing its command fails CI.
- **Reverse conformance** (`TestSecretsDeleteConformance` and similar per-resource tests): no CLI command may call an API operation that the spec does not publish. For example, the ClusterControl API publishes no `GET /projects/{project_id}/secrets/{id}` endpoint; `secrets delete` must send only `DELETE` and must not call a `GET` first.

The drift check compares `docs/api_spec.yaml` (the vendored ClusterControl API spec) against the upstream published spec. It requires a `GITHUB_TOKEN` or `gh` CLI session with read access to `dotdevlabs/clustercontrol`. When cross-repo access is unavailable (e.g. the default `GITHUB_TOKEN` in Actions for a fork), the check skips with a warning rather than failing CI. To enable enforcement, add a fine-grained PAT with `contents: read` on `dotdevlabs/clustercontrol` as a `CLUSTERCONTROL_READ_TOKEN` org secret. To update the vendored spec locally:

```bash
bash scripts/update-api-spec.sh
```

## Release

Releases are handled automatically via [goreleaser](https://goreleaser.com/) on git tags. Static binaries are produced for Linux, macOS (amd64/arm64), and Windows. A Homebrew formula is published to `dotdevlabs/homebrew-tap`.

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Per-cluster vCluster Helm values

Use `clusterctl clusters create --cluster-type virtual --vcluster-values '{"sync":{"toHost":{"networkPolicies":{"enabled":true}}}}'`
to enable NetworkPolicy sync. `clusterctl clusters update <id> --vcluster-values '{"sync":{"toHost":{"networkPolicies":{"enabled":true}}}}'`
updates the same values. The option accepts a JSON object, or `--vcluster-values null`
to clear it. Omitting the option preserves existing values. `clusters get <id>` and
`clusters list --json` show `vcluster_values`.

## License

MIT
