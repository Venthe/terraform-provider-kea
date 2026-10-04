package dhcp4

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/venthe/terraform-provider-kea/internal/clients"
	"github.com/venthe/terraform-provider-kea/internal/errors"
	"github.com/venthe/terraform-provider-kea/kea/keadhcp4"
)

var _ resource.ResourceWithConfigure = (*GlobalParametersResource)(nil)

const globalParametersID = "dhcp4"

type GlobalParametersModel struct {
	ID                       types.String `tfsdk:"id"`
	DDNSSendUpdates          types.Bool   `tfsdk:"ddns_send_updates"`
	DDNSOverrideClientUpdate types.Bool   `tfsdk:"ddns_override_client_update"`
	DDNSOverrideNoUpdate     types.Bool   `tfsdk:"ddns_override_no_update"`
	DDNSQualifyingSuffix     types.String `tfsdk:"ddns_qualifying_suffix"`
	DDNSReplaceClientName    types.String `tfsdk:"ddns_replace_client_name"`
	DDNSUpdateOnRenew        types.Bool   `tfsdk:"ddns_update_on_renew"`
}

// globalParameter binds a Kea parameter name to its model field.
type globalParameter struct {
	key  string
	bool func(*GlobalParametersModel) *types.Bool
	str  func(*GlobalParametersModel) *types.String
}

var globalParameters = []globalParameter{
	{key: "ddns-send-updates", bool: func(m *GlobalParametersModel) *types.Bool { return &m.DDNSSendUpdates }},
	{key: "ddns-override-client-update", bool: func(m *GlobalParametersModel) *types.Bool { return &m.DDNSOverrideClientUpdate }},
	{key: "ddns-override-no-update", bool: func(m *GlobalParametersModel) *types.Bool { return &m.DDNSOverrideNoUpdate }},
	{key: "ddns-qualifying-suffix", str: func(m *GlobalParametersModel) *types.String { return &m.DDNSQualifyingSuffix }},
	{key: "ddns-replace-client-name", str: func(m *GlobalParametersModel) *types.String { return &m.DDNSReplaceClientName }},
	{key: "ddns-update-on-renew", bool: func(m *GlobalParametersModel) *types.Bool { return &m.DDNSUpdateOnRenew }},
}

// values returns the configured parameters.
func (m *GlobalParametersModel) values() map[string]any {
	out := map[string]any{}
	for _, p := range globalParameters {
		switch {
		case p.bool != nil:
			if v := *p.bool(m); !v.IsNull() && !v.IsUnknown() {
				out[p.key] = v.ValueBool()
			}
		case p.str != nil:
			if v := *p.str(m); !v.IsNull() && !v.IsUnknown() {
				out[p.key] = v.ValueString()
			}
		}
	}
	return out
}

// fromAPI refreshes only the parameters that are managed, so unmanaged server settings never cause drift.
func (m *GlobalParametersModel) fromAPI(dhcp4 map[string]json.RawMessage) error {
	for _, p := range globalParameters {
		raw, present := dhcp4[p.key]

		switch {
		case p.bool != nil:
			field := p.bool(m)
			if field.IsNull() {
				continue
			}
			if !present {
				*field = types.BoolNull()
				continue
			}
			var v bool
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			*field = types.BoolValue(v)
		case p.str != nil:
			field := p.str(m)
			if field.IsNull() {
				continue
			}
			if !present {
				*field = types.StringNull()
				continue
			}
			var v string
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			*field = types.StringValue(v)
		}
	}
	return nil
}

type GlobalParametersResource struct {
	client *keadhcp4.Client
}

func (r *GlobalParametersResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dhcp4_global_parameters"
}

func (r *GlobalParametersResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages global DHCPv4 parameters of the Kea DHCP server. " +
			"Only the parameters set here are managed; destroying the resource removes them from the configuration. " +
			"Each change reads the running configuration, applies it with `config-set` and persists it with `config-write`, " +
			"which rewrites the server's configuration file. Use a single instance of this resource per server.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Always `dhcp4`.",
			},
			"ddns_send_updates": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable sending DNS update requests to `kea-dhcp-ddns` (`ddns-send-updates`).",
			},
			"ddns_override_client_update": schema.BoolAttribute{
				Optional:    true,
				Description: "Perform DNS updates even if the client asks not to (`ddns-override-client-update`).",
			},
			"ddns_override_no_update": schema.BoolAttribute{
				Optional:    true,
				Description: "Perform DNS updates even if the client requests no updates (`ddns-override-no-update`).",
			},
			"ddns_qualifying_suffix": schema.StringAttribute{
				Optional:    true,
				Description: "Suffix appended to partial client names, including the trailing dot (`ddns-qualifying-suffix`).",
			},
			"ddns_replace_client_name": schema.StringAttribute{
				Optional:    true,
				Description: "Whether the server replaces the client-supplied name: `never`, `always`, `when-present` or `when-not-present` (`ddns-replace-client-name`).",
				Validators: []validator.String{
					stringvalidator.OneOf("never", "always", "when-present", "when-not-present"),
				},
			},
			"ddns_update_on_renew": schema.BoolAttribute{
				Optional:    true,
				Description: "Send DNS updates when a lease is renewed (`ddns-update-on-renew`).",
			},
		},
	}
}

func (r *GlobalParametersResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	keaClients, ok := req.ProviderData.(clients.KeaClients)
	if !ok {
		resp.Diagnostics.Append(errors.NewProviderDataTypeError(req.ProviderData))
		return
	}

	if keaClients.DHCP4 == nil {
		resp.Diagnostics.Append(errors.NewUnconfiguredClientError("dhcp4"))
		return
	}

	r.client = keaClients.DHCP4
}

func (r *GlobalParametersResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan GlobalParametersModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.SetGlobalParameters(ctx, plan.values(), nil); err != nil {
		resp.Diagnostics.AddError("Error Setting Global Parameters", err.Error())
		return
	}

	plan.ID = types.StringValue(globalParametersID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *GlobalParametersResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GlobalParametersModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dhcp4, err := r.client.GetGlobalParameters(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Global Parameters", err.Error())
		return
	}

	if err := data.fromAPI(dhcp4); err != nil {
		resp.Diagnostics.AddError("Error Reading Global Parameters", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GlobalParametersResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state GlobalParametersModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planned := plan.values()
	var remove []string
	for key := range state.values() {
		if _, kept := planned[key]; !kept {
			remove = append(remove, key)
		}
	}

	if err := r.client.SetGlobalParameters(ctx, planned, remove); err != nil {
		resp.Diagnostics.AddError("Error Updating Global Parameters", err.Error())
		return
	}

	plan.ID = types.StringValue(globalParametersID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *GlobalParametersResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state GlobalParametersModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var remove []string
	for key := range state.values() {
		remove = append(remove, key)
	}

	if err := r.client.SetGlobalParameters(ctx, nil, remove); err != nil {
		resp.Diagnostics.AddError("Error Deleting Global Parameters", err.Error())
	}
}
