// Package packageupdatepolicies provides the "package-update-policies" subcommand tree for clusterctl.
package packageupdatepolicies

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dotdevlabs/ctlkit/pkg/clierror"
	"github.com/dotdevlabs/ctlkit/pkg/ctxutil"
	"github.com/dotdevlabs/ctlkit/pkg/httpclient"
	"github.com/dotdevlabs/ctlkit/pkg/output"

	"github.com/dotdevlabs/clusterctl/internal/flagmeta"
	"github.com/dotdevlabs/clusterctl/internal/jsonapi"
)

const policyResourceType = "package_update_policies"

// PackageUpdatePolicy is the output shape of a package update policy. It has
// every attribute of PackageUpdatePolicyAttributes in the API contract; an
// attribute the API does not return is null.
type PackageUpdatePolicy struct {
	ID                     string   `json:"id"`
	UpdatableType          *string  `json:"updatable_type"`
	UpdatableID            *int     `json:"updatable_id"`
	Enabled                *bool    `json:"enabled"`
	Scope                  *string  `json:"scope"`
	AllowPrerelease        *bool    `json:"allow_prerelease"`
	MinReleaseAgeHours     *int     `json:"min_release_age_hours"`
	CheckCadenceHours      *int     `json:"check_cadence_hours"`
	MaintenanceWindowStart *string  `json:"maintenance_window_start"`
	MaintenanceWindowEnd   *string  `json:"maintenance_window_end"`
	MaintenanceWindowDays  []string `json:"maintenance_window_days"`
	HealthTimeoutMinutes   *int     `json:"health_timeout_minutes"`
	AutoRollback           *bool    `json:"auto_rollback"`
	SecurityAutoRemediate  *bool    `json:"security_auto_remediate"`
	MaxAutoUpdateAttempts  *int     `json:"max_auto_update_attempts"`
}

// packageUpdatePolicyAttrs is the response attributes shape.
type packageUpdatePolicyAttrs struct {
	UpdatableType          *string  `json:"updatable_type"`
	UpdatableID            *int     `json:"updatable_id"`
	Enabled                *bool    `json:"enabled"`
	Scope                  *string  `json:"scope"`
	AllowPrerelease        *bool    `json:"allow_prerelease"`
	MinReleaseAgeHours     *int     `json:"min_release_age_hours"`
	CheckCadenceHours      *int     `json:"check_cadence_hours"`
	MaintenanceWindowStart *string  `json:"maintenance_window_start"`
	MaintenanceWindowEnd   *string  `json:"maintenance_window_end"`
	MaintenanceWindowDays  []string `json:"maintenance_window_days"`
	HealthTimeoutMinutes   *int     `json:"health_timeout_minutes"`
	AutoRollback           *bool    `json:"auto_rollback"`
	SecurityAutoRemediate  *bool    `json:"security_auto_remediate"`
	MaxAutoUpdateAttempts  *int     `json:"max_auto_update_attempts"`
}

func policyFromResource(r httpclient.Resource[packageUpdatePolicyAttrs]) PackageUpdatePolicy {
	a := r.Attributes
	return PackageUpdatePolicy{
		ID:                     r.ID,
		UpdatableType:          a.UpdatableType,
		UpdatableID:            a.UpdatableID,
		Enabled:                a.Enabled,
		Scope:                  a.Scope,
		AllowPrerelease:        a.AllowPrerelease,
		MinReleaseAgeHours:     a.MinReleaseAgeHours,
		CheckCadenceHours:      a.CheckCadenceHours,
		MaintenanceWindowStart: a.MaintenanceWindowStart,
		MaintenanceWindowEnd:   a.MaintenanceWindowEnd,
		MaintenanceWindowDays:  a.MaintenanceWindowDays,
		HealthTimeoutMinutes:   a.HealthTimeoutMinutes,
		AutoRollback:           a.AutoRollback,
		SecurityAutoRemediate:  a.SecurityAutoRemediate,
		MaxAutoUpdateAttempts:  a.MaxAutoUpdateAttempts,
	}
}

// packageUpdatePolicyWriteAttrs is the request attributes shape. A nil field
// is not sent. The maintenance window start and end are raw JSON so that an
// explicit null (clear the value) differs from an absent option.
type packageUpdatePolicyWriteAttrs struct {
	UpdatableType          *string         `json:"updatable_type,omitempty"`
	UpdatableID            *int            `json:"updatable_id,omitempty"`
	Enabled                *bool           `json:"enabled,omitempty"`
	Scope                  *string         `json:"scope,omitempty"`
	AllowPrerelease        *bool           `json:"allow_prerelease,omitempty"`
	MinReleaseAgeHours     *int            `json:"min_release_age_hours,omitempty"`
	CheckCadenceHours      *int            `json:"check_cadence_hours,omitempty"`
	MaintenanceWindowStart json.RawMessage `json:"maintenance_window_start,omitempty"`
	MaintenanceWindowEnd   json.RawMessage `json:"maintenance_window_end,omitempty"`
	MaintenanceWindowDays  *[]string       `json:"maintenance_window_days,omitempty"`
	HealthTimeoutMinutes   *int            `json:"health_timeout_minutes,omitempty"`
	AutoRollback           *bool           `json:"auto_rollback,omitempty"`
	SecurityAutoRemediate  *bool           `json:"security_auto_remediate,omitempty"`
	MaxAutoUpdateAttempts  *int            `json:"max_auto_update_attempts,omitempty"`
}

var policyCols = []output.Column{
	{Header: "ID"},
	{Header: "UPDATABLE_TYPE"},
	{Header: "UPDATABLE_ID"},
	{Header: "ENABLED"},
	{Header: "SCOPE"},
	{Header: "ALLOW_PRERELEASE"},
	{Header: "MIN_RELEASE_AGE_HOURS"},
	{Header: "CHECK_CADENCE_HOURS"},
	{Header: "MAINTENANCE_WINDOW_START"},
	{Header: "MAINTENANCE_WINDOW_END"},
	{Header: "MAINTENANCE_WINDOW_DAYS"},
	{Header: "HEALTH_TIMEOUT_MINUTES"},
	{Header: "AUTO_ROLLBACK"},
	{Header: "SECURITY_AUTO_REMEDIATE"},
	{Header: "MAX_AUTO_UPDATE_ATTEMPTS"},
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func intVal(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func boolVal(p *bool) string {
	if p == nil {
		return ""
	}
	return strconv.FormatBool(*p)
}

func policyRow(p PackageUpdatePolicy) []string {
	return []string{
		p.ID,
		strVal(p.UpdatableType),
		intVal(p.UpdatableID),
		boolVal(p.Enabled),
		strVal(p.Scope),
		boolVal(p.AllowPrerelease),
		intVal(p.MinReleaseAgeHours),
		intVal(p.CheckCadenceHours),
		strVal(p.MaintenanceWindowStart),
		strVal(p.MaintenanceWindowEnd),
		strings.Join(p.MaintenanceWindowDays, ","),
		intVal(p.HealthTimeoutMinutes),
		boolVal(p.AutoRollback),
		boolVal(p.SecurityAutoRemediate),
		intVal(p.MaxAutoUpdateAttempts),
	}
}

// NewCommand returns the "package-update-policies" cobra.Command with all subcommands attached.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "package-update-policies",
		Short: "Manage package update policies",
	}
	cmd.AddCommand(
		newListCmd(),
		newWriteCmd(true),
		newGetCmd(),
		newWriteCmd(false),
		newDeleteCmd(),
	)
	return cmd
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all package update policies",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client := ctxutil.ClientFrom(cmd.Context())
			renderer := ctxutil.RendererFrom(cmd.Context())
			resources, err := jsonapi.GetAllPages[packageUpdatePolicyAttrs](cmd.Context(), client, "/api/v1/package_update_policies")
			if err != nil {
				return err
			}
			var rows [][]string
			var items []PackageUpdatePolicy
			for _, r := range resources {
				p := policyFromResource(r)
				items = append(items, p)
				rows = append(rows, policyRow(p))
			}
			return renderer.Render(policyCols, rows, httpclient.Envelope[[]PackageUpdatePolicy]{Data: items})
		},
	}
}

// writeOpts holds the option values of create and update.
type writeOpts struct {
	updatableType, scope, windowStart, windowEnd string
	updatableID, minReleaseAge, checkCadence     int
	healthTimeout, maxAttempts                   int
	enabled, allowPrerelease                     bool
	autoRollback, securityAutoRemediate          bool
	windowDays                                   []string
}

func usageErr(format string, a ...any) error {
	return clierror.New(clierror.CodeUsage, fmt.Sprintf(format, a...), "")
}

func checkEnum(option, value string, allowed []string) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return usageErr("invalid --%s %q: must be one of %s", option, value, strings.Join(allowed, ", "))
}

// nullableString encodes a window option: a value is sent as a JSON string, an
// empty value as JSON null (which clears it).
func nullableString(v string) json.RawMessage {
	if v == "" {
		return json.RawMessage("null")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// buildAttrs validates the given options and returns the request attributes
// holding only the options that were set, and whether any was set.
func buildAttrs(cmd *cobra.Command, o *writeOpts) (packageUpdatePolicyWriteAttrs, bool, error) {
	var a packageUpdatePolicyWriteAttrs
	ch := cmd.Flags().Changed
	n := 0
	setInt := func(flag string, v int, dst **int) error {
		if !ch(flag) {
			return nil
		}
		if v < 0 {
			return usageErr("invalid --%s %d: must not be negative", flag, v)
		}
		x := v
		*dst = &x
		n++
		return nil
	}
	setBool := func(flag string, v bool, dst **bool) {
		if ch(flag) {
			x := v
			*dst = &x
			n++
		}
	}
	if ch("updatable-type") {
		if err := checkEnum("updatable-type", o.updatableType, flagmeta.UpdatableTypes); err != nil {
			return a, false, err
		}
		v := o.updatableType
		a.UpdatableType = &v
		n++
	}
	if ch("scope") {
		if err := checkEnum("scope", o.scope, flagmeta.UpdateScopes); err != nil {
			return a, false, err
		}
		v := o.scope
		a.Scope = &v
		n++
	}
	for _, e := range []struct {
		flag string
		v    int
		dst  **int
	}{
		{"updatable-id", o.updatableID, &a.UpdatableID},
		{"min-release-age-hours", o.minReleaseAge, &a.MinReleaseAgeHours},
		{"check-cadence-hours", o.checkCadence, &a.CheckCadenceHours},
		{"health-timeout-minutes", o.healthTimeout, &a.HealthTimeoutMinutes},
		{"max-auto-update-attempts", o.maxAttempts, &a.MaxAutoUpdateAttempts},
	} {
		if err := setInt(e.flag, e.v, e.dst); err != nil {
			return a, false, err
		}
	}
	setBool("enabled", o.enabled, &a.Enabled)
	setBool("allow-prerelease", o.allowPrerelease, &a.AllowPrerelease)
	setBool("auto-rollback", o.autoRollback, &a.AutoRollback)
	setBool("security-auto-remediate", o.securityAutoRemediate, &a.SecurityAutoRemediate)
	if ch("maintenance-window-start") {
		a.MaintenanceWindowStart = nullableString(o.windowStart)
		n++
	}
	if ch("maintenance-window-end") {
		a.MaintenanceWindowEnd = nullableString(o.windowEnd)
		n++
	}
	if ch("maintenance-window-days") {
		d := append([]string{}, o.windowDays...)
		a.MaintenanceWindowDays = &d
		n++
	}
	return a, n > 0, nil
}

func newWriteCmd(create bool) *cobra.Command {
	var o writeOpts
	cmd := &cobra.Command{}
	if create {
		cmd.Use = "create"
		cmd.Short = "Create a package update policy"
		cmd.Long = "Create a package update policy for an organization, project or deployment.\n" +
			"--updatable-type and --updatable-id are required; every other option is sent only when given."
	} else {
		cmd.Use = "update <id>"
		cmd.Short = "Update a package update policy"
		cmd.Long = "Update a package update policy. Only the options you give are sent; at least one is required."
		cmd.Args = cobra.ExactArgs(1)
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		attrs, any, err := buildAttrs(cmd, &o)
		if err != nil {
			return err
		}
		if create {
			if attrs.UpdatableType == nil || attrs.UpdatableID == nil {
				return usageErr("--updatable-type and --updatable-id are required")
			}
		} else if !any {
			return usageErr("at least one option required for update")
		}
		client := ctxutil.ClientFrom(cmd.Context())
		renderer := ctxutil.RendererFrom(cmd.Context())
		gf := ctxutil.GlobalFlagsFrom(cmd.Context())
		body := jsonapi.Wrap(policyResourceType, attrs)
		if gf.DryRun {
			return output.JSONTo(cmd.OutOrStdout(), body)
		}
		var res httpclient.Resource[packageUpdatePolicyAttrs]
		if create {
			res, err = httpclient.PostJSONAPISingle[packageUpdatePolicyAttrs](cmd.Context(), client, "/api/v1/package_update_policies", body)
		} else {
			initialPath := "/api/v1/package_update_policies/" + url.PathEscape(args[0])
			var fetched jsonapi.ResourceWithSelf[packageUpdatePolicyAttrs]
			fetched, err = jsonapi.GetSingle[packageUpdatePolicyAttrs](cmd.Context(), client, initialPath)
			if err != nil {
				return err
			}
			res, err = jsonapi.PatchSingle[packageUpdatePolicyAttrs](cmd.Context(), client, jsonapi.SelfPath(fetched.SelfLink, initialPath), body)
		}
		if err != nil {
			return err
		}
		p := policyFromResource(res)
		return renderer.Render(policyCols, [][]string{policyRow(p)}, httpclient.Envelope[PackageUpdatePolicy]{Data: p})
	}
	f := cmd.Flags()
	f.StringVar(&o.updatableType, "updatable-type", "", "Owner type of the policy: Organization, Project or Deployment")
	f.IntVar(&o.updatableID, "updatable-id", 0, "ID of the owning organization, project or deployment")
	f.BoolVar(&o.enabled, "enabled", false, "Enable automatic package updates (--enabled=false disables)")
	f.StringVar(&o.scope, "scope", "", "Largest version step updated automatically: patch, minor or major")
	f.BoolVar(&o.allowPrerelease, "allow-prerelease", false, "Allow prerelease versions (--allow-prerelease=false forbids)")
	f.IntVar(&o.minReleaseAge, "min-release-age-hours", 0, "Minimum age of a release in hours before it is installed")
	f.IntVar(&o.checkCadence, "check-cadence-hours", 0, "Hours between checks for new releases")
	f.StringVar(&o.windowStart, "maintenance-window-start", "", "Maintenance window start, for example 02:00 (empty string clears it)")
	f.StringVar(&o.windowEnd, "maintenance-window-end", "", "Maintenance window end, for example 04:00 (empty string clears it)")
	f.StringSliceVar(&o.windowDays, "maintenance-window-days", nil, "Maintenance window days, comma separated or repeated")
	f.IntVar(&o.healthTimeout, "health-timeout-minutes", 0, "Minutes to wait for the deployment to become healthy after an update")
	f.BoolVar(&o.autoRollback, "auto-rollback", false, "Roll back automatically when the update is unhealthy (--auto-rollback=false disables)")
	f.BoolVar(&o.securityAutoRemediate, "security-auto-remediate", false, "Update automatically to fix security issues (--security-auto-remediate=false disables)")
	f.IntVar(&o.maxAttempts, "max-auto-update-attempts", 0, "Maximum automatic attempts for one target release before the deployment is blocked")
	flagmeta.MustEnum(cmd, "updatable-type", flagmeta.UpdatableTypes)
	flagmeta.MustEnum(cmd, "scope", flagmeta.UpdateScopes)
	return cmd
}

func newGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Get a package update policy by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client := ctxutil.ClientFrom(cmd.Context())
			renderer := ctxutil.RendererFrom(cmd.Context())
			path := "/api/v1/package_update_policies/" + url.PathEscape(args[0])
			res, err := jsonapi.GetSingle[packageUpdatePolicyAttrs](cmd.Context(), client, path)
			if err != nil {
				return err
			}
			p := policyFromResource(res.Resource)
			return renderer.Render(policyCols, [][]string{policyRow(p)}, httpclient.Envelope[PackageUpdatePolicy]{Data: p})
		},
	}
}

func newDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a package update policy",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client := ctxutil.ClientFrom(cmd.Context())
			gf := ctxutil.GlobalFlagsFrom(cmd.Context())
			if gf.DryRun {
				_, err := cmd.OutOrStdout().Write([]byte("DELETE /api/v1/package_update_policies/" + url.PathEscape(args[0]) + "\n"))
				return err
			}
			initialPath := "/api/v1/package_update_policies/" + url.PathEscape(args[0])
			fetched, err := jsonapi.GetSingle[packageUpdatePolicyAttrs](cmd.Context(), client, initialPath)
			if err != nil {
				return err
			}
			return client.Delete(cmd.Context(), jsonapi.SelfPath(fetched.SelfLink, initialPath))
		},
	}
}
