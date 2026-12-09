package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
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
	Viewers            types.Set     `tfsdk:"viewers"`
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
				MarkdownDescription: "ID de la plantilla a utilizar para crear el desktop. Cambiarlo recrea el desktop.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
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
			"viewers": schema.SetAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de viewers habilitados (ej: ['browser_vnc', 'file_spice', 'file_rdpgw', 'browser_rdp']). Si no se especifica, se usan los del template. El orden no importa.",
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

// stringList lee una lista de strings del plan. Devuelve nil si es null o
// desconocida (no se envía a Isard).
func stringList(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	out := []string{}
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

// stringSet lee un set de strings del plan. Devuelve nil si es null o
// desconocido (no se envía a Isard).
func stringSet(ctx context.Context, s types.Set, diags *diag.Diagnostics) []string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	out := []string{}
	diags.Append(s.ElementsAs(ctx, &out, false)...)
	return out
}

// listFromAPI devuelve el valor a guardar en el estado para una lista
// opcional: si el usuario no la configuró (null) se deja null; si no, se usa
// lo que devuelve Isard.
func listFromAPI(ctx context.Context, current types.List, api []string, diags *diag.Diagnostics) types.List {
	if current.IsNull() {
		return current
	}
	v, d := types.ListValueFrom(ctx, types.StringType, api)
	diags.Append(d...)
	return v
}

// setFromAPI es como listFromAPI para atributos sin orden.
func setFromAPI(ctx context.Context, current types.Set, api []string, diags *diag.Diagnostics) types.Set {
	if current.IsNull() {
		return current
	}
	v, d := types.SetValueFrom(ctx, types.StringType, api)
	diags.Append(d...)
	return v
}

// applyDesktop copia en el modelo los valores reales del desktop.
func applyDesktop(ctx context.Context, m *vmResourceModel, d *client.Desktop, diags *diag.Diagnostics) {
	m.Name = types.StringValue(d.Name)
	m.Description = types.StringValue(d.Description)
	m.VCPUs = types.Int64Value(d.VCPUs)
	m.Memory = types.Float64Value(d.Memory)
	m.NetworkInterfaces = listFromAPI(ctx, m.NetworkInterfaces, d.Interfaces, diags)
	m.ISOs = listFromAPI(ctx, m.ISOs, d.ISOs, diags)
	m.Floppies = listFromAPI(ctx, m.Floppies, d.Floppies, diags)
	m.Viewers = setFromAPI(ctx, m.Viewers, d.Viewers, diags)
}

// Create creates a new resource.
func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	spec := client.DesktopSpec{
		Name:       &name,
		Interfaces: stringList(ctx, plan.NetworkInterfaces, &resp.Diagnostics),
		ISOs:       stringList(ctx, plan.ISOs, &resp.Diagnostics),
		Floppies:   stringList(ctx, plan.Floppies, &resp.Diagnostics),
		Viewers:    stringSet(ctx, plan.Viewers, &resp.Diagnostics),
	}
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		d := plan.Description.ValueString()
		spec.Description = &d
	}
	if !plan.VCPUs.IsNull() && !plan.VCPUs.IsUnknown() {
		v := plan.VCPUs.ValueInt64()
		spec.VCPUs = &v
	}
	if !plan.Memory.IsNull() && !plan.Memory.IsUnknown() {
		m := plan.Memory.ValueFloat64()
		spec.Memory = &m
	}
	if resp.Diagnostics.HasError() {
		return
	}

	desktopID, err := r.client.CreatePersistentDesktop(plan.TemplateID.ValueString(), spec)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creando el persistent desktop",
			fmt.Sprintf("No se pudo crear el desktop: %s", err.Error()),
		)
		return
	}
	plan.ID = types.StringValue(desktopID)

	// Guardar el id ya, para que si falla la lectura el desktop no quede
	// huérfano fuera del estado de Terraform.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), plan.ID)...)

	// vcpus, memory y description son Optional+Computed: si no se
	// especificaron hay que resolverlos con los valores reales del desktop
	// (heredados del template).
	desktop, err := r.client.GetDesktop(desktopID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error leyendo el desktop creado",
			fmt.Sprintf("El desktop %s se creó pero no se pudo leer: %s", desktopID, err.Error()),
		)
		return
	}
	applyDesktop(ctx, &plan, desktop, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	desktop, err := r.client.GetDesktop(state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error leyendo el desktop",
			fmt.Sprintf("No se pudo leer el desktop (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// La API v4 no devuelve el template de origen: template_id se conserva
	// del estado.
	applyDesktop(ctx, &state, desktop, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Enviar solo lo que cambia. Una lista que pasa a null no se envía: Isard
	// mantiene la configuración actual.
	var spec client.DesktopSpec
	changed := false
	if !plan.Name.Equal(state.Name) {
		v := plan.Name.ValueString()
		spec.Name, changed = &v, true
	}
	if !plan.Description.IsUnknown() && !plan.Description.Equal(state.Description) {
		v := plan.Description.ValueString()
		spec.Description, changed = &v, true
	}
	if !plan.VCPUs.IsUnknown() && !plan.VCPUs.Equal(state.VCPUs) {
		v := plan.VCPUs.ValueInt64()
		spec.VCPUs, changed = &v, true
	}
	if !plan.Memory.IsUnknown() && !plan.Memory.Equal(state.Memory) {
		v := plan.Memory.ValueFloat64()
		spec.Memory, changed = &v, true
	}
	if !plan.NetworkInterfaces.IsNull() && !plan.NetworkInterfaces.Equal(state.NetworkInterfaces) {
		spec.Interfaces, changed = stringList(ctx, plan.NetworkInterfaces, &resp.Diagnostics), true
	}
	if !plan.ISOs.IsNull() && !plan.ISOs.Equal(state.ISOs) {
		spec.ISOs, changed = stringList(ctx, plan.ISOs, &resp.Diagnostics), true
	}
	if !plan.Floppies.IsNull() && !plan.Floppies.Equal(state.Floppies) {
		spec.Floppies, changed = stringList(ctx, plan.Floppies, &resp.Diagnostics), true
	}
	if !plan.Viewers.IsNull() && !plan.Viewers.Equal(state.Viewers) {
		spec.Viewers, changed = stringSet(ctx, plan.Viewers, &resp.Diagnostics), true
	}
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if changed {
		status, err := r.client.GetDesktopStatus(id)
		if err != nil {
			resp.Diagnostics.AddError("Error leyendo el estado del desktop", err.Error())
			return
		}
		if !client.IsDesktopStopped(status) {
			resp.Diagnostics.AddError(
				"El desktop no está parado",
				fmt.Sprintf("Isard solo permite modificar un desktop parado y el desktop %s está en estado %q. Apágalo y vuelve a aplicar.", id, status),
			)
			return
		}
		if err := r.client.EditDesktop(id, spec); err != nil {
			resp.Diagnostics.AddError(
				"Error modificando el desktop",
				fmt.Sprintf("No se pudo modificar el desktop (ID: %s): %s", id, err.Error()),
			)
			return
		}
	}

	desktop, err := r.client.GetDesktop(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error leyendo el desktop modificado",
			fmt.Sprintf("No se pudo leer el desktop (ID: %s): %s", id, err.Error()),
		)
		return
	}
	plan.ID = state.ID
	applyDesktop(ctx, &plan, desktop, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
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
			// Esperar a que la VM se detenga completamente
			err = r.client.WaitForDesktopStopped(state.ID.ValueString(), 60)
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
