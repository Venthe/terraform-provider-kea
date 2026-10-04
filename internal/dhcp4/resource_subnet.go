package dhcp4

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/venthe/terraform-provider-kea/internal/clients"
	"github.com/venthe/terraform-provider-kea/internal/errors"
	"github.com/venthe/terraform-provider-kea/kea/keadhcp4"
)

var _ resource.ResourceWithConfigure = (*SubnetResource)(nil)
var _ resource.ResourceWithImportState = (*SubnetResource)(nil)

type SubnetResource struct {
	client *keadhcp4.Client
}

func (r *SubnetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dhcp4_subnet"
}

func (r *SubnetResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a DHCPv4 subnet in the Kea DHCP server. " +
			"A subnet that already exists with the same `id` is replaced. " +
			"Every change is persisted with `config-write`, which rewrites the server's configuration file.\n\n" +
			"**Important:** Requires the `subnet_cmds` hook library. " +
			"Settings not exposed by this resource are reset to their defaults when the subnet is created or updated.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "Subnet ID. Changing it replaces the subnet.",
				Required:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, math.MaxUint32-1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"subnet": schema.StringAttribute{
				Description: "Subnet prefix in CIDR notation, e.g. `192.0.2.0/24`.",
				Required:    true,
			},
			"pools": schema.SetAttribute{
				Description: "Address pools as `first-last` ranges. Order does not matter.",
				Optional:    true,
				ElementType: types.StringType,
			},
		},
		Blocks: map[string]schema.Block{
			"option_data": optionDataBlock(ctx),
		},
	}
}

func (r *SubnetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SubnetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil || id < 1 || id >= math.MaxUint32 {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Expected a subnet ID, got %q", req.ID))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func (r *SubnetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SubnetModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.apply(ctx, &data, &resp.Diagnostics, "Creating")
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SubnetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SubnetModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	subnet, err := r.client.GetSubnet(ctx, uint32(data.ID.ValueInt64()))
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Subnet", err.Error())
		return
	}

	if subnet == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(data.FromAPI(ctx, subnet)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SubnetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data SubnetModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.apply(ctx, &data, &resp.Diagnostics, "Updating")
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SubnetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SubnetModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteSubnet(ctx, uint32(data.ID.ValueInt64())); err != nil {
		resp.Diagnostics.AddError("Error Deleting Subnet", err.Error())
	}
}

func (r *SubnetResource) apply(ctx context.Context, data *SubnetModel, diags *diag.Diagnostics, action string) {
	subnet, d := data.ToAPI(ctx)
	diags.Append(d...)
	if diags.HasError() {
		return
	}

	if err := r.client.SetSubnet(ctx, subnet); err != nil {
		diags.AddError("Error "+action+" Subnet", err.Error())
		return
	}

	stored, err := r.client.GetSubnet(ctx, subnet.ID)
	if err != nil {
		diags.AddError("Error Reading Subnet", err.Error())
		return
	}

	if stored == nil {
		diags.AddError("Error Reading Subnet", "Subnet not found after writing it")
		return
	}

	diags.Append(data.FromAPI(ctx, stored)...)
}

// optionDataBlock reuses the option_data schema of the reservation resource.
func optionDataBlock(ctx context.Context) schema.Block {
	var resp resource.SchemaResponse
	(&ReservationResource{}).Schema(ctx, resource.SchemaRequest{}, &resp)
	return resp.Schema.Blocks["option_data"]
}
