package packageupdatepolicies_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/dotdevlabs/ctlkit/pkg/ctxutil"
	"github.com/dotdevlabs/ctlkit/pkg/httpclient"
	"github.com/dotdevlabs/ctlkit/pkg/output"

	"github.com/dotdevlabs/clusterctl/cmd/packageupdatepolicies"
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

func buildCtxOpts(t *testing.T, transport http.RoundTripper, jsonMode, dryRun bool) (context.Context, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	client := httpclient.NewWithTransport("https://example.com", "tok", &jsonapi.Transport{Wrapped: transport})
	renderer := output.New(jsonMode, "", &out, &errOut)
	ctx := context.Background()
	ctx = ctxutil.WithClient(ctx, client)
	ctx = ctxutil.WithRenderer(ctx, renderer)
	ctx = ctxutil.WithGlobalFlags(ctx, ctxutil.GlobalFlags{JSON: jsonMode, DryRun: dryRun})
	ctx = context.WithValue(ctx, outKey{}, &out)
	return ctx, &out
}

type outKey struct{}

func buildCtx(t *testing.T, transport http.RoundTripper, jsonMode bool) (context.Context, *bytes.Buffer) {
	t.Helper()
	return buildCtxOpts(t, transport, jsonMode, false)
}

// run executes the named subcommand with flags and args.
func run(t *testing.T, ctx context.Context, name string, flags, args []string) error {
	t.Helper()
	sub, _, err := packageupdatepolicies.NewCommand().Find([]string{name})
	if err != nil {
		t.Fatal(err)
	}
	sub.SetContext(ctx)
	if w, ok := ctx.Value(outKey{}).(io.Writer); ok {
		sub.SetOut(w) // dry-run output goes to the command's writer
	}
	if err := sub.ParseFlags(flags); err != nil {
		return err
	}
	return sub.RunE(sub, args)
}

func requestAttrs(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return attrsOf(t, raw)
}

func attrsOf(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal body %q: %v", raw, err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("body.data is not an object: %s", raw)
	}
	if data["type"] != "package_update_policies" {
		t.Errorf("data.type = %v", data["type"])
	}
	attrs, ok := data["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("body.data.attributes is not an object: %s", raw)
	}
	return attrs
}

const fullPolicy = `{"type":"package_update_policies","id":"p1","links":{"self":"/api/v1/package_update_policies/p1"},"attributes":{` +
	`"updatable_type":"Deployment","updatable_id":80,"enabled":true,"scope":"minor","allow_prerelease":false,` +
	`"min_release_age_hours":24,"check_cadence_hours":6,"maintenance_window_start":"02:00","maintenance_window_end":"04:00",` +
	`"maintenance_window_days":["mon","tue"],"health_timeout_minutes":15,"auto_rollback":true,` +
	`"security_auto_remediate":false,"max_auto_update_attempts":2}}`

var contractKeys = []string{
	"updatable_type", "updatable_id", "enabled", "scope", "allow_prerelease", "min_release_age_hours",
	"check_cadence_hours", "maintenance_window_start", "maintenance_window_end", "maintenance_window_days",
	"health_timeout_minutes", "auto_rollback", "security_auto_remediate", "max_auto_update_attempts",
}

var allFlags = []string{
	"--updatable-type", "Deployment", "--updatable-id", "80", "--enabled", "--scope", "minor",
	"--allow-prerelease=false", "--min-release-age-hours", "24", "--check-cadence-hours", "6",
	"--maintenance-window-start", "02:00", "--maintenance-window-end", "04:00",
	"--maintenance-window-days", "mon,tue", "--health-timeout-minutes", "15", "--auto-rollback",
	"--security-auto-remediate=false", "--max-auto-update-attempts", "2",
}

var allAttrs = map[string]any{
	"updatable_type": "Deployment", "updatable_id": float64(80), "enabled": true, "scope": "minor",
	"allow_prerelease": false, "min_release_age_hours": float64(24), "check_cadence_hours": float64(6),
	"maintenance_window_start": "02:00", "maintenance_window_end": "04:00",
	"maintenance_window_days": []any{"mon", "tue"}, "health_timeout_minutes": float64(15),
	"auto_rollback": true, "security_auto_remediate": false, "max_auto_update_attempts": float64(2),
}

func TestCreate_SendsEveryAttributeWithContractTypes(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{201, `{"data":` + fullPolicy + `}`}}}
	ctx, _ := buildCtx(t, mt, true)
	if err := run(t, ctx, "create", allFlags, nil); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(mt.calls) != 1 || mt.calls[0].Method != http.MethodPost {
		t.Fatalf("expected one POST, got %d calls", len(mt.calls))
	}
	if got := requestAttrs(t, mt.calls[0]); !reflect.DeepEqual(got, allAttrs) {
		t.Errorf("attributes\n got %v\nwant %v", got, allAttrs)
	}
}

func TestCreate_OmitsAbsentOptions(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{201, `{"data":` + fullPolicy + `}`}}}
	ctx, _ := buildCtx(t, mt, true)
	if err := run(t, ctx, "create", []string{"--updatable-type", "Project", "--updatable-id", "3"}, nil); err != nil {
		t.Fatalf("create: %v", err)
	}
	want := map[string]any{"updatable_type": "Project", "updatable_id": float64(3)}
	if got := requestAttrs(t, mt.calls[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("attributes got %v want %v", got, want)
	}
}

func TestCreate_ExplicitFalseAndZeroAreSent(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{201, `{"data":` + fullPolicy + `}`}}}
	ctx, _ := buildCtx(t, mt, true)
	flags := []string{"--updatable-type", "Organization", "--updatable-id", "1", "--enabled=false",
		"--auto-rollback=false", "--min-release-age-hours", "0"}
	if err := run(t, ctx, "create", flags, nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"updatable_type": "Organization", "updatable_id": float64(1), "enabled": false,
		"auto_rollback": false, "min_release_age_hours": float64(0)}
	if got := requestAttrs(t, mt.calls[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("attributes got %v want %v", got, want)
	}
}

func TestCreate_DryRunPrintsContractBody(t *testing.T) {
	mt := &mockTransport{}
	ctx, out := buildCtxOpts(t, mt, true, true)
	if err := run(t, ctx, "create", allFlags, nil); err != nil {
		t.Fatal(err)
	}
	if len(mt.calls) != 0 {
		t.Errorf("dry run sent %d requests", len(mt.calls))
	}
	if got := attrsOf(t, out.Bytes()); !reflect.DeepEqual(got, allAttrs) {
		t.Errorf("attributes got %v want %v", got, allAttrs)
	}
}

func TestCreate_RequiresOwner(t *testing.T) {
	for _, flags := range [][]string{nil, {"--updatable-type", "Project"}, {"--updatable-id", "3"}} {
		mt := &mockTransport{}
		ctx, _ := buildCtx(t, mt, true)
		err := run(t, ctx, "create", flags, nil)
		if err == nil || !strings.Contains(err.Error(), "--updatable-type and --updatable-id are required") {
			t.Errorf("flags %v: err = %v", flags, err)
		}
		if len(mt.calls) != 0 {
			t.Errorf("flags %v: sent %d requests", flags, len(mt.calls))
		}
	}
}

func TestInvalidInputIsRejectedWithoutRequest(t *testing.T) {
	cases := []struct {
		name    string
		cmd     string
		flags   []string
		args    []string
		message string
	}{
		{"scope", "create", []string{"--updatable-type", "Project", "--updatable-id", "1", "--scope", "weekly"}, nil,
			`invalid --scope "weekly": must be one of patch, minor, major`},
		{"updatable type", "create", []string{"--updatable-type", "Cluster", "--updatable-id", "1"}, nil,
			`invalid --updatable-type "Cluster": must be one of Organization, Project, Deployment`},
		{"negative int", "create", []string{"--updatable-type", "Project", "--updatable-id", "1", "--check-cadence-hours", "-1"}, nil,
			"invalid --check-cadence-hours -1: must not be negative"},
		{"update scope", "update", []string{"--scope", "daily"}, []string{"p1"}, `invalid --scope "daily"`},
		{"update negative", "update", []string{"--max-auto-update-attempts", "-2"}, []string{"p1"}, "must not be negative"},
		{"update none", "update", nil, []string{"p1"}, "at least one option required for update"},
	}
	for _, c := range cases {
		for _, dry := range []bool{false, true} {
			mt := &mockTransport{}
			ctx, out := buildCtxOpts(t, mt, true, dry)
			err := run(t, ctx, c.cmd, c.flags, c.args)
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Errorf("%s (dry=%v): err = %v, want %q", c.name, dry, err, c.message)
			}
			if len(mt.calls) != 0 {
				t.Errorf("%s (dry=%v): sent %d requests", c.name, dry, len(mt.calls))
			}
			if out.Len() != 0 {
				t.Errorf("%s (dry=%v): unexpected output %q", c.name, dry, out.String())
			}
		}
	}
}

func TestRemovedOptionsAreUnknown(t *testing.T) {
	for _, name := range []string{"create", "update"} {
		for _, flag := range []string{"--deployment-id", "--package-id", "--is-blocked", "--max-attempts"} {
			mt := &mockTransport{}
			ctx, _ := buildCtx(t, mt, true)
			err := run(t, ctx, name, []string{flag, "1"}, []string{"p1"})
			if err == nil || !strings.Contains(err.Error(), "unknown flag") {
				t.Errorf("%s %s: err = %v", name, flag, err)
			}
		}
	}
}

func TestCreate_ErrorResponse(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{422, `{"errors":[{"title":"Unprocessable Entity","detail":"scope is invalid"}]}`},
	}}
	ctx, _ := buildCtx(t, mt, true)
	if err := run(t, ctx, "create", []string{"--updatable-type", "Project", "--updatable-id", "1"}, nil); err == nil {
		t.Fatal("expected error for 422 response")
	}
}

func TestUpdate_SendsOnlyGivenOptions(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + fullPolicy + `}`}, {200, `{"data":` + fullPolicy + `}`}}}
	ctx, out := buildCtx(t, mt, true)
	if err := run(t, ctx, "update", []string{"--scope", "major", "--enabled=false"}, []string{"p1"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(mt.calls) != 2 || mt.calls[1].Method != http.MethodPatch {
		t.Fatalf("expected GET then PATCH, got %d calls", len(mt.calls))
	}
	want := map[string]any{"scope": "major", "enabled": false}
	if got := requestAttrs(t, mt.calls[1]); !reflect.DeepEqual(got, want) {
		t.Errorf("attributes got %v want %v", got, want)
	}
	if !strings.Contains(out.String(), "p1") {
		t.Errorf("expected p1 in output: %s", out.String())
	}
}

func TestUpdate_AllOptions(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + fullPolicy + `}`}, {200, `{"data":` + fullPolicy + `}`}}}
	ctx, _ := buildCtx(t, mt, true)
	if err := run(t, ctx, "update", allFlags, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	if got := requestAttrs(t, mt.calls[1]); !reflect.DeepEqual(got, allAttrs) {
		t.Errorf("attributes\n got %v\nwant %v", got, allAttrs)
	}
}

func TestUpdate_EmptyWindowClearsAndEmptyDaysIsEmptyArray(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + fullPolicy + `}`}, {200, `{"data":` + fullPolicy + `}`}}}
	ctx, _ := buildCtx(t, mt, true)
	flags := []string{"--maintenance-window-start=", "--maintenance-window-end=", "--maintenance-window-days="}
	if err := run(t, ctx, "update", flags, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"maintenance_window_start": nil, "maintenance_window_end": nil, "maintenance_window_days": []any{}}
	if got := requestAttrs(t, mt.calls[1]); !reflect.DeepEqual(got, want) {
		t.Errorf("attributes got %v want %v", got, want)
	}
}

func TestUpdate_DryRunPrintsBodyOnly(t *testing.T) {
	mt := &mockTransport{}
	ctx, out := buildCtxOpts(t, mt, true, true)
	if err := run(t, ctx, "update", []string{"--scope", "patch"}, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	if len(mt.calls) != 0 {
		t.Errorf("dry run sent %d requests", len(mt.calls))
	}
	if got := attrsOf(t, out.Bytes()); !reflect.DeepEqual(got, map[string]any{"scope": "patch"}) {
		t.Errorf("attributes got %v", got)
	}
}

func TestGet_JSONHasEveryContractKey(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{{200, `{"data":` + fullPolicy + `}`}}}
	ctx, out := buildCtx(t, mt, true)
	if err := run(t, ctx, "get", nil, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if env.Data["id"] != "p1" {
		t.Errorf("id = %v", env.Data["id"])
	}
	want := map[string]any{"id": "p1"}
	for k, v := range allAttrs {
		want[k] = v
	}
	want["allow_prerelease"] = false
	if !reflect.DeepEqual(env.Data, want) {
		t.Errorf("data\n got %v\nwant %v", env.Data, want)
	}
}

func TestGet_JSONPreservesNulls(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":{"type":"package_update_policies","id":"p2","attributes":{"updatable_type":"Project","updatable_id":3,"maintenance_window_start":null}}}`},
	}}
	ctx, out := buildCtx(t, mt, true)
	if err := run(t, ctx, "get", nil, []string{"p2"}); err != nil {
		t.Fatal(err)
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	for _, k := range contractKeys {
		if _, ok := env.Data[k]; !ok {
			t.Errorf("key %s missing from %s", k, out.String())
		}
	}
	if env.Data["maintenance_window_start"] != nil || env.Data["enabled"] != nil {
		t.Errorf("expected nulls, got %v", env.Data)
	}
}

func TestListAndGet_TableShowsEveryField(t *testing.T) {
	headers := []string{"ID", "UPDATABLE_TYPE", "UPDATABLE_ID", "ENABLED", "SCOPE", "ALLOW_PRERELEASE",
		"MIN_RELEASE_AGE_HOURS", "CHECK_CADENCE_HOURS", "MAINTENANCE_WINDOW_START", "MAINTENANCE_WINDOW_END",
		"MAINTENANCE_WINDOW_DAYS", "HEALTH_TIMEOUT_MINUTES", "AUTO_ROLLBACK", "SECURITY_AUTO_REMEDIATE",
		"MAX_AUTO_UPDATE_ATTEMPTS"}
	values := []string{"p1", "Deployment", "80", "true", "minor", "false", "24", "6", "02:00", "04:00", "mon,tue", "15", "true", "false", "2"}
	for _, name := range []string{"list", "get", "create", "update"} {
		var responses []mockResponse
		switch name {
		case "list":
			responses = []mockResponse{{200, `{"data":[` + fullPolicy + `],"links":{}}`}}
		case "get":
			responses = []mockResponse{{200, `{"data":` + fullPolicy + `}`}}
		case "create":
			responses = []mockResponse{{201, `{"data":` + fullPolicy + `}`}}
		default:
			responses = []mockResponse{{200, `{"data":` + fullPolicy + `}`}, {200, `{"data":` + fullPolicy + `}`}}
		}
		mt := &mockTransport{responses: responses}
		ctx, out := buildCtx(t, mt, false)
		var flags, args []string
		switch name {
		case "create":
			flags = []string{"--updatable-type", "Deployment", "--updatable-id", "80"}
		case "update":
			flags, args = []string{"--enabled"}, []string{"p1"}
		case "get":
			args = []string{"p1"}
		}
		if err := run(t, ctx, name, flags, args); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) < 3 {
			t.Fatalf("%s: output %q", name, out.String())
		}
		if got := strings.Fields(lines[0]); !reflect.DeepEqual(got, headers) {
			t.Errorf("%s headers got %v want %v", name, got, headers)
		}
		if got := strings.Fields(lines[2]); !reflect.DeepEqual(got, values) {
			t.Errorf("%s values got %v want %v", name, got, values)
		}
	}
}

func TestDelete(t *testing.T) {
	mt := &mockTransport{responses: []mockResponse{
		{200, `{"data":` + fullPolicy + `}`},
		{204, ``},
	}}
	ctx, _ := buildCtx(t, mt, false)
	if err := run(t, ctx, "delete", nil, []string{"p1"}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(mt.calls) != 2 || mt.calls[1].Method != http.MethodDelete {
		t.Errorf("expected GET + DELETE, got %d calls", len(mt.calls))
	}
}
