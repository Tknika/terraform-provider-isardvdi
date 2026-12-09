---
page_title: "isardvdi_vm Resource - terraform-provider-isardvdi"
subcategory: ""
description: |-
  Manages a persistent desktop in Isard VDI.
---

# Resource: isardvdi_vm

Gestiona un desktop persistente en Isard VDI.

## Ejemplo de Uso

### Ejemplo Básico

```hcl
resource "isardvdi_vm" "ejemplo" {
  name        = "mi-desktop"
  description = "Desktop de desarrollo"
  template_id = "60aca659-d627-4f30-a894-52da23c18212"
}
```

### Con Data Source

```hcl
data "isardvdi_templates" "ubuntu" {
  name_filter = "Ubuntu"
}

resource "isardvdi_vm" "desarrollo" {
  name        = "desktop-desarrollo"
  description = "Desktop Ubuntu para desarrollo"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
}
```

### Múltiples Desktops

```hcl
resource "isardvdi_vm" "equipo" {
  count = 3
  
  name        = "desktop-dev-${count.index + 1}"
  description = "Desktop para desarrollador ${count.index + 1}"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
}
```

### Con Hardware Personalizado

```hcl
resource "isardvdi_vm" "potente" {
  name        = "desktop-potente"
  description = "Desktop con recursos aumentados"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  vcpus       = 8
  memory      = 16.0
}
```

### Con Interfaces de Red Personalizadas

```hcl
# Buscar interfaces disponibles
data "isardvdi_network_interfaces" "all" {}

# Crear VM con interfaces específicas
resource "isardvdi_vm" "con_red" {
  name        = "desktop-con-red-custom"
  description = "Desktop con interfaces personalizadas"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  # Importante: Si el template tiene RDP viewers, incluir wireguard
  network_interfaces = [
    "wireguard",
    data.isardvdi_network_interfaces.all.interfaces[0].id
  ]
}
```

### Con Viewers Personalizados

```hcl
resource "isardvdi_vm" "con_viewers" {
  name        = "desktop-con-viewers"
  description = "Desktop con viewers específicos"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  # Especificar qué viewers estarán disponibles
  viewers = [
    "browser_vnc",
    "file_spice",
    "browser_rdp"
  ]
}
```

### Con Force Stop on Destroy

```hcl
resource "isardvdi_vm" "produccion" {
  name        = "desktop-produccion"
  description = "Desktop de producción con stop seguro"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  # Detener la VM antes de eliminarla para evitar pérdida de datos
  force_stop_on_destroy = true
}
```

### Con Medios ISOs Adjuntos

```hcl
# Buscar ISOs disponibles
data "isardvdi_medias" "ubuntu_iso" {
  name_filter = "Ubuntu"
  kind        = "iso"
  status      = "Downloaded"
}

resource "isardvdi_vm" "con_iso" {
  name        = "desktop-con-iso"
  description = "Desktop con ISO adjunto"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  # Adjuntar ISO de Ubuntu
  isos = length(data.isardvdi_medias.ubuntu_iso.medias) > 0 ? [
    data.isardvdi_medias.ubuntu_iso.medias[0].id
  ] : []
}
```

### Con Múltiples ISOs

```hcl
resource "isardvdi_vm" "con_multiples_isos" {
  name        = "desktop-herramientas"
  description = "Desktop con múltiples ISOs de herramientas"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  vcpus  = 4
  memory = 8
  
  # Adjuntar múltiples ISOs
  isos = [
    "iso-instalacion-id",
    "iso-drivers-id",
    "iso-herramientas-id"
  ]
}
```

## Argumentos

Los siguientes argumentos son soportados:

### Requeridos

- `name` - (Requerido) Nombre del desktop. Debe ser único.
- `template_id` - (Requerido) ID del template a usar como base para el desktop. Cambiarlo destruye el desktop y crea uno nuevo.

### Opcionales

- `description` - (Opcional) Descripción del desktop.
- `vcpus` - (Opcional) Número de CPUs virtuales. Si no se especifica, usa el valor del template.
- `memory` - (Opcional) Memoria RAM en GB. Si no se especifica, usa el valor del template.
- `network_interfaces` - (Opcional) Lista de IDs de interfaces de red a usar. Si no se especifica, usa las interfaces del template.
- `isos` - (Opcional) Lista de IDs de medios ISO a adjuntar al desktop. Estos aparecerán como unidades de CD/DVD en la VM.
- `floppies` - (Opcional) Lista de IDs de medios floppy a adjuntar al desktop. Raramente usado en VMs modernas.
- `viewers` - (Opcional) Conjunto de viewers habilitados para acceder al desktop (el orden no importa). Los valores posibles incluyen: `browser_vnc`, `file_spice`, `file_rdpgw`, `browser_rdp`. Si no se especifica, se usan los viewers del template.
- `force_stop_on_destroy` - (Opcional) Si es `true`, fuerza la parada de la máquina virtual antes de eliminarla y espera hasta 60 segundos a que se detenga. Por defecto: `false`. Con la API v4, Isard ya apaga y borra un desktop encendido por sí mismo, así que normalmente no hace falta.

## Atributos Exportados

Además de los argumentos anteriores, se exportan los siguientes atributos:

- `id` - ID único del desktop en Isard VDI.
- `vcpus` - Número de CPUs virtuales asignadas al desktop (computed).
- `memory` - Memoria RAM asignada al desktop en GB (computed).

## Import

Los desktops pueden ser importados usando su ID:

```bash
terraform import isardvdi_vm.ejemplo a1b2c3d4-e5f6-7890-abcd-ef1234567890
```

## Ciclo de Vida

### Create

Al crear un desktop:
1. Se crea un desktop persistente con `POST /api/v4/item/desktop` (`persistent: true`), enviando solo los campos configurados; el resto se hereda del template
2. Se guarda el ID devuelto por la API
3. Se leen los valores de hardware reales con `GET /api/v4/item/desktop/{id}/get-info`

### Read

Al leer un desktop:
1. Se obtiene la información desde `GET /api/v4/item/desktop/{id}/get-info`
2. Se actualizan nombre, descripción, `vcpus`, `memory` y, si están configuradas, las listas de interfaces, ISOs, floppies y viewers. Los cambios hechos fuera de Terraform se detectan como diferencias
3. Si el desktop ya no existe, se elimina del estado y Terraform propone crearlo de nuevo
4. La API v4 no devuelve el template de origen: `template_id` se conserva del estado

### Update

Los cambios de `name`, `description`, `vcpus`, `memory`, `network_interfaces`, `isos`, `floppies` y `viewers` se aplican sin recrear el desktop con `PUT /api/v4/item/desktop/{id}/edit`, enviando solo lo que cambia.

Isard solo permite modificar un desktop parado: si está encendido, el apply falla con un error que lo indica. Hay que apagarlo y volver a aplicar.

Quitar de la configuración una lista que antes estaba definida no la vacía en Isard: se mantiene la configuración actual.

### Delete

Al eliminar un desktop:
1. Si `force_stop_on_destroy` es `true`:
   - Se fuerza la parada de la VM con `PUT /api/v4/item/desktop/{id}/force-stop`
   - Se espera hasta 60 segundos a que se detenga
   - Si el stop o la espera fallan, se muestra una advertencia pero se continúa
2. Se elimina permanentemente con `DELETE /api/v4/item/desktop/{id}?permanent=true` (sin pasar por la papelera). Si ya no existe, no es un error

## Notas Importantes

### Force Stop on Destroy

Si `force_stop_on_destroy` está habilitado, Terraform fuerza la parada de la VM, espera hasta 60 segundos a que se detenga y después la elimina. Si el stop o la espera fallan, muestra una advertencia pero continúa con la eliminación.

Con la API v4 Isard ya elimina un desktop encendido sin pararlo antes, así que la opción solo es útil si se quiere asegurar la parada antes del borrado.

### Hardware Personalizado

Puedes especificar valores personalizados de `vcpus` y `memory` al crear desktops. Si no se especifican, se usan los valores del template base. Los valores finales también pueden estar limitados por:
- Cuotas del usuario/grupo
- Políticas del sistema

### Viewers

Los viewers determinan qué métodos de acceso remoto están disponibles para el desktop:
- `browser_vnc` - VNC a través del navegador web
- `file_spice` - Cliente SPICE nativo (archivo .vv)
- `file_rdpgw` - RDP a través de gateway (archivo .rdp)
- `browser_rdp` - RDP a través del navegador web

Si usas viewers RDP (`file_rdpgw` o `browser_rdp`), es recomendable incluir la interfaz `wireguard` en `network_interfaces`.

### Estados del Desktop

El desktop puede estar en varios estados:
- `Stopped` - Detenido
- `Started` - Iniciado
- `Creating` - En creación
- Otros estados según la configuración de Isard VDI

Terraform solo gestiona la existencia del desktop, no su estado de ejecución.

### Dependencias

Si usas un data source para obtener el `template_id`, Terraform gestionará automáticamente las dependencias:

```hcl
data "isardvdi_templates" "ubuntu" {
  name_filter = "Ubuntu"
}

resource "isardvdi_vm" "mi_vm" {
  name        = "mi-desktop"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  # Terraform esperará a que el data source se resuelva antes de crear
}
```

## Limitaciones Conocidas

1. No se puede actualizar un desktop existente (solo crear/eliminar)
2. No se puede controlar el estado de ejecución del desktop

## Ejemplos Adicionales

### Desktop con Nombre Dinámico

```hcl
variable "entorno" {
  type    = string
  default = "desarrollo"
}

resource "isardvdi_vm" "dinamico" {
  name        = "desktop-${var.entorno}-${formatdate("YYYYMMDD", timestamp())}"
  description = "Desktop de ${var.entorno}"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
}
```

### Desktop con Lifecycle

```hcl
resource "isardvdi_vm" "importante" {
  name        = "desktop-produccion"
  description = "Desktop crítico - no eliminar accidentalmente"
  template_id = data.isardvdi_templates.ubuntu.templates[0].id
  
  lifecycle {
    prevent_destroy = true
  }
}
```
