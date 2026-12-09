package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tknika/terraform-provider-isardvdi/internal/client"
)

var (
	_ resource.Resource                = &mediaResource{}
	_ resource.ResourceWithConfigure   = &mediaResource{}
	_ resource.ResourceWithImportState = &mediaResource{}
)

func NewMediaResource() resource.Resource {
	return &mediaResource{}
}

type mediaResource struct {
	client *client.Client
}

type mediaResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	URL         types.String `tfsdk:"url"`
	Kind        types.String `tfsdk:"kind"`
	Allowed     types.Object `tfsdk:"allowed"`
}

func (r *mediaResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_media"
}

func (r *mediaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Gestiona un media (ISO, disk image, etc.) en Isard VDI. Los medias son archivos que se descargan de URLs especificadas.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identificador único del media",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nombre del media (máximo 50 caracteres)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Descripción del media (máximo 255 caracteres). La API no permite cambiarla: modificarla recrea el media.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "URL HTTPS del archivo a descargar. Debe ser una URL válida y accesible",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"kind": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Tipo de media: `iso` (imagen ISO), `floppy` (imagen de disquete) o `qcow2` (imagen de disco)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("iso", "floppy", "qcow2"),
				},
			},
			"allowed": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Quién puede usar el media, además del propietario. En cada lista: sin definir = nadie, `[]` = todos, con valores = solo esos. Sin el bloque, solo el propietario. Los grupos y usuarios se pueden cambiar sin recrear el media; roles y categorías no (la API no lo permite) y cambiarlos recrea el media.",
				Attributes: map[string]schema.Attribute{
					"roles": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de roles permitidos. Cambiarla recrea el media.",
						PlanModifiers: []planmodifier.List{
							listplanmodifier.RequiresReplace(),
						},
					},
					"categories": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de categorías permitidas. Cambiarla recrea el media.",
						PlanModifiers: []planmodifier.List{
							listplanmodifier.RequiresReplace(),
						},
					},
					"groups": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de grupos permitidos",
					},
					"users": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de usuarios permitidos",
					},
				},
			},
		},
	}
}

func (r *mediaResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

var mediaAllowedKeys = []string{"roles", "categories", "groups", "users"}

var mediaAllowedAttrTypes = map[string]attr.Type{
	"roles":      types.ListType{ElemType: types.StringType},
	"categories": types.ListType{ElemType: types.StringType},
	"groups":     types.ListType{ElemType: types.StringType},
	"users":      types.ListType{ElemType: types.StringType},
}

// mediaAllowedToAPI convierte el bloque allowed al formato de Isard: una
// lista sin definir es false (nadie), [] es todos y una lista con valores
// restringe a esos ids. Devuelve nil si el bloque no está definido.
func mediaAllowedToAPI(ctx context.Context, obj types.Object, diags *diag.Diagnostics) map[string]interface{} {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}
	out := map[string]interface{}{}
	attrs := obj.Attributes()
	for _, k := range mediaAllowedKeys {
		l, ok := attrs[k].(types.List)
		if !ok || l.IsNull() || l.IsUnknown() {
			out[k] = false
			continue
		}
		vals := []string{}
		diags.Append(l.ElementsAs(ctx, &vals, false)...)
		out[k] = vals
	}
	return out
}

// mediaAllowedFromAPI construye el bloque allowed a partir de lo que devuelve
// Isard. Si el usuario no definió el bloque se deja null.
func mediaAllowedFromAPI(ctx context.Context, current types.Object, api map[string]interface{}, diags *diag.Diagnostics) types.Object {
	if current.IsNull() {
		return current
	}
	attrs := map[string]attr.Value{}
	for _, k := range mediaAllowedKeys {
		items, ok := api[k].([]interface{})
		if !ok {
			attrs[k] = types.ListNull(types.StringType)
			continue
		}
		vals := make([]string, 0, len(items))
		for _, it := range items {
			if s, ok := it.(string); ok {
				vals = append(vals, s)
			}
		}
		l, d := types.ListValueFrom(ctx, types.StringType, vals)
		diags.Append(d...)
		attrs[k] = l
	}
	obj, d := types.ObjectValue(mediaAllowedAttrTypes, attrs)
	diags.Append(d...)
	return obj
}

func (r *mediaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan mediaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	allowed := mediaAllowedToAPI(ctx, plan.Allowed, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	mediaID, err := r.client.CreateMedia(
		plan.Name.ValueString(),
		plan.Description.ValueString(),
		plan.URL.ValueString(),
		plan.Kind.ValueString(),
		allowed,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creando el media",
			fmt.Sprintf("No se pudo crear el media: %s", err.Error()),
		)
		return
	}

	plan.ID = types.StringValue(mediaID)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Esperar a que termine la descarga: hasta entonces Isard no deja adjuntar
	// el media a desktops ni deployments. Si falla, el media queda en el
	// estado y Terraform lo marca para recrear.
	if err := r.client.WaitForMediaDownloaded(mediaID, mediaDownloadTimeout); err != nil {
		resp.Diagnostics.AddError(
			"Error descargando el media",
			fmt.Sprintf("El media %s se creó pero su descarga no terminó: %s", mediaID, err.Error()),
		)
	}
}

// mediaDownloadTimeout es lo máximo que se espera a que Isard descargue un media.
const mediaDownloadTimeout = 60 * time.Minute

func (r *mediaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mediaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	media, err := r.client.GetMedia(state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error leyendo el media",
			fmt.Sprintf("No se pudo leer el media (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// Un media borrado puede seguir visible un tiempo con estos estados
	if media.Status == "deleted" || media.Status == "Deleting" {
		resp.State.RemoveResource(ctx)
		return
	}

	state.Name = types.StringValue(media.Name)
	if !state.Description.IsNull() || media.Description != "" {
		state.Description = types.StringValue(media.Description)
	}
	state.Kind = types.StringValue(media.Kind)
	// La API v4 no devuelve la URL de un media: se conserva la del estado
	state.Allowed = mediaAllowedFromAPI(ctx, state.Allowed, media.Allowed, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *mediaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state mediaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// name, description, url, kind, roles y categories fuerzan la recreación:
	// lo único que la API v4 permite cambiar son los grupos y usuarios.
	if !plan.Allowed.Equal(state.Allowed) {
		allowed := mediaAllowedToAPI(ctx, plan.Allowed, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		var groups, users interface{} = false, false
		if allowed != nil {
			groups, users = allowed["groups"], allowed["users"]
		}
		if err := r.client.UpdateMediaAllowed(state.ID.ValueString(), groups, users); err != nil {
			resp.Diagnostics.AddError(
				"Error actualizando el media",
				fmt.Sprintf("No se pudieron actualizar los permisos del media (ID: %s): %s", state.ID.ValueString(), err.Error()),
			)
			return
		}
	}

	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *mediaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mediaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteMedia(state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError(
			"Error eliminando el media",
			fmt.Sprintf("No se pudo eliminar el media (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
	}
}

func (r *mediaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
