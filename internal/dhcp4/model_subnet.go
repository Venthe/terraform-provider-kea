package dhcp4

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/venthe/terraform-provider-kea/kea/keadhcp4"
)

type SubnetModel struct {
	ID         types.Int64  `tfsdk:"id"`
	Subnet     types.String `tfsdk:"subnet"`
	Pools      types.Set    `tfsdk:"pools"`
	OptionData types.Set    `tfsdk:"option_data"`
}

func (m *SubnetModel) ToAPI(ctx context.Context) (keadhcp4.SubnetConfig, diag.Diagnostics) {
	var diags diag.Diagnostics

	subnet := keadhcp4.SubnetConfig{
		ID:     uint32(m.ID.ValueInt64()),
		Subnet: m.Subnet.ValueString(),
	}

	if !m.Pools.IsNull() && !m.Pools.IsUnknown() {
		var pools []string
		diags.Append(m.Pools.ElementsAs(ctx, &pools, false)...)
		for _, p := range pools {
			subnet.Pools = append(subnet.Pools, keadhcp4.Pool{Pool: p})
		}
	}

	if !m.OptionData.IsNull() && !m.OptionData.IsUnknown() {
		var optionDataModels []OptionDataModel
		diags.Append(m.OptionData.ElementsAs(ctx, &optionDataModels, false)...)

		for _, od := range optionDataModels {
			option, d := od.ToAPI(ctx)
			diags.Append(d...)
			subnet.OptionData = append(subnet.OptionData, option)
		}
	}

	return subnet, diags
}

func (m *SubnetModel) FromAPI(ctx context.Context, s *keadhcp4.SubnetConfig) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.Int64Value(int64(s.ID))
	m.Subnet = types.StringValue(s.Subnet)

	// Kea reformats pools (e.g. "a-b" becomes "a - b"); keep the configured spelling when it only differs by whitespace.
	configured := map[string]string{}
	if !m.Pools.IsNull() && !m.Pools.IsUnknown() {
		var pools []string
		diags.Append(m.Pools.ElementsAs(ctx, &pools, false)...)
		for _, p := range pools {
			configured[stripSpaces(p)] = p
		}
	}

	if len(s.Pools) > 0 {
		pools := make([]string, 0, len(s.Pools))
		for _, p := range s.Pools {
			key := stripSpaces(p.Pool)
			if original, ok := configured[key]; ok {
				pools = append(pools, original)
			} else {
				pools = append(pools, key)
			}
		}
		list, d := types.SetValueFrom(ctx, types.StringType, pools)
		diags.Append(d...)
		m.Pools = list
	} else {
		m.Pools = types.SetNull(types.StringType)
	}

	if len(s.OptionData) > 0 {
		var optionDataModels []OptionDataModel
		for _, od := range s.OptionData {
			var odModel OptionDataModel
			diags.Append(odModel.FromAPI(ctx, &od)...)
			optionDataModels = append(optionDataModels, odModel)
		}
		set, d := types.SetValueFrom(ctx, m.OptionData.ElementType(ctx), optionDataModels)
		diags.Append(d...)
		m.OptionData = set
	} else {
		m.OptionData = types.SetNull(m.OptionData.ElementType(ctx))
	}

	return diags
}

func stripSpaces(s string) string {
	return strings.ReplaceAll(s, " ", "")
}
