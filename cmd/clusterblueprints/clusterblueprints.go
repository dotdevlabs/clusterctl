// Package clusterblueprints implements the "cluster-blueprints" command group.
package clusterblueprints

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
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

const (
	resourceType = "cluster_blueprints"
	basePath     = "/api/v1/cluster_blueprints"
)

// blueprintAttrs is the response shape. The types of node_pools, addons and
// flux_controller_cpu_request are not constrained by the CLI: values are passed
// through unchanged and the server stays authoritative.
type blueprintAttrs struct {
	Name                     string          `json:"name"`
	Description              *string         `json:"description"`
	BlueprintType            string          `json:"blueprint_type"`
	Region                   *string         `json:"region"`
	NodePools                json.RawMessage `json:"node_pools"`
	Addons                   json.RawMessage `json:"addons"`
	FluxControllerCPURequest json.RawMessage `json:"flux_controller_cpu_request"`
	DefaultForVirtual        bool            `json:"default_for_virtual_clusters"`
	VclusterDefaultValues    json.RawMessage `json:"vcluster_default_values"`
}

// ClusterBlueprint is the stable CLI output type.
type ClusterBlueprint struct {
	ID                       string          `json:"id"`
	Name                     string          `json:"name"`
	Description              *string         `json:"description"`
	BlueprintType            string          `json:"blueprint_type"`
	Region                   *string         `json:"region"`
	NodePools                json.RawMessage `json:"node_pools"`
	Addons                   json.RawMessage `json:"addons"`
	FluxControllerCPURequest json.RawMessage `json:"flux_controller_cpu_request"`
	DefaultForVirtual        bool            `json:"default_for_virtual_clusters"`
	VclusterDefaultValues    json.RawMessage `json:"vcluster_default_values"`
}

// requestAttrs is the create/update body; nil/zero-pointer fields are omitted.
type requestAttrs struct {
	Name                     *string         `json:"name,omitempty"`
	Description              *string         `json:"description,omitempty"`
	BlueprintType            *string         `json:"blueprint_type,omitempty"`
	Region                   *string         `json:"region,omitempty"`
	NodePools                json.RawMessage `json:"node_pools,omitempty"`
	Addons                   json.RawMessage `json:"addons,omitempty"`
	FluxControllerCPURequest *string         `json:"flux_controller_cpu_request,omitempty"`
	DefaultForVirtual        *bool           `json:"default_for_virtual_clusters,omitempty"`
	VclusterDefaultValues    json.RawMessage `json:"vcluster_default_values,omitempty"`
}

var cols = []output.Column{
	{Header: "ID"}, {Header: "NAME"}, {Header: "TYPE"}, {Header: "REGION"}, {Header: "DEFAULT"},
}

func fromResource(r httpclient.Resource[blueprintAttrs]) ClusterBlueprint {
	a := r.Attributes
	return ClusterBlueprint{
		ID: r.ID, Name: a.Name, Description: a.Description, BlueprintType: a.BlueprintType,
		Region: a.Region, NodePools: a.NodePools, Addons: a.Addons,
		FluxControllerCPURequest: a.FluxControllerCPURequest,
		DefaultForVirtual:        a.DefaultForVirtual, VclusterDefaultValues: a.VclusterDefaultValues,
	}
}

func row(b ClusterBlueprint) []string {
	region := ""
	if b.Region != nil {
		region = *b.Region
	}
	return []string{b.ID, b.Name, b.BlueprintType, region, strconv.FormatBool(b.DefaultForVirtual)}
}

func compact(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

// parseJSONOption validates a JSON option value (inline or @file) and its top
// level type ('{' for objects, '[' for arrays). It never touches the network.
func parseJSONOption(option, value string, open byte, kind string) (json.RawMessage, error) {
	raw := []byte(value)
	if strings.HasPrefix(strings.TrimSpace(value), "@") {
		path := strings.TrimSpace(value)[1:]
		b, err := os.ReadFile(path) //nolint:gosec // path is an operator-supplied option
		if err != nil {
			return nil, clierror.New(clierror.CodeUsage, fmt.Sprintf("--%s: cannot read file %q: %v", option, path, err), "")
		}
		raw = b
	}
	raw = bytes.TrimSpace(raw)
	if !json.Valid(raw) {
		return nil, clierror.New(clierror.CodeUsage, fmt.Sprintf("--%s must be valid JSON (a JSON %s)", option, kind), "")
	}
	if raw[0] != open {
		return nil, clierror.New(clierror.CodeUsage, fmt.Sprintf("--%s must be a JSON %s", option, kind), "")
	}
	return json.RawMessage(raw), nil
}

// NewCommand returns the "cluster-blueprints" command.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cluster-blueprints",
		Aliases: []string{"blueprints"},
		Short:   "Manage cluster blueprints",
	}
	cmd.AddCommand(newListCmd(), newGetCmd(), newWriteCmd(true), newWriteCmd(false))
	return cmd
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List cluster blueprints",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client := ctxutil.ClientFrom(cmd.Context())
			renderer := ctxutil.RendererFrom(cmd.Context())
			resources, err := jsonapi.GetAllPages[blueprintAttrs](cmd.Context(), client, basePath)
			if err != nil {
				return err
			}
			items := []ClusterBlueprint{}
			var rows [][]string
			for _, r := range resources {
				b := fromResource(r)
				items = append(items, b)
				rows = append(rows, row(b))
			}
			return renderer.Render(cols, rows, httpclient.Envelope[[]ClusterBlueprint]{Data: items})
		},
	}
}

func newGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Get a cluster blueprint by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client := ctxutil.ClientFrom(cmd.Context())
			renderer := ctxutil.RendererFrom(cmd.Context())
			res, err := jsonapi.GetSingle[blueprintAttrs](cmd.Context(), client, basePath+"/"+url.PathEscape(args[0]))
			if err != nil {
				return err
			}
			b := fromResource(res.Resource)
			desc := ""
			if b.Description != nil {
				desc = *b.Description
			}
			cpu := ""
			if len(b.FluxControllerCPURequest) > 0 && string(b.FluxControllerCPURequest) != "null" {
				cpu = compact(b.FluxControllerCPURequest)
			}
			full := append(append([]output.Column{}, cols...),
				output.Column{Header: "DESCRIPTION"}, output.Column{Header: "FLUX CPU REQUEST"},
				output.Column{Header: "NODE POOLS"}, output.Column{Header: "ADDONS"},
				output.Column{Header: "VCLUSTER DEFAULT VALUES"})
			r := append(row(b), desc, cpu, compact(b.NodePools), compact(b.Addons), compact(b.VclusterDefaultValues))
			return renderer.Render(full, [][]string{r}, httpclient.Envelope[ClusterBlueprint]{Data: b})
		},
	}
}

func newWriteCmd(create bool) *cobra.Command {
	var name, description, blueprintType, region, nodePools, addons, fluxCPU, vclusterValues string
	var defaultForVirtual, clearValues bool
	use, short := "update <id>", "Update a cluster blueprint; options not given are left unchanged"
	args := cobra.ExactArgs(1)
	if create {
		use, short, args = "create", "Create a cluster blueprint", cobra.NoArgs
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(cmd *cobra.Command, posArgs []string) error {
			f := cmd.Flags()
			attrs := requestAttrs{}
			if f.Changed("name") {
				attrs.Name = &name
			}
			if f.Changed("description") {
				attrs.Description = &description
			}
			if f.Changed("blueprint-type") {
				attrs.BlueprintType = &blueprintType
			}
			if f.Changed("region") {
				attrs.Region = &region
			}
			if f.Changed("flux-controller-cpu-request") {
				attrs.FluxControllerCPURequest = &fluxCPU
			}
			if f.Changed("default-for-virtual-clusters") {
				attrs.DefaultForVirtual = &defaultForVirtual
			}
			var err error
			if f.Changed("node-pools") {
				if attrs.NodePools, err = parseJSONOption("node-pools", nodePools, '[', "array"); err != nil {
					return err
				}
			}
			if f.Changed("addons") {
				if attrs.Addons, err = parseJSONOption("addons", addons, '[', "array"); err != nil {
					return err
				}
			}
			if f.Changed("vcluster-default-values") {
				if clearValues {
					return clierror.New(clierror.CodeUsage, "--vcluster-default-values and --clear-vcluster-default-values are mutually exclusive", "")
				}
				if attrs.VclusterDefaultValues, err = parseJSONOption("vcluster-default-values", vclusterValues, '{', "object"); err != nil {
					return err
				}
			}
			if clearValues {
				attrs.VclusterDefaultValues = json.RawMessage("{}")
			}
			if create && (!f.Changed("name") || !f.Changed("blueprint-type")) {
				return clierror.New(clierror.CodeUsage, "--name and --blueprint-type are required", "")
			}
			if !create && f.NFlag() == 0 {
				return clierror.New(clierror.CodeUsage, "at least one option required for update", "")
			}

			client := ctxutil.ClientFrom(cmd.Context())
			renderer := ctxutil.RendererFrom(cmd.Context())
			gf := ctxutil.GlobalFlagsFrom(cmd.Context())
			body := jsonapi.Wrap(resourceType, attrs)
			if gf.DryRun {
				return output.JSONTo(cmd.OutOrStdout(), body)
			}
			var res httpclient.Resource[blueprintAttrs]
			if create {
				res, err = httpclient.PostJSONAPISingle[blueprintAttrs](cmd.Context(), client, basePath, body)
			} else {
				res, err = jsonapi.PatchSingle[blueprintAttrs](cmd.Context(), client, basePath+"/"+url.PathEscape(posArgs[0]), body)
			}
			if err != nil {
				return err
			}
			b := fromResource(res)
			return renderer.Render(cols, [][]string{row(b)}, httpclient.Envelope[ClusterBlueprint]{Data: b})
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "Blueprint name"+map[bool]string{true: " (required)", false: ""}[create])
	f.StringVar(&description, "description", "", "Blueprint description")
	f.StringVar(&blueprintType, "blueprint-type", "", "Blueprint type (managed|virtual)"+map[bool]string{true: " (required)", false: ""}[create])
	flagmeta.MustEnum(cmd, "blueprint-type", flagmeta.BlueprintTypes)
	f.StringVar(&region, "region", "", "Region")
	f.StringVar(&nodePools, "node-pools", "", "Node pools as a JSON array or @file")
	flagmeta.MustSchema(cmd, "node-pools", flagmeta.AnyArraySchema)
	f.StringVar(&addons, "addons", "", "Addons as a JSON array or @file")
	flagmeta.MustSchema(cmd, "addons", flagmeta.AnyArraySchema)
	f.StringVar(&fluxCPU, "flux-controller-cpu-request", "", "Flux controller CPU request (e.g. 100m)")
	f.BoolVar(&defaultForVirtual, "default-for-virtual-clusters", false, "Mark as the organization's default for virtual clusters (virtual blueprints only; --default-for-virtual-clusters=false unmarks)")
	f.StringVar(&vclusterValues, "vcluster-default-values", "", "Helm values for new vCluster deployments as a JSON object or @file")
	flagmeta.MustSchema(cmd, "vcluster-default-values", flagmeta.AnyMapSchema)
	if !create {
		f.BoolVar(&clearValues, "clear-vcluster-default-values", false, "Clear vcluster_default_values (sends an empty object)")
	}
	return cmd
}
