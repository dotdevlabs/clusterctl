package clusters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/dotdevlabs/ctlkit/pkg/ctxutil"
	"github.com/dotdevlabs/ctlkit/pkg/httpclient"
	"github.com/dotdevlabs/ctlkit/pkg/output"

	"github.com/dotdevlabs/clusterctl/cmd/clusters"
	"github.com/dotdevlabs/clusterctl/internal/jsonapi"
)

type mockTransport struct {
	responses []mockResponse
	calls     []*http.Request
}

type mockResponse struct {
	status int
	body   string
}

func (m *mockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	m.calls = append(m.calls, r)
	if len(m.responses) == 0 {
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     make(http.Header),
		}, nil
	}
	resp := m.responses[0]
	m.responses = m.responses[1:]
	return &http.Response{
		StatusCode: resp.status,
		Body:       io.NopCloser(strings.NewReader(resp.body)),
		Header:     make(http.Header),
	}, nil
}

func buildCtx(t *testing.T, transport http.RoundTripper, jsonMode bool) (context.Context, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: transport})
	renderer := output.New(jsonMode, "", &out, &errOut)
	ctx := context.Background()
	ctx = ctxutil.WithClient(ctx, client)
	ctx = ctxutil.WithRenderer(ctx, renderer)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: jsonMode})
	return ctx, &out
}

func TestNewCommand(t *testing.T) {
	cmd := clusters.NewCommand()
	if cmd == nil {
		t.Fatal("NewCommand returned nil")
	}
	if cmd.Use != "clusters" {
		t.Errorf("expected Use=clusters, got %q", cmd.Use)
	}
}

func TestVclusterValuesRequests(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, value := range []string{"absent", "{}", " null ", `{"sync":{"enabled":false,"nested":null,"items":[1,true]},"large":9007199254740993}`} {
			t.Run(operation+value, func(t *testing.T) {
				response := `{"data":{"type":"clusters","id":"c1","attributes":{},"links":{"self":"/api/v1/clusters/canonical"}}}`
				mt := &mockTransport{responses: []mockResponse{{200, response}, {200, response}}}
				ctx, _ := buildCtx(t, mt, true)
				cmd, _, err := clusters.NewCommand().Find([]string{operation})
				if err != nil {
					t.Fatal(err)
				}
				cmd.SetContext(ctx)
				flags := []string{}
				args := []string{}
				if operation == "create" {
					flags = append(flags, "--cluster-type", "virtual")
				} else {
					args = []string{"c1"}
					if value == "absent" {
						flags = append(flags, "--ingress-class-name", "nginx")
					}
				}
				if value != "absent" {
					flags = append(flags, "--vcluster-values", value)
				}
				if err := cmd.ParseFlags(flags); err != nil {
					t.Fatal(err)
				}
				if err := cmd.RunE(cmd, args); err != nil {
					t.Fatal(err)
				}
				wantCalls, method := 1, http.MethodPost
				if operation == "update" {
					wantCalls, method = 2, http.MethodPatch
				}
				if len(mt.calls) != wantCalls {
					t.Fatalf("calls = %d", len(mt.calls))
				}
				r := mt.calls[len(mt.calls)-1]
				if r.Method != method {
					t.Fatalf("method = %s", r.Method)
				}
				if operation == "update" && r.URL.Path != "/api/v1/clusters/canonical" {
					t.Fatalf("path = %s", r.URL.Path)
				}
				var body struct {
					Data struct {
						Type       string                     `json:"type"`
						Attributes map[string]json.RawMessage `json:"attributes"`
					} `json:"data"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body.Data.Type != "clusters" {
					t.Fatal("missing resource type")
				}
				got, present := body.Data.Attributes["vcluster_values"]
				if value == "absent" {
					if present {
						t.Fatal("unexpected attribute")
					}
					return
				}
				if string(got) != strings.TrimSpace(value) {
					t.Fatalf("values = %s, want %s", got, value)
				}
			})
		}
	}
}

func TestVclusterValuesInvalid(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, value := range []string{"", "{", "[]", `"text"`, "1", "true", "{} {}", "null true"} {
			t.Run(operation+value, func(t *testing.T) {
				mt := &mockTransport{}
				ctx, _ := buildCtx(t, mt, true)
				cmd, _, err := clusters.NewCommand().Find([]string{operation})
				if err != nil {
					t.Fatal(err)
				}
				cmd.SetContext(ctx)
				if err := cmd.ParseFlags([]string{"--vcluster-values", value}); err != nil {
					t.Fatal(err)
				}
				err = cmd.RunE(cmd, []string{"c1"})
				if err == nil || !strings.Contains(err.Error(), "--vcluster-values") {
					t.Fatalf("error = %v", err)
				}
				if len(mt.calls) != 0 {
					t.Fatal("invalid input made a request")
				}
			})
		}
	}
}

func TestVclusterValuesDryRun(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, value := range []string{"absent", "{}", "null", `{"large":9007199254740993}`} {
			t.Run(operation+value, func(t *testing.T) {
				mt := &mockTransport{}
				ctx, _ := buildCtx(t, mt, true)
				ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{DryRun: true})
				cmd, _, err := clusters.NewCommand().Find([]string{operation})
				if err != nil {
					t.Fatal(err)
				}
				cmd.SetContext(ctx)
				var out bytes.Buffer
				cmd.SetOut(&out)
				flags := []string{"--ingress-class-name", "nginx"}
				if value != "absent" {
					flags = append(flags, "--vcluster-values", value)
				}
				if err := cmd.ParseFlags(flags); err != nil {
					t.Fatal(err)
				}
				if err := cmd.RunE(cmd, []string{"c1"}); err != nil {
					t.Fatal(err)
				}
				var body struct {
					Data struct {
						Attributes map[string]json.RawMessage `json:"attributes"`
					} `json:"data"`
				}
				if err := json.Unmarshal(out.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				got, present := body.Data.Attributes["vcluster_values"]
				if value == "absent" {
					if present {
						t.Fatal("unexpected values")
					}
				} else {
					var compact bytes.Buffer
					if err := json.Compact(&compact, got); err != nil {
						t.Fatal(err)
					}
					if compact.String() != value {
						t.Fatalf("values = %s", compact.String())
					}
				}
				if len(mt.calls) != 0 {
					t.Fatal("dry run made request")
				}
			})
		}
	}
}

func TestVclusterValuesRendering(t *testing.T) {
	for _, operation := range []string{"get", "list"} {
		for _, value := range []string{"{}", "null", `{"large":9007199254740993}`} {
			for _, jsonMode := range []bool{true, false} {
				t.Run(operation+value+strconv.FormatBool(jsonMode), func(t *testing.T) {
					resource := `{"type":"clusters","id":"c1","attributes":{"vcluster_values":` + value + `}}`
					data := resource
					if operation == "list" {
						data = "[" + resource + "]"
					}
					mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + data + `}`}}}
					ctx, out := buildCtx(t, mt, jsonMode)
					cmd, _, err := clusters.NewCommand().Find([]string{operation})
					if err != nil {
						t.Fatal(err)
					}
					cmd.SetContext(ctx)
					if err := cmd.RunE(cmd, []string{"c1"}); err != nil {
						t.Fatal(err)
					}
					if jsonMode {
						var body struct {
							Data json.RawMessage `json:"data"`
						}
						if err := json.Unmarshal(out.Bytes(), &body); err != nil {
							t.Fatal(err)
						}
						var attrs map[string]json.RawMessage
						if operation == "list" {
							var items []map[string]json.RawMessage
							if err := json.Unmarshal(body.Data, &items); err != nil {
								t.Fatal(err)
							}
							attrs = items[0]
						} else if err := json.Unmarshal(body.Data, &attrs); err != nil {
							t.Fatal(err)
						}
						var compact bytes.Buffer
						if err := json.Compact(&compact, attrs["vcluster_values"]); err != nil {
							t.Fatal(err)
						}
						if compact.String() != value {
							t.Fatalf("values = %s", compact.String())
						}
					} else if operation == "get" && !strings.Contains(out.String(), value) {
						t.Fatalf("output = %s", out.String())
					}
				})
			}
		}
	}
}

func TestList(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":[{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}],"links":{}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"list"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out.String(), "c1") {
		t.Errorf("expected c1 in output, got: %s", out.String())
	}
}

func TestGet(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"get"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("get: %v", err)
	}
	if !strings.Contains(out.String(), "c1") {
		t.Errorf("expected c1 in output, got: %s", out.String())
	}
}

func TestCreate(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{201, `{"data":{"type":"clusters","id":"c2","attributes":{"name":"dev","cluster_type":"virtual","status":"pending"}}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--name", "dev", "--cluster-type", "virtual"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(out.String(), "c2") {
		t.Errorf("expected c2 in output, got: %s", out.String())
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	if mt.calls[0].Method != http.MethodPost {
		t.Errorf("expected POST, got %s", mt.calls[0].Method)
	}
}

// TestCreate_JSONAPIBodyEnvelope verifies the create request body is a JSON:API envelope.
func TestCreate_JSONAPIBodyEnvelope(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{201, `{"data":{"type":"clusters","id":"c2","attributes":{"name":"dev","cluster_type":"virtual","status":"pending"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--name", "dev", "--cluster-type", "virtual"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	raw, err := io.ReadAll(mt.calls[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data to be an object, got: %T", body["data"])
	}
	if data["type"] != "clusters" {
		t.Errorf("expected data.type=clusters, got %v", data["type"])
	}
	attrs, ok := data["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data.attributes to be an object, got: %T", data["attributes"])
	}
	if attrs["cluster_type"] != "virtual" {
		t.Errorf("expected cluster_type=virtual, got %v", attrs["cluster_type"])
	}
}

// TestCreate_JSONAPIContentType verifies the create request sends correct media types.
func TestCreate_JSONAPIContentType(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{201, `{"data":{"type":"clusters","id":"c2","attributes":{"name":"dev","cluster_type":"virtual","status":"pending"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--name", "dev", "--cluster-type", "virtual"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	if got := mt.calls[0].Header.Get("Content-Type"); got != "application/vnd.api+json" {
		t.Errorf("Content-Type = %q, want application/vnd.api+json", got)
	}
	if got := mt.calls[0].Header.Get("Accept"); got != "application/vnd.api+json" {
		t.Errorf("Accept = %q, want application/vnd.api+json", got)
	}
}

func TestCreateDryRun(t *testing.T) {
	mt := &mockTransport{}
	ctx, out := buildCtx(t, mt, false)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{DryRun: true})
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"create"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.ParseFlags([]string{"--name", "dev", "--cluster-type", "virtual"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("create dry-run: %v", err)
	}
	if len(mt.calls) != 0 {
		t.Error("expected no HTTP calls in dry-run mode")
	}
	if !strings.Contains(out.String(), "virtual") {
		t.Errorf("expected dry-run body in output, got: %s", out.String())
	}
}

func TestUpdate(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{200, `{"data":{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--k8s-base-hostname", "example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(out.String(), "c1") {
		t.Errorf("expected c1 in output, got: %s", out.String())
	}
	if mt.calls[1].Method != http.MethodPatch {
		t.Errorf("expected PATCH, got %s", mt.calls[1].Method)
	}
}

// TestUpdate_JSONAPIBodyEnvelope verifies the update request body is a JSON:API envelope.
func TestUpdate_JSONAPIBodyEnvelope(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{200, `{"data":{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--k8s-base-hostname", "example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(mt.calls) < 2 {
		t.Fatal("expected 2 HTTP calls (GET + PATCH)")
	}
	raw, err := io.ReadAll(mt.calls[1].Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data to be an object, got: %T", body["data"])
	}
	if data["type"] != "clusters" {
		t.Errorf("expected data.type=clusters, got %v", data["type"])
	}
	attrs, ok := data["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("expected body.data.attributes to be an object, got: %T", data["attributes"])
	}
	if attrs["k8s_base_hostname"] != "example.com" {
		t.Errorf("expected k8s_base_hostname=example.com, got %v", attrs["k8s_base_hostname"])
	}
}

// TestUpdate_JSONAPIContentType verifies the update request sends correct media types.
func TestUpdate_JSONAPIContentType(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{200, `{"data":{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--k8s-base-hostname", "example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(mt.calls) < 2 {
		t.Fatal("expected 2 HTTP calls (GET + PATCH)")
	}
	if got := mt.calls[1].Header.Get("Content-Type"); got != "application/vnd.api+json" {
		t.Errorf("Content-Type = %q, want application/vnd.api+json", got)
	}
	if got := mt.calls[1].Header.Get("Accept"); got != "application/vnd.api+json" {
		t.Errorf("Accept = %q, want application/vnd.api+json", got)
	}
}

func TestUpdateNoFlags(t *testing.T) {
	mt := &mockTransport{}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	err = sub.RunE(sub, []string{"c1"})
	if err == nil {
		t.Fatal("expected error when no flags provided")
	}
	if !strings.Contains(err.Error(), "at least one flag") {
		t.Errorf("expected 'at least one flag' error, got: %v", err)
	}
}

func TestDelete(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{204, ``},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"delete"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if mt.calls[1].Method != http.MethodDelete {
		t.Errorf("expected DELETE, got %s", mt.calls[1].Method)
	}
}

func TestHealthCheck(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{202, `{"data":{"type":"health_checks","id":"1","attributes":{"status":"health_check_enqueued"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"health-check"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("health-check: %v", err)
	}
	if !strings.Contains(out.String(), "health_check_enqueued") {
		t.Errorf("expected health_check_enqueued in output, got: %s", out.String())
	}
}

func TestFluxBootstrap(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{202, `{"data":{"type":"flux_bootstraps","id":"1","attributes":{"name":"prod","flux_bootstrap_status":"bootstrapped"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"flux-bootstrap"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("flux-bootstrap: %v", err)
	}
	if !strings.Contains(out.String(), "bootstrapped") {
		t.Errorf("expected bootstrapped in output, got: %s", out.String())
	}
}

func TestGet404(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{404, `{"message":"not found"}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"get"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	err = sub.RunE(sub, []string{"missing"})
	if err == nil {
		t.Fatal("expected error for 404")
	}
}

func buildCtxFromURL(t *testing.T, baseURL string, jsonMode bool) (context.Context, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	client := httpclient.NewWithTransport(baseURL, "tok", &jsonapi.Transport{Wrapped: http.DefaultTransport})
	renderer := output.New(jsonMode, "", &out, &errOut)
	ctx := context.Background()
	ctx = ctxutil.WithClient(ctx, client)
	ctx = ctxutil.WithRenderer(ctx, renderer)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: jsonMode})
	return ctx, &out
}

func TestGetPopulatesNonIDAttributes(t *testing.T) {
	var gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/vnd.api+json")
		_, _ = w.Write([]byte(`{"data":{"type":"clusters","id":"c99","attributes":{"name":"prod-cluster","cluster_type":"virtual","status":"ready"}}}`))
	}))
	defer srv.Close()

	ctx, out := buildCtxFromURL(t, srv.URL, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"get"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c99"}); err != nil {
		t.Fatalf("get: %v", err)
	}

	if gotAccept != "application/vnd.api+json" {
		t.Errorf("Accept = %q, want %q", gotAccept, "application/vnd.api+json")
	}
	if !strings.Contains(out.String(), "prod-cluster") {
		t.Errorf("expected name attribute in output, got: %s", out.String())
	}
	if !strings.Contains(out.String(), "virtual") {
		t.Errorf("expected cluster_type attribute in output, got: %s", out.String())
	}
}

// TestListFollowsNextLinks verifies that list follows links.next across multiple pages.
func TestListFollowsNextLinks(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":[{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}],"links":{"next":"/api/v1/clusters?page=2"}}`},
		{200, `{"data":[{"type":"clusters","id":"c2","attributes":{"name":"dev","cluster_type":"virtual","status":"ready"}}],"links":{}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"list"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(mt.calls) != 2 {
		t.Errorf("expected 2 HTTP calls (one per page), got %d", len(mt.calls))
	}
	if !strings.Contains(mt.calls[1].URL.RawQuery, "page=2") {
		t.Errorf("expected second call to use page=2 query, got: %s", mt.calls[1].URL.RawQuery)
	}
	if !strings.Contains(out.String(), "c1") {
		t.Errorf("expected c1 (page 1) in output, got: %s", out.String())
	}
	if !strings.Contains(out.String(), "c2") {
		t.Errorf("expected c2 (page 2) in output, got: %s", out.String())
	}
}

// TestUpdateUsesSelfLink verifies that update uses data.links.self for the PATCH URL.
func TestUpdateUsesSelfLink(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1-canonical"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{200, `{"data":{"type":"clusters","id":"c1","attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.ParseFlags([]string{"--k8s-base-hostname", "example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(mt.calls) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", len(mt.calls))
	}
	if mt.calls[0].Method != http.MethodGet {
		t.Errorf("expected first call to be GET, got %s", mt.calls[0].Method)
	}
	if mt.calls[1].Method != http.MethodPatch {
		t.Errorf("expected second call to be PATCH, got %s", mt.calls[1].Method)
	}
	if mt.calls[1].URL.Path != "/api/v1/clusters/c1-canonical" {
		t.Errorf("expected PATCH to use self link path /api/v1/clusters/c1-canonical, got: %s", mt.calls[1].URL.Path)
	}
}

// TestDeleteUsesSelfLink verifies that delete uses data.links.self for the DELETE URL.
func TestDeleteUsesSelfLink(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1-canonical"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{204, ``},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"delete"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(mt.calls) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", len(mt.calls))
	}
	if mt.calls[1].Method != http.MethodDelete {
		t.Errorf("expected second call to be DELETE, got %s", mt.calls[1].Method)
	}
	if mt.calls[1].URL.Path != "/api/v1/clusters/c1-canonical" {
		t.Errorf("expected DELETE to use self link path /api/v1/clusters/c1-canonical, got: %s", mt.calls[1].URL.Path)
	}
}

// TestHealthCheckUsesSelfLink verifies health-check appends to data.links.self.
func TestHealthCheckUsesSelfLink(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1-canonical"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{202, `{"data":{"type":"health_checks","id":"1","attributes":{"status":"health_check_enqueued"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"health-check"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("health-check: %v", err)
	}
	if len(mt.calls) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", len(mt.calls))
	}
	if mt.calls[1].URL.Path != "/api/v1/clusters/c1-canonical/health_check" {
		t.Errorf("expected POST to /api/v1/clusters/c1-canonical/health_check, got: %s", mt.calls[1].URL.Path)
	}
}

func TestProvisioning(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"provisionings","id":"c1","attributes":{"name":"prod","status":"provisioning","provisioning_message":"creating vcluster","provisioning_started_at":"2024-01-01T00:00:00Z"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if !strings.Contains(out.String(), "provisioning") {
		t.Errorf("expected status in output, got: %s", out.String())
	}
	if !strings.Contains(mt.calls[0].URL.Path, "/clusters/c1/provisioning") {
		t.Errorf("unexpected path: %s", mt.calls[0].URL.Path)
	}
	if mt.calls[0].Method != http.MethodGet {
		t.Errorf("expected GET, got %s", mt.calls[0].Method)
	}
}

func TestProvisioning_ErrorResponse(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{404, `{"errors":[{"title":"not found"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"missing"}); err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestFluxBootstrapStatus(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"flux_bootstraps","id":"c1","attributes":{"name":"prod","flux_bootstrap_status":"bootstrapped","flux_bootstrap_error":""}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"flux-bootstrap-status"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("flux-bootstrap-status: %v", err)
	}
	if !strings.Contains(out.String(), "bootstrapped") {
		t.Errorf("expected bootstrapped in output, got: %s", out.String())
	}
	if !strings.Contains(mt.calls[0].URL.Path, "/clusters/c1/flux_bootstrap") {
		t.Errorf("unexpected path: %s", mt.calls[0].URL.Path)
	}
	if mt.calls[0].Method != http.MethodGet {
		t.Errorf("expected GET, got %s", mt.calls[0].Method)
	}
}

func TestFluxBootstrapStatus_ErrorResponse(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{404, `{"errors":[{"title":"not found"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"flux-bootstrap-status"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"missing"}); err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestExpose(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{201, `{"data":{"type":"exposures","id":"c1","attributes":{"name":"prod","status":"exposed"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"expose"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("expose: %v", err)
	}
	if !strings.Contains(out.String(), "exposed") {
		t.Errorf("expected status in output, got: %s", out.String())
	}
	if !strings.Contains(mt.calls[0].URL.Path, "/clusters/c1/exposure") {
		t.Errorf("unexpected path: %s", mt.calls[0].URL.Path)
	}
	if mt.calls[0].Method != http.MethodPost {
		t.Errorf("expected POST, got %s", mt.calls[0].Method)
	}
}

func TestExpose_ErrorResponse(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{422, `{"errors":[{"title":"already exposed"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"expose"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err == nil {
		t.Fatal("expected error for 422")
	}
}

func TestRetryProvisioning(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{202, `{"data":{"type":"provisionings","id":"c1","attributes":{"name":"prod","status":"provisioning","provisioning_message":"retrying","provisioning_started_at":"2024-01-01T00:00:00Z"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("retry-provisioning: %v", err)
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	if mt.calls[0].Method != http.MethodPost {
		t.Errorf("expected POST, got %s", mt.calls[0].Method)
	}
	if !strings.Contains(mt.calls[0].URL.Path, "/clusters/c1/provisioning") {
		t.Errorf("unexpected path: %s", mt.calls[0].URL.Path)
	}
	if !strings.Contains(out.String(), "provisioning") {
		t.Errorf("expected status in output, got: %s", out.String())
	}
}

func TestRetryProvisioning_NoBody(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{202, `{"data":{"type":"provisionings","id":"c1","attributes":{"status":"provisioning"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("retry-provisioning: %v", err)
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	if mt.calls[0].Body != nil && mt.calls[0].Body != http.NoBody {
		raw, _ := io.ReadAll(mt.calls[0].Body)
		if len(raw) != 0 {
			t.Errorf("expected empty request body, got: %s", raw)
		}
	}
}

func TestRetryProvisioning_DryRun(t *testing.T) {
	mt := &mockTransport{}
	ctx, out := buildCtx(t, mt, false)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{DryRun: true})
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("retry-provisioning dry-run: %v", err)
	}
	if len(mt.calls) != 0 {
		t.Error("expected no HTTP calls in dry-run mode")
	}
	if !strings.Contains(out.String(), "POST /api/v1/clusters/c1/provisioning") {
		t.Errorf("expected dry-run output, got: %s", out.String())
	}
}

func TestRetryProvisioning_401(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{401, `{"errors":[{"title":"unauthorized"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err == nil {
		t.Fatal("expected error for 401")
	}
}

func TestRetryProvisioning_404(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{404, `{"errors":[{"title":"not found"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"missing"}); err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestRetryProvisioning_422(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{422, `{"errors":[{"title":"cluster not in failed state"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c1"}); err == nil {
		t.Fatal("expected error for 422")
	}
}

func TestRetryProvisioning_IDEscape(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{202, `{"data":{"type":"provisionings","id":"c/1","attributes":{"status":"provisioning"}}}`},
	}}
	ctx, _ := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"retry-provisioning"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if err := sub.RunE(sub, []string{"c/1"}); err != nil {
		t.Fatalf("retry-provisioning escape: %v", err)
	}
	if len(mt.calls) == 0 {
		t.Fatal("expected HTTP call")
	}
	if !strings.Contains(mt.calls[0].URL.EscapedPath(), "/clusters/c%2F1/provisioning") {
		t.Errorf("expected escaped path /clusters/c%%2F1/provisioning, got: %s", mt.calls[0].URL.EscapedPath())
	}
}

// TestFluxBootstrapUsesSelfLink verifies flux-bootstrap appends to data.links.self.
func TestFluxBootstrapUsesSelfLink(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"clusters","id":"c1","links":{"self":"/api/v1/clusters/c1-canonical"},"attributes":{"name":"prod","cluster_type":"virtual","status":"ready"}}}`},
		{202, `{"data":{"type":"flux_bootstraps","id":"1","attributes":{"name":"prod","flux_bootstrap_status":"bootstrapped"}}}`},
	}}
	ctx, out := buildCtx(t, mt, false)
	parent := clusters.NewCommand()
	sub, _, err := parent.Find([]string{"flux-bootstrap"})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	sub.SetOut(out)
	if err := sub.RunE(sub, []string{"c1"}); err != nil {
		t.Fatalf("flux-bootstrap: %v", err)
	}
	if len(mt.calls) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", len(mt.calls))
	}
	if mt.calls[1].URL.Path != "/api/v1/clusters/c1-canonical/flux_bootstrap" {
		t.Errorf("expected POST to /api/v1/clusters/c1-canonical/flux_bootstrap, got: %s", mt.calls[1].URL.Path)
	}
}

func TestCreateClusterBlueprintID(t *testing.T) {
	for _, given := range []bool{true, false} {
		mt := &mockTransport{responses: []mockResponse{{200, `{"data":{"type":"clusters","id":"c1","attributes":{"cluster_blueprint_id":"bp-1"}}}`}}}
		ctx, out := buildCtx(t, mt, true)
		cmd, _, err := clusters.NewCommand().Find([]string{"create"})
		if err != nil {
			t.Fatal(err)
		}
		cmd.SetContext(ctx)
		flags := []string{"--cluster-type", "virtual"}
		if given {
			flags = append(flags, "--cluster-blueprint-id", "bp-1")
		}
		if err := cmd.ParseFlags(flags); err != nil {
			t.Fatal(err)
		}
		if err := cmd.RunE(cmd, nil); err != nil {
			t.Fatal(err)
		}
		var body struct {
			Data struct {
				Attributes map[string]any `json:"attributes"`
			} `json:"data"`
		}
		if err := json.NewDecoder(mt.calls[0].Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		v, present := body.Data.Attributes["cluster_blueprint_id"]
		if present != given || (given && v != "bp-1") {
			t.Fatalf("given=%v attrs=%v", given, body.Data.Attributes)
		}
		if !strings.Contains(out.String(), `"cluster_blueprint_id": "bp-1"`) {
			t.Fatalf("output missing blueprint id: %s", out.String())
		}
	}
}

func TestClusterBlueprintIDRendering(t *testing.T) {
	resource := `{"type":"clusters","id":"c1","attributes":{"cluster_blueprint_id":"bp-9"}}`
	for _, operation := range []string{"get", "list"} {
		data := resource
		if operation == "list" {
			data = "[" + resource + "]"
		}
		mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + data + `}`}}}
		ctx, out := buildCtx(t, mt, true)
		cmd, _, err := clusters.NewCommand().Find([]string{operation})
		if err != nil {
			t.Fatal(err)
		}
		cmd.SetContext(ctx)
		if err := cmd.RunE(cmd, []string{"c1"}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `"cluster_blueprint_id": "bp-9"`) {
			t.Fatalf("%s output missing blueprint id: %s", operation, out.String())
		}
	}
	mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + resource + `}`}}}
	ctx, out := buildCtx(t, mt, false)
	cmd, _, _ := clusters.NewCommand().Find([]string{"get"})
	cmd.SetContext(ctx)
	if err := cmd.RunE(cmd, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "CLUSTER BLUEPRINT") || !strings.Contains(out.String(), "bp-9") {
		t.Fatalf("table missing blueprint: %s", out.String())
	}
}
