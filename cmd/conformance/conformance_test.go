package conformance_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/spf13/cobra"

	"github.com/dotdevlabs/ctlkit/pkg/ctxutil"
	"github.com/dotdevlabs/ctlkit/pkg/httpclient"
	"github.com/dotdevlabs/ctlkit/pkg/output"

	"github.com/dotdevlabs/clusterctl/cmd/auth"
	"github.com/dotdevlabs/clusterctl/cmd/clusterblueprints"
	"github.com/dotdevlabs/clusterctl/cmd/clusters"
	"github.com/dotdevlabs/clusterctl/cmd/deployments"
	"github.com/dotdevlabs/clusterctl/cmd/packages"
	"github.com/dotdevlabs/clusterctl/cmd/packageupdatepolicies"
	"github.com/dotdevlabs/clusterctl/cmd/projects"
	"github.com/dotdevlabs/clusterctl/cmd/registrations"
	"github.com/dotdevlabs/clusterctl/cmd/secrets"
	"github.com/dotdevlabs/clusterctl/cmd/status"
	"github.com/dotdevlabs/clusterctl/cmd/templates"
	"github.com/dotdevlabs/clusterctl/internal/jsonapi"
)

func buildRoot() *cobra.Command {
	root := &cobra.Command{Use: "clusterctl"}
	root.AddCommand(
		auth.NewCommand(),
		clusters.NewCommand(),
		deployments.NewCommand(),
		packages.NewCommand(),
		packageupdatepolicies.NewCommand(),
		projects.NewCommand(),
		registrations.NewCommand(),
		secrets.NewCommand(),
		status.NewCommand(),
		templates.NewCommand(),
		clusterblueprints.NewCommand(),
	)
	return root
}

// opCommandMap maps each spec operationId to its cobra command path in the root.
var opCommandMap = map[string][]string{
	"getStatus":                      {"status"},
	"getAuth":                        {"auth", "whoami"},
	"createRegistration":             {"registrations", "create"},
	"listClusters":                   {"clusters", "list"},
	"createCluster":                  {"clusters", "create"},
	"getCluster":                     {"clusters", "get"},
	"updateCluster":                  {"clusters", "update"},
	"deleteCluster":                  {"clusters", "delete"},
	"createClusterHealthCheck":       {"clusters", "health-check"},
	"getClusterProvisioning":         {"clusters", "provisioning"},
	"createClusterProvisioning":      {"clusters", "retry-provisioning"},
	"getClusterFluxBootstrap":        {"clusters", "flux-bootstrap-status"},
	"createClusterFluxBootstrap":     {"clusters", "flux-bootstrap"},
	"createClusterExposure":          {"clusters", "expose"},
	"listProjects":                   {"projects", "list"},
	"createProject":                  {"projects", "create"},
	"getProject":                     {"projects", "get"},
	"updateProject":                  {"projects", "update"},
	"deleteProject":                  {"projects", "delete"},
	"listProjectSecrets":             {"secrets", "list"},
	"createProjectSecret":            {"secrets", "create"},
	"deleteProjectSecret":            {"secrets", "delete"},
	"updateProjectSecret":            {"secrets", "update"},
	"createSecretMaterialization":    {"secrets", "materialize"},
	"listPackages":                   {"packages", "list"},
	"createPackage":                  {"packages", "create"},
	"getPackage":                     {"packages", "get"},
	"updatePackage":                  {"packages", "update"},
	"deletePackage":                  {"packages", "delete"},
	"listPackageReleases":            {"packages", "releases", "list"},
	"getPackageRelease":              {"packages", "releases", "get"},
	"listPackageUpdatePolicies":      {"package-update-policies", "list"},
	"createPackageUpdatePolicy":      {"package-update-policies", "create"},
	"getPackageUpdatePolicy":         {"package-update-policies", "get"},
	"updatePackageUpdatePolicy":      {"package-update-policies", "update"},
	"deletePackageUpdatePolicy":      {"package-update-policies", "delete"},
	"listDeployments":                {"deployments", "list"},
	"createDeployment":               {"deployments", "create"},
	"getDeployment":                  {"deployments", "get"},
	"updateDeployment":               {"deployments", "update"},
	"deleteDeployment":               {"deployments", "delete"},
	"listDeploymentUpdateRuns":       {"deployments", "update-runs", "list"},
	"getDeploymentUpdateRun":         {"deployments", "update-runs", "get"},
	"pinDeployment":                  {"deployments", "pin"},
	"unpinDeployment":                {"deployments", "unpin"},
	"previewDeploymentPackageUpdate": {"deployments", "package-update", "get"},
	"triggerDeploymentPackageUpdate": {"deployments", "package-update", "apply"},
	"rolloutDeployment":              {"deployments", "rollout"},
	"listDeploymentImageRevisions":   {"deployments", "revisions"},
	"rollbackDeployment":             {"deployments", "rollback"},
	"releaseDeploymentImageHold":     {"deployments", "rollback", "release"},
	"listTemplates":                  {"templates", "list"},
	"getTemplate":                    {"templates", "get"},
	"createTemplate":                 {"templates", "create"},
	"updateTemplate":                 {"templates", "update"},
	"listClusterBlueprints":          {"cluster-blueprints", "list"},
	"getClusterBlueprint":            {"cluster-blueprints", "get"},
	"createClusterBlueprint":         {"cluster-blueprints", "create"},
	"updateClusterBlueprint":         {"cluster-blueprints", "update"},
}

// connectorOps are intentionally excluded from CLI coverage (in-cluster connector, not operators).
var connectorOps = map[string]bool{
	"connectorHeartbeatLegacy": true,
	"connectorHeartbeat":       true,
	"connectorInventory":       true,
	"connectorFluxEvents":      true,
	"connectorFlaggerEvents":   true,
}

func TestOperationCoverage(t *testing.T) {
	_, filename, _, _ := runtime.Caller(0)
	specPath := filepath.Join(filepath.Dir(filename), "..", "..", "docs", "api_spec.yaml")

	data, err := os.ReadFile(specPath) //nolint:gosec
	if err != nil {
		t.Fatalf("reading api_spec.yaml: %v", err)
	}

	var spec map[string]any
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatalf("parsing api_spec.yaml: %v", err)
	}

	paths, ok := spec["paths"].(map[string]any)
	if !ok {
		t.Fatal("spec.paths is not a map")
	}

	root := buildRoot()

	for _, pathItem := range paths {
		item, ok := pathItem.(map[string]any)
		if !ok {
			continue
		}
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			op, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			opID, ok := op["operationId"].(string)
			if !ok {
				continue
			}

			if connectorOps[opID] {
				t.Logf("skipping connector op: %s", opID)
				continue
			}

			cmdPath, ok := opCommandMap[opID]
			if !ok {
				t.Errorf("operationId %q is in the spec but not in opCommandMap — add it to the map and implement the command", opID)
				continue
			}

			t.Logf("checking %s -> %v", opID, cmdPath)

			found, _, err := root.Find(cmdPath)
			if err != nil || found == nil || found == root {
				t.Errorf("operationId %q maps to command path %v but that command was not found in the cobra tree", opID, cmdPath)
			}
		}
	}
}

// TestConnectorOpsExclusionIsExplicit verifies that connectorOps is non-empty so the
// test cannot pass by accident if the exclusion list is accidentally emptied.
func TestConnectorOpsExclusionIsExplicit(t *testing.T) {
	if len(connectorOps) == 0 {
		t.Fatal("connectorOps must be non-empty — connector endpoints are intentionally excluded")
	}
}

func extractAttrs(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data to be object, got %T", body["data"])
	}
	attrs, ok := data["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data.attributes to be object, got %T", data["attributes"])
	}
	return attrs
}

func TestClusterValuesContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/api_spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	object := func(parent map[string]any, key string) map[string]any {
		t.Helper()
		value, ok := parent[key].(map[string]any)
		if !ok {
			t.Fatalf("%s must be an object, got %T", key, parent[key])
		}
		return value
	}
	schemas := object(object(spec, "components"), "schemas")
	for _, name := range []string{"ClusterAttributes", "ClusterCreateRequest", "ClusterUpdateRequest"} {
		schema := object(schemas, name)
		if name != "ClusterAttributes" {
			schema = object(object(object(object(schema, "properties"), "data"), "properties"), "attributes")
		}
		field := object(object(schema, "properties"), "vcluster_values")
		if field["type"] != "object" || field["nullable"] != true || field["additionalProperties"] != true {
			t.Fatalf("%s: %v", name, field)
		}
		if required, ok := schema["required"].([]any); ok {
			for _, key := range required {
				if key == "vcluster_values" {
					t.Fatalf("%s requires values", name)
				}
			}
		}
	}
	for _, operation := range []string{"create", "update", "get", "list"} {
		t.Run(operation, func(t *testing.T) {
			resource := `{"type":"clusters","id":"c1","attributes":{"vcluster_values":{"arbitrary":{"nested":[false,null]}}}}`
			response := `{"data":` + resource + `}`
			if operation == "list" {
				response = `{"data":[` + resource + `]}`
			}
			mt := &conformanceMockTransport{responses: []conformanceMockResponse{{200, response}, {200, response}}}
			var out, errOut strings.Builder
			client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
			ctx := ctxutil.WithClient(context.Background(), client)
			ctx = ctxutil.WithRenderer(ctx, output.New(true, "", &out, &errOut))
			ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: true})
			cmd, _, err := buildRoot().Find([]string{"clusters", operation})
			if err != nil {
				t.Fatal(err)
			}
			cmd.SetContext(ctx)
			if operation == "create" || operation == "update" {
				if err := cmd.ParseFlags([]string{"--vcluster-values", `{"arbitrary":{"nested":[false,null]}}`}); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmd.RunE(cmd, []string{"c1"}); err != nil {
				t.Fatal(err)
			}
			if operation == "create" || operation == "update" {
				var body map[string]any
				if err := json.NewDecoder(mt.calls[len(mt.calls)-1].Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if _, ok := extractAttrs(t, body)["vcluster_values"].(map[string]any); !ok {
					t.Fatal("request values not object")
				}
			}
			if !strings.Contains(out.String(), `"vcluster_values": {`) || !strings.Contains(out.String(), `"arbitrary"`) {
				t.Fatalf("response missing object: %s", out.String())
			}
		})
	}
}

// conformanceMockTransport is a minimal RoundTripper for conformance assertions.
type conformanceMockTransport struct {
	responses []conformanceMockResponse
	calls     []*http.Request
}

type conformanceMockResponse struct {
	status int
	body   string
}

func (m *conformanceMockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	m.calls = append(m.calls, r)
	if len(m.responses) == 0 {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
	}
	resp := m.responses[0]
	m.responses = m.responses[1:]
	return &http.Response{StatusCode: resp.status, Body: io.NopCloser(strings.NewReader(resp.body)), Header: make(http.Header)}, nil
}

// TestPackageRenderModeConformance pins the HTTP wire format for render_mode on package create.
func TestPackageRenderModeConformance(t *testing.T) {
	packageResp := `{"data":{"type":"packages","id":"pkg1","attributes":{"name":"mypkg","source_type":"helm"}}}`

	t.Run("set render_mode slug", func(t *testing.T) {
		mt := &conformanceMockTransport{responses: []conformanceMockResponse{
			{201, packageResp},
		}}
		var out, errOut strings.Builder
		client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
		renderer := output.New(false, "", &out, &errOut)
		ctx := context.Background()
		ctx = ctxutil.WithClient(ctx, client)
		ctx = ctxutil.WithRenderer(ctx, renderer)
		ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{})

		root := buildRoot()
		sub, _, err := root.Find([]string{"packages", "create"})
		if err != nil || sub == nil {
			t.Fatal("could not find 'packages create' command")
		}
		sub.SetContext(ctx)
		if err := sub.ParseFlags([]string{"--name", "mypkg", "--render-mode", "slug"}); err != nil {
			t.Fatal(err)
		}
		if err := sub.RunE(sub, []string{}); err != nil {
			t.Fatalf("packages create: %v", err)
		}
		if len(mt.calls) != 1 {
			t.Fatalf("expected 1 HTTP call, got %d", len(mt.calls))
		}
		raw, err := io.ReadAll(mt.calls[0].Body)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		attrs := extractAttrs(t, body)
		if attrs["render_mode"] != "slug" {
			t.Errorf("expected render_mode=slug, got %v", attrs["render_mode"])
		}
	})

	t.Run("clear render_mode sends null", func(t *testing.T) {
		mt := &conformanceMockTransport{responses: []conformanceMockResponse{
			{201, packageResp},
		}}
		var out, errOut strings.Builder
		client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
		renderer := output.New(false, "", &out, &errOut)
		ctx := context.Background()
		ctx = ctxutil.WithClient(ctx, client)
		ctx = ctxutil.WithRenderer(ctx, renderer)
		ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{})

		root := buildRoot()
		sub, _, err := root.Find([]string{"packages", "create"})
		if err != nil || sub == nil {
			t.Fatal("could not find 'packages create' command")
		}
		sub.SetContext(ctx)
		if err := sub.ParseFlags([]string{"--name", "mypkg", "--clear-render-mode"}); err != nil {
			t.Fatal(err)
		}
		if err := sub.RunE(sub, []string{}); err != nil {
			t.Fatalf("packages create: %v", err)
		}
		if len(mt.calls) != 1 {
			t.Fatalf("expected 1 HTTP call, got %d", len(mt.calls))
		}
		raw, err := io.ReadAll(mt.calls[0].Body)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		attrs := extractAttrs(t, body)
		val, present := attrs["render_mode"]
		if !present {
			t.Error("expected render_mode key present (null), but key was absent")
		}
		if val != nil {
			t.Errorf("expected render_mode=null, got %v", val)
		}
	})

	t.Run("no render_mode flag omits key", func(t *testing.T) {
		mt := &conformanceMockTransport{responses: []conformanceMockResponse{
			{201, packageResp},
		}}
		var out, errOut strings.Builder
		client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
		renderer := output.New(false, "", &out, &errOut)
		ctx := context.Background()
		ctx = ctxutil.WithClient(ctx, client)
		ctx = ctxutil.WithRenderer(ctx, renderer)
		ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{})

		root := buildRoot()
		sub, _, err := root.Find([]string{"packages", "create"})
		if err != nil || sub == nil {
			t.Fatal("could not find 'packages create' command")
		}
		sub.SetContext(ctx)
		if err := sub.ParseFlags([]string{"--name", "mypkg"}); err != nil {
			t.Fatal(err)
		}
		if err := sub.RunE(sub, []string{}); err != nil {
			t.Fatalf("packages create: %v", err)
		}
		if len(mt.calls) != 1 {
			t.Fatalf("expected 1 HTTP call, got %d", len(mt.calls))
		}
		raw, err := io.ReadAll(mt.calls[0].Body)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		attrs := extractAttrs(t, body)
		if _, present := attrs["render_mode"]; present {
			t.Errorf("expected render_mode key absent, but it was present: %v", attrs["render_mode"])
		}
	})
}

// TestSecretsDeleteConformance asserts that "secrets delete" sends exactly one DELETE
// request and never calls the spec-absent GET /secrets/{id} endpoint.
// The ClusterControl API publishes only index, create, and destroy for project secrets;
// any GET call before DELETE would violate the published spec.
func TestSecretsDeleteConformance(t *testing.T) {
	mt := &conformanceMockTransport{responses: []conformanceMockResponse{
		{204, ``},
	}}

	var out, errOut strings.Builder
	client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
	renderer := output.New(false, "", &out, &errOut)
	ctx := context.Background()
	ctx = ctxutil.WithClient(ctx, client)
	ctx = ctxutil.WithRenderer(ctx, renderer)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{})

	root := buildRoot()
	if err := root.PersistentFlags().Set("project-id", "p1"); err != nil {
		// project-id is on the secrets subcommand, not root; set it below
		_ = err
	}

	secretsCmd, _, err := root.Find([]string{"secrets"})
	if err != nil || secretsCmd == nil {
		t.Fatal("could not find 'secrets' command")
	}
	if err := secretsCmd.PersistentFlags().Set("project-id", "p1"); err != nil {
		t.Fatalf("set --project-id: %v", err)
	}

	deleteCmd, _, err := root.Find([]string{"secrets", "delete"})
	if err != nil || deleteCmd == nil {
		t.Fatal("could not find 'secrets delete' command")
	}
	deleteCmd.SetContext(ctx)

	if err := deleteCmd.RunE(deleteCmd, []string{"s1"}); err != nil {
		t.Fatalf("secrets delete: %v", err)
	}

	if len(mt.calls) != 1 {
		t.Errorf("expected exactly 1 HTTP call, got %d — a GET before DELETE would violate the published spec", len(mt.calls))
	}
	if len(mt.calls) > 0 && mt.calls[0].Method != http.MethodDelete {
		t.Errorf("expected DELETE, got %s", mt.calls[0].Method)
	}
	if len(mt.calls) > 0 && !strings.Contains(mt.calls[0].URL.Path, "/secrets/s1") {
		t.Errorf("expected /secrets/s1 in DELETE path, got: %s", mt.calls[0].URL.Path)
	}
}

func TestClusterBlueprintContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/api_spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	object := func(parent map[string]any, key string) map[string]any {
		t.Helper()
		value, ok := parent[key].(map[string]any)
		if !ok {
			t.Fatalf("%s must be an object, got %T", key, parent[key])
		}
		return value
	}
	schemas := object(object(spec, "components"), "schemas")
	attrs := object(object(schemas, "ClusterBlueprintAttributes"), "properties")
	published := []string{"name", "description", "blueprint_type", "region", "node_pools", "addons",
		"flux_controller_cpu_request", "default_for_virtual_clusters", "vcluster_default_values"}
	for _, key := range published {
		if _, ok := attrs[key]; !ok {
			t.Errorf("ClusterBlueprintAttributes missing %s", key)
		}
	}
	for _, name := range []string{"ClusterBlueprintResource", "ClusterBlueprintDocument", "ClusterBlueprintListDocument"} {
		object(schemas, name)
	}
	for _, name := range []string{"ClusterAttributes", "ClusterCreateRequest"} {
		schema := object(schemas, name)
		if name != "ClusterAttributes" {
			schema = object(object(object(object(schema, "properties"), "data"), "properties"), "attributes")
		}
		object(object(schema, "properties"), "cluster_blueprint_id")
	}

	// Round trip through the real commands: every published attribute is sent
	// as given and rendered back.
	resource := `{"type":"cluster_blueprints","id":"b1","attributes":{"name":"n","description":"d","blueprint_type":"virtual","region":"eu","node_pools":[{"a":1}],"addons":["x"],"flux_controller_cpu_request":"100m","default_for_virtual_clusters":true,"vcluster_default_values":{"k":{"v":[1]}}}}`
	flagFor := map[string]string{
		"name": "n", "description": "d", "blueprint-type": "virtual", "region": "eu",
		"node-pools": `[{"a":1}]`, "addons": `["x"]`, "flux-controller-cpu-request": "100m",
		"vcluster-default-values": `{"k":{"v":[1]}}`,
	}
	for _, operation := range []string{"create", "update", "get", "list"} {
		t.Run(operation, func(t *testing.T) {
			response := `{"data":` + resource + `}`
			if operation == "list" {
				response = `{"data":[` + resource + `]}`
			}
			mt := &conformanceMockTransport{responses: []conformanceMockResponse{{200, response}}}
			var out, errOut strings.Builder
			client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
			ctx := ctxutil.WithClient(context.Background(), client)
			ctx = ctxutil.WithRenderer(ctx, output.New(true, "", &out, &errOut))
			ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: true})
			cmd, _, err := buildRoot().Find([]string{"cluster-blueprints", operation})
			if err != nil {
				t.Fatal(err)
			}
			cmd.SetContext(ctx)
			if operation == "create" || operation == "update" {
				var flags []string
				for k, v := range flagFor {
					flags = append(flags, "--"+k, v)
				}
				flags = append(flags, "--default-for-virtual-clusters")
				if err := cmd.ParseFlags(flags); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmd.RunE(cmd, []string{"b1"}); err != nil {
				t.Fatal(err)
			}
			if operation == "create" || operation == "update" {
				var body map[string]any
				if err := json.NewDecoder(mt.calls[0].Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				sent := extractAttrs(t, body)
				for _, key := range published {
					if _, ok := sent[key]; !ok {
						t.Errorf("request missing %s", key)
					}
				}
			}
			for _, key := range append([]string{"id"}, published...) {
				if !strings.Contains(out.String(), `"`+key+`"`) {
					t.Errorf("output missing %s: %s", key, out.String())
				}
			}
		})
	}
}

// contractSchemaProps returns the properties of a contract schema. The
// contract copy lists some schemas under components.responses instead of
// components.schemas, so both places are searched.
func contractSchemaProps(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile("../../docs/api_spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	components, ok := spec["components"].(map[string]any)
	if !ok {
		t.Fatal("components missing")
	}
	for _, group := range []string{"schemas", "responses"} {
		g, _ := components[group].(map[string]any)
		schema, ok := g[name].(map[string]any)
		if !ok {
			continue
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s has no properties", name)
		}
		return props
	}
	t.Fatalf("schema %s not found", name)
	return nil
}

// jsonTypeOf maps a decoded JSON value to its contract (OpenAPI) type.
func jsonTypeOf(v any) string {
	switch x := v.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case float64:
		if x == float64(int64(x)) {
			return "integer"
		}
		return "number"
	case nil:
		return "null"
	}
	return "object"
}

func TestPackageUpdatePolicyContract(t *testing.T) {
	props := contractSchemaProps(t, "PackageUpdatePolicyAttributes")
	published := []string{"updatable_type", "updatable_id", "enabled", "scope", "allow_prerelease",
		"min_release_age_hours", "check_cadence_hours", "maintenance_window_start", "maintenance_window_end",
		"maintenance_window_days", "health_timeout_minutes", "auto_rollback", "security_auto_remediate",
		"max_auto_update_attempts"}
	if len(props) != len(published) {
		t.Errorf("contract has %d attributes, test covers %d", len(props), len(published))
	}
	for _, key := range published {
		if _, ok := props[key]; !ok {
			t.Errorf("PackageUpdatePolicyAttributes missing %s", key)
		}
	}

	resource := `{"type":"package_update_policies","id":"p1","links":{"self":"/api/v1/package_update_policies/p1"},"attributes":{` +
		`"updatable_type":"Deployment","updatable_id":80,"enabled":true,"scope":"minor","allow_prerelease":false,` +
		`"min_release_age_hours":24,"check_cadence_hours":6,"maintenance_window_start":"02:00","maintenance_window_end":"04:00",` +
		`"maintenance_window_days":["mon","tue"],"health_timeout_minutes":15,"auto_rollback":true,` +
		`"security_auto_remediate":false,"max_auto_update_attempts":2}}`
	flags := []string{"--updatable-type", "Deployment", "--updatable-id", "80", "--enabled", "--scope", "minor",
		"--allow-prerelease=false", "--min-release-age-hours", "24", "--check-cadence-hours", "6",
		"--maintenance-window-start", "02:00", "--maintenance-window-end", "04:00",
		"--maintenance-window-days", "mon,tue", "--health-timeout-minutes", "15", "--auto-rollback",
		"--security-auto-remediate=false", "--max-auto-update-attempts", "2"}
	for _, operation := range []string{"create", "update", "get", "list"} {
		t.Run(operation, func(t *testing.T) {
			single := `{"data":` + resource + `}`
			responses := []conformanceMockResponse{{200, single}, {200, single}}
			if operation == "list" {
				responses = []conformanceMockResponse{{200, `{"data":[` + resource + `]}`}}
			}
			mt := &conformanceMockTransport{responses: responses}
			var out, errOut strings.Builder
			client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
			ctx := ctxutil.WithClient(context.Background(), client)
			ctx = ctxutil.WithRenderer(ctx, output.New(true, "", &out, &errOut))
			ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: true})
			cmd, _, err := buildRoot().Find([]string{"package-update-policies", operation})
			if err != nil {
				t.Fatal(err)
			}
			cmd.SetContext(ctx)
			if operation == "create" || operation == "update" {
				if err := cmd.ParseFlags(flags); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmd.RunE(cmd, []string{"p1"}); err != nil {
				t.Fatal(err)
			}
			if operation == "create" || operation == "update" {
				var body map[string]any
				call := mt.calls[len(mt.calls)-1]
				if err := json.NewDecoder(call.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				sent := extractAttrs(t, body)
				for _, key := range published {
					v, ok := sent[key]
					if !ok {
						t.Errorf("request missing %s", key)
						continue
					}
					want, _ := props[key].(map[string]any)["type"].(string)
					if got := jsonTypeOf(v); got != want {
						t.Errorf("%s sent as %s, contract says %s", key, got, want)
					}
				}
			}
			for _, key := range append([]string{"id"}, published...) {
				if !strings.Contains(out.String(), `"`+key+`"`) {
					t.Errorf("output missing %s: %s", key, out.String())
				}
			}
		})
	}
}

func TestPackageUpdatePreviewContract(t *testing.T) {
	props := contractSchemaProps(t, "PackageUpdatePreviewAttributes")
	published := []string{"effective_policy", "policy_source", "is_pinned", "is_auto_blocked", "pin",
		"next_eligible_version", "current_version", "desired_package_version"}
	if len(props) != len(published) {
		t.Errorf("contract has %d attributes, test covers %d", len(props), len(published))
	}
	for _, key := range published {
		if _, ok := props[key]; !ok {
			t.Errorf("PackageUpdatePreviewAttributes missing %s", key)
		}
	}
	pinProps := contractSchemaProps(t, "UpdatePinAttributes")
	for _, key := range []string{"pinned_version", "reason", "pinned_by", "pinned_at"} {
		if _, ok := pinProps[key]; !ok {
			t.Errorf("UpdatePinAttributes missing %s", key)
		}
	}
	resource := `{"data":{"type":"package_update_previews","id":"d1","attributes":{` +
		`"effective_policy":{"scope":"minor"},"policy_source":"project","is_pinned":true,"is_auto_blocked":false,` +
		`"pin":{"pinned_version":"1.2.0","reason":"hold","pinned_by":"ann","pinned_at":"2026-01-02T03:04:05Z"},` +
		`"next_eligible_version":"1.3.0","current_version":"1.2.0","desired_package_version":"1.3.0"}}}`
	for _, jsonMode := range []bool{true, false} {
		mt := &conformanceMockTransport{responses: []conformanceMockResponse{{200, resource}}}
		var out, errOut strings.Builder
		client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
		ctx := ctxutil.WithClient(context.Background(), client)
		ctx = ctxutil.WithRenderer(ctx, output.New(jsonMode, "", &out, &errOut))
		ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: jsonMode})
		cmd, _, err := buildRoot().Find([]string{"deployments", "package-update", "get"})
		if err != nil {
			t.Fatal(err)
		}
		cmd.SetContext(ctx)
		if err := cmd.RunE(cmd, []string{"d1"}); err != nil {
			t.Fatal(err)
		}
		for _, key := range published {
			want := `"` + key + `"`
			if !jsonMode {
				want = strings.ToUpper(key)
			}
			if !strings.Contains(out.String(), want) {
				t.Errorf("json=%v: output missing %s: %s", jsonMode, key, out.String())
			}
		}
	}
}
