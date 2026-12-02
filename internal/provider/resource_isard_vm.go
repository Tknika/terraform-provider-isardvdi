package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tknika/terraform-provider-isardvdi/internal/client"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource              = &vmResource{}
	_ resource.ResourceWithConfigure = &vmResource{}
)

// NewVMResource is a helper function to simplify the provider implementation.
func NewVMResource() resource.Resource {
	return &vmResource{}
}

// vmResource is the resource implementation.
type vmResource struct {
	client *client.Client
}

// vmResourceModel maps the resource schema data.
type vmResourceModel struct {
	ID                 types.String  `tfsdk:"id"`
	Name               types.String  `tfsdk:"name"`
	Description        types.String  `tfsdk:"description"`
	TemplateID         types.String  `tfsdk:"template_id"`
	VCPUs              types.Int64   `tfsdk:"vcpus"`
	Memory             types.Float64 `tfsdk:"memory"`
	NetworkInterfaces  types.List    `tfsdk:"network_interfaces"`
	ISOs               types.List    `tfsdk:"isos"`
	Floppies           types.List    `tfsdk:"floppies"`
	Viewers            types.List    `tfsdk:"viewers"`
	ForceStopOnDestroy types.Bool    `tfsdk:"force_stop_on_destroy"`
}

// Metadata returns the resource type name.
func (r *vmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

// Schema defines the schema for the resource.
func (r *vmResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Gestiona un persistent desktop en Isard VDI.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identificador único del desktop",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nombre del desktop (mínimo 4 caracteres, máximo 50)",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Descripción del desktop (máximo 255 caracteres)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"template_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID de la plantilla a utilizar para crear el desktop",
			},
			"vcpus": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "N\u00famero de CPUs virtuales (por defecto usa el del template)",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"memory": schema.Float64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Memoria RAM en GB (por defecto usa la del template)",
				PlanModifiers: []planmodifier.Float64{
					float64planmodifier.UseStateForUnknown(),
				},
			},
			"network_interfaces": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de IDs de interfaces de red a utilizar (por defecto usa las del template)",
			},
			"isos": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de IDs de medios ISO a adjuntar al desktop",
			},
			"floppies": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de IDs de medios floppy a adjuntar al desktop",
			},
			"viewers": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de viewers habilitados (ej: ['browser_vnc', 'file_spice', 'file_rdpgw', 'browser_rdp']). Si no se especifica, se usan los del template.",
			},
			"force_stop_on_destroy": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Si es true, detiene la máquina virtual antes de eliminarla (por defecto: false)",
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *vmResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*client.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

// Create creates a new resource.
func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vmResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Preparar hardware personalizado si se especifica
	var vcpus *int64
	var memory *float64
	var interfaces []string
	var isos []string
	var floppies []string

	if !plan.VCPUs.IsNull() && !plan.VCPUs.IsUnknown() {
		v := plan.VCPUs.ValueInt64()
		vcpus = &v
	}

	if !plan.Memory.IsNull() && !plan.Memory.IsUnknown() {
		m := plan.Memory.ValueFloat64()
		memory = &m
	}

	if !plan.NetworkInterfaces.IsNull() && !plan.NetworkInterfaces.IsUnknown() {
		diags := plan.NetworkInterfaces.ElementsAs(ctx, &interfaces, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !plan.ISOs.IsNull() && !plan.ISOs.IsUnknown() {
		diags := plan.ISOs.ElementsAs(ctx, &isos, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !plan.Floppies.IsNull() && !plan.Floppies.IsUnknown() {
		diags := plan.Floppies.ElementsAs(ctx, &floppies, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	var viewers []string
	if !plan.Viewers.IsNull() && !plan.Viewers.IsUnknown() {
		diags := plan.Viewers.ElementsAs(ctx, &viewers, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Crear el persistent desktop usando la API
	desktopID, err := r.client.CreatePersistentDesktop(
		plan.Name.ValueString(),
		plan.Description.ValueString(),
		plan.TemplateID.ValueString(),
		vcpus,
		memory,
		interfaces,
		isos,
		floppies,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creando el persistent desktop",
			fmt.Sprintf("No se pudo crear el desktop: %s", err.Error()),
		)
		return
	}

	// Actualizar el plan con el ID devuelto por la API
	plan.ID = types.StringValue(desktopID)

	// vcpus, memory y description son Optional+Computed: si no se especificaron, el plan los
	// deja como desconocidos y hay que resolverlos con los valores reales del
	// desktop (heredados del template), o Terraform rechaza el resultado.
	if plan.VCPUs.IsUnknown() || plan.Memory.IsUnknown() || plan.Description.IsUnknown() {
		desktop, err := r.client.GetDesktop(desktopID)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error leyendo el desktop creado",
				fmt.Sprintf("El desktop %s se creó pero no se pudo leer su hardware: %s", desktopID, err.Error()),
			)
			return
		}
		if plan.VCPUs.IsUnknown() {
			plan.VCPUs = types.Int64Value(desktop.VCPUs)
		}
		if plan.Memory.IsUnknown() {
			plan.Memory = types.Float64Value(desktop.Memory)
		}
		if plan.Description.IsUnknown() {
			plan.Description = types.StringValue(desktop.Description)
		}
	}

	// Escribir el estado
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vmResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Obtener el desktop de la API
	desktop, err := r.client.GetDesktop(state.ID.ValueString())
	if err != nil {
		// Si el desktop no existe (404), eliminarlo del estado
		if err.Error() == "desktop not found" {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error leyendo el desktop",
			fmt.Sprintf("No se pudo leer el desktop (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// Actualizar el estado con los valores de la API
	state.Name = types.StringValue(desktop.Name)
	state.Description = types.StringValue(desktop.Description)
	// /domain/info no siempre incluye create_dict.origin: conservar el valor
	// del estado si la API no devuelve el template
	if desktop.TemplateID != "" {
		state.TemplateID = types.StringValue(desktop.TemplateID)
	}

	// No actualizar hardware - la API devuelve valores del template, no los configurados
	// Mantener los valores del estado de Terraform

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vmResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// 1. Usar r.client para actualizar el recurso
	// err := r.client.UpdateSomething(plan.ID.ValueString(), plan.Name.ValueString())
	// ...

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *vmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vmResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Si force_stop_on_destroy es true, detener la VM primero usando force stop
	if !state.ForceStopOnDestroy.IsNull() && state.ForceStopOnDestroy.ValueBool() {
		// Usar force stop directamente (como hace deployment)
		err := r.client.ForceStopDesktop(state.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddWarning(
				"Advertencia al forzar parada de la máquina virtual",
				fmt.Sprintf("No se pudo forzar parada de la VM (ID: %s): %s. Se procederá con la eliminación.", state.ID.ValueString(), err.Error()),
			)
		} else {
			// Esperar a que la VM se detenga completamente (máximo 10 segundos con force stop)
			err = r.client.WaitForDesktopStopped(state.ID.ValueString(), 10)
			if err != nil {
				resp.Diagnostics.AddWarning(
					"Advertencia al esperar el stop de la VM",
					fmt.Sprintf("Timeout esperando parada forzada de la VM (ID: %s): %s. Se procederá con la eliminación.", state.ID.ValueString(), err.Error()),
				)
			}
		}
	}

	// Eliminar el desktop usando la API
	err := r.client.DeleteDesktop(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error eliminando la máquina virtual",
			fmt.Sprintf("No se pudo eliminar la VM (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// El estado se elimina automáticamente si la función termina sin errores
}
