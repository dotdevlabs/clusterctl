package clusterblueprints_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dotdevlabs/ctlkit/pkg/ctxutil"
	"github.com/dotdevlabs/ctlkit/pkg/httpclient"
	"github.com/dotdevlabs/ctlkit/pkg/output"

	"github.com/dotdevlabs/clusterctl/cmd/clusterblueprints"
	"github.com/dotdevlabs/clusterctl/internal/jsonapi"
)

const etcdValues = `{"controlPlane":{"backingStore":{"etcd":{"deploy":{"enabled":true}}}}}`

const fullResource = `{"type":"cluster_blueprints","id":"b1","attributes":{"name":"bp","description":"d","blueprint_type":"virtual","region":"eu","node_pools":[{"name":"p"}],"addons":["a"],"flux_controller_cpu_request":"100m","default_for_virtual_clusters":true,"vcluster_default_values":` + etcdValues + `}}`

type mockTransport struct {
	responses []mockResponse
	bodies    []string
	paths     []string
	methods   []string
}

type mockResponse struct {
	status int
	body   string
}

func (m *mockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b := ""
	if r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		b = string(raw)
		_ = r.Body.Close()
	}
	m.bodies = append(m.bodies, b)
	m.paths = append(m.paths, r.URL.Path)
	m.methods = append(m.methods, r.Method)
	resp := mockResponse{200, `{"data":` + fullResource + `}`}
	if len(m.responses) > 0 {
		resp = m.responses[0]
		m.responses = m.responses[1:]
	}
	return &http.Response{StatusCode: resp.status, Body: io.NopCloser(strings.NewReader(resp.body)), Header: make(http.Header)}, nil
}

func run(t *testing.T, mt *mockTransport, jsonMode, dryRun bool, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: mt})
	ctx := ctxutil.WithClient(context.Background(), client)
	ctx = ctxutil.WithRenderer(ctx, output.New(jsonMode, "", &out, &errOut))
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: jsonMode, DryRun: dryRun})
	root := clusterblueprints.NewCommand()
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&errOut)
	err := root.ExecuteContext(ctx)
	return out.String(), err
}

func attrsOf(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var doc struct {
		Data struct {
			Type       string                     `json:"type"`
			Attributes map[string]json.RawMessage `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if doc.Data.Type != "cluster_blueprints" {
		t.Fatalf("type = %q", doc.Data.Type)
	}
	return doc.Data.Attributes
}

func TestCreateSendsEveryAttributeExactly(t *testing.T) {
	mt := &mockTransport{}
	_, err := run(t, mt, true, false, "create", "--name", "bp", "--description", "d", "--blueprint-type", "virtual",
		"--region", "eu", "--node-pools", `[{"name":"p","size":2}]`, "--addons", `["a","b"]`,
		"--flux-controller-cpu-request", "100m", "--default-for-virtual-clusters",
		"--vcluster-default-values", etcdValues)
	if err != nil {
		t.Fatal(err)
	}
	if mt.methods[0] != "POST" || mt.paths[0] != "/api/v1/cluster_blueprints" {
		t.Fatalf("%s %s", mt.methods[0], mt.paths[0])
	}
	want := map[string]string{
		"name": `"bp"`, "description": `"d"`, "blueprint_type": `"virtual"`, "region": `"eu"`,
		"node_pools": `[{"name":"p","size":2}]`, "addons": `["a","b"]`,
		"flux_controller_cpu_request": `"100m"`, "default_for_virtual_clusters": `true`,
		"vcluster_default_values": etcdValues,
	}
	got := attrsOf(t, mt.bodies[0])
	if len(got) != len(want) {
		t.Fatalf("attrs = %v", got)
	}
	for k, v := range want {
		if string(got[k]) != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
}

func TestCreateOmitsAbsentOptions(t *testing.T) {
	mt := &mockTransport{}
	if _, err := run(t, mt, true, false, "create", "--name", "bp", "--blueprint-type", "managed"); err != nil {
		t.Fatal(err)
	}
	got := attrsOf(t, mt.bodies[0])
	if len(got) != 2 || string(got["name"]) != `"bp"` || string(got["blueprint_type"]) != `"managed"` {
		t.Fatalf("attrs = %v", got)
	}
}

func TestCreateRequiresNameAndType(t *testing.T) {
	for _, args := range [][]string{{"create"}, {"create", "--name", "x"}, {"create", "--blueprint-type", "virtual"}} {
		mt := &mockTransport{}
		if _, err := run(t, mt, true, false, args...); err == nil {
			t.Fatalf("%v: expected error", args)
		}
		if len(mt.bodies) != 0 {
			t.Fatalf("%v: request sent", args)
		}
	}
}

func TestUpdateSendsOnlyGivenOption(t *testing.T) {
	cases := []struct {
		args []string
		key  string
		val  string
	}{
		{[]string{"--name", "n2"}, "name", `"n2"`},
		{[]string{"--description", ""}, "description", `""`},
		{[]string{"--blueprint-type", "managed"}, "blueprint_type", `"managed"`},
		{[]string{"--region", "us"}, "region", `"us"`},
		{[]string{"--node-pools", `[]`}, "node_pools", `[]`},
		{[]string{"--addons", ` [ "x" ] `}, "addons", `["x"]`},
		{[]string{"--flux-controller-cpu-request", "200m"}, "flux_controller_cpu_request", `"200m"`},
		{[]string{"--default-for-virtual-clusters=false"}, "default_for_virtual_clusters", `false`},
		{[]string{"--default-for-virtual-clusters"}, "default_for_virtual_clusters", `true`},
		{[]string{"--vcluster-default-values", etcdValues}, "vcluster_default_values", etcdValues},
		{[]string{"--clear-vcluster-default-values"}, "vcluster_default_values", `{}`},
	}
	for _, c := range cases {
		t.Run(c.key+c.val, func(t *testing.T) {
			mt := &mockTransport{}
			if _, err := run(t, mt, true, false, append([]string{"update", "b 1"}, c.args...)...); err != nil {
				t.Fatal(err)
			}
			if mt.methods[0] != "PATCH" || mt.paths[0] != "/api/v1/cluster_blueprints/b 1" {
				t.Fatalf("%s %s", mt.methods[0], mt.paths[0])
			}
			got := attrsOf(t, mt.bodies[0])
			if len(got) != 1 || string(got[c.key]) != c.val {
				t.Fatalf("attrs = %v", got)
			}
		})
	}
}

func TestUpdateWithoutOptionsFails(t *testing.T) {
	mt := &mockTransport{}
	if _, err := run(t, mt, true, false, "update", "b1"); err == nil {
		t.Fatal("expected error")
	}
	if len(mt.bodies) != 0 {
		t.Fatal("request sent")
	}
}

func TestClearAndValueAreExclusive(t *testing.T) {
	mt := &mockTransport{}
	_, err := run(t, mt, true, false, "update", "b1", "--clear-vcluster-default-values", "--vcluster-default-values", "{}")
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("err = %v", err)
	}
	if len(mt.bodies) != 0 {
		t.Fatal("request sent")
	}
}

func TestInvalidJSONRejectedBeforeRequest(t *testing.T) {
	cases := []struct{ option, value string }{
		{"vcluster-default-values", `{bad`},
		{"vcluster-default-values", `[]`},
		{"vcluster-default-values", `null`},
		{"vcluster-default-values", `"s"`},
		{"vcluster-default-values", ``},
		{"node-pools", `{}`},
		{"node-pools", `[1,`},
		{"node-pools", `null`},
		{"addons", `{}`},
		{"addons", `nope`},
		{"addons", `null`},
	}
	for _, c := range cases {
		for _, dry := range []bool{false, true} {
			for _, verb := range [][]string{{"create", "--name", "n", "--blueprint-type", "virtual"}, {"update", "b1"}} {
				mt := &mockTransport{}
				args := append(append([]string{}, verb...), "--"+c.option, c.value)
				out, err := run(t, mt, true, dry, args...)
				if err == nil || !strings.Contains(err.Error(), "--"+c.option) {
					t.Fatalf("%v: err = %v", args, err)
				}
				if len(mt.bodies) != 0 || strings.Contains(out, `"attributes"`) {
					t.Fatalf("%v: request or output produced", args)
				}
			}
		}
	}
}

func TestFileInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.json")
	if err := os.WriteFile(path, []byte("\n"+etcdValues+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mt := &mockTransport{}
	if _, err := run(t, mt, true, false, "update", "b1", "--vcluster-default-values", "@"+path); err != nil {
		t.Fatal(err)
	}
	if got := attrsOf(t, mt.bodies[0]); string(got["vcluster_default_values"]) != etcdValues {
		t.Fatalf("attrs = %v", got)
	}
	mt = &mockTransport{}
	if _, err := run(t, mt, true, false, "update", "b1", "--addons", "@"+filepath.Join(dir, "missing.json")); err == nil || !strings.Contains(err.Error(), "--addons") {
		t.Fatalf("err = %v", err)
	}
	if len(mt.bodies) != 0 {
		t.Fatal("request sent")
	}
}

func TestDryRunPrintsBodyWithoutRequest(t *testing.T) {
	mt := &mockTransport{}
	out, err := run(t, mt, true, true, "create", "--name", "n", "--blueprint-type", "virtual",
		"--default-for-virtual-clusters", "--vcluster-default-values", etcdValues)
	if err != nil {
		t.Fatal(err)
	}
	if len(mt.bodies) != 0 {
		t.Fatal("request sent")
	}
	got := attrsOf(t, out)
	if string(got["default_for_virtual_clusters"]) != "true" {
		t.Fatalf("attrs = %v", got)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, got["vcluster_default_values"]); err != nil || compact.String() != etcdValues {
		t.Fatalf("values = %s", got["vcluster_default_values"])
	}
}

func TestAPIErrorSurfaced(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{422, `{"errors":[{"status":"422","title":"Unprocessable","detail":"Only a virtual blueprint can be the default"}]}`}}}
	_, err := run(t, mt, true, false, "create", "--name", "n", "--blueprint-type", "managed", "--default-for-virtual-clusters")
	if err == nil || !strings.Contains(err.Error(), "virtual blueprint") {
		t.Fatalf("err = %v", err)
	}
}

func TestGetRendersAllAttributes(t *testing.T) {
	mt := &mockTransport{}
	out, err := run(t, mt, true, false, "get", "b1")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"id": `"b1"`, "name": `"bp"`, "description": `"d"`, "blueprint_type": `"virtual"`, "region": `"eu"`,
		"node_pools": `[{"name":"p"}]`, "addons": `["a"]`, "flux_controller_cpu_request": `"100m"`,
		"default_for_virtual_clusters": `true`, "vcluster_default_values": etcdValues,
	}
	for k, v := range want {
		var c bytes.Buffer
		if err := json.Compact(&c, doc.Data[k]); err != nil || c.String() != v {
			t.Errorf("%s = %s, want %s", k, doc.Data[k], v)
		}
	}
	table, err := run(t, &mockTransport{}, false, false, "get", "b1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"b1", "bp", "virtual", "eu", "true", "100m", `[{"name":"p"}]`, `["a"]`, etcdValues} {
		if !strings.Contains(table, s) {
			t.Errorf("table missing %q:\n%s", s, table)
		}
	}
}

func TestListRendersPublishedAttributes(t *testing.T) {
	page := func(res, next string) string {
		links := `{}`
		if next != "" {
			links = `{"next":"` + next + `"}`
		}
		return `{"data":[` + res + `],"links":` + links + `}`
	}
	second := `{"type":"cluster_blueprints","id":"b2","attributes":{"name":"m","blueprint_type":"managed","default_for_virtual_clusters":false}}`
	mt := &mockTransport{responses: []mockResponse{
		{200, page(fullResource, "https://example.com/api/v1/cluster_blueprints?page%5Bnumber%5D=2")},
		{200, page(second, "")},
	}}
	out, err := run(t, mt, true, false, "list")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Data) != 2 || string(doc.Data[0]["id"]) != `"b1"` || string(doc.Data[1]["id"]) != `"b2"` {
		t.Fatalf("data = %v", doc.Data)
	}
	for _, k := range []string{"name", "description", "blueprint_type", "region", "node_pools", "addons", "flux_controller_cpu_request", "default_for_virtual_clusters", "vcluster_default_values"} {
		if _, ok := doc.Data[0][k]; !ok {
			t.Errorf("list JSON missing %s", k)
		}
	}
	table, err := run(t, &mockTransport{responses: []mockResponse{{200, page(fullResource, "")}}}, false, false, "list")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"ID", "NAME", "TYPE", "REGION", "DEFAULT", "b1", "bp", "virtual", "eu", "true"} {
		if !strings.Contains(table, s) {
			t.Errorf("table missing %q:\n%s", s, table)
		}
	}
}
