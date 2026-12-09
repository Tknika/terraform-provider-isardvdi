# isardvdi_media Resource

Gestiona archivos multimedia (ISOs, imágenes de disco) en Isard VDI.

## Ejemplo de Uso

```hcl
# ISO básico
resource "isardvdi_media" "ubuntu_iso" {
  name        = "Ubuntu 22.04 LTS"
  url         = "https://releases.ubuntu.com/22.04/ubuntu-22.04-desktop-amd64.iso"
  kind        = "iso"
  description = "Ubuntu Desktop 22.04 LTS ISO"
}

# Media con permisos específicos
resource "isardvdi_media" "restricted_iso" {
  name        = "Windows Server ISO"
  url         = "https://example.com/windows-server.iso"
  kind        = "iso"
  description = "Windows Server 2022 ISO"
  
  allowed = {
    roles      = ["admin", "advanced"]
    categories = ["default"]
    groups     = ["group-id-1", "group-id-2"]
    users      = ["user-id-1"]
  }
}
```

## Esquema de Argumentos

### Atributos Requeridos

- `name` (String) - Nombre del medio. **Requiere reemplazo** si se cambia. Máximo 50 caracteres.
- `url` (String) - URL del archivo multimedia. **Debe ser HTTPS**. **Requiere reemplazo** si se cambia.
- `kind` (String) - Tipo de medio. Valores permitidos: `iso`, `floppy`, `qcow2`. **Requiere reemplazo** si se cambia.

### Atributos Opcionales

- `description` (String) - Descripción del medio. Máximo 255 caracteres. **Requiere reemplazo** si se cambia (la API no permite editarla).
- `allowed` (Object) - Define quién puede usar este medio además del propietario. Si no se especifica, solo el propietario tiene acceso. En cada lista: sin definir = nadie, `[]` = todos, con valores = solo esos.
  - `roles` (List of String) - Lista de roles permitidos (ej: "admin", "advanced", "user"). **Requiere reemplazo** si se cambia.
  - `categories` (List of String) - Lista de IDs de categorías permitidas. **Requiere reemplazo** si se cambia.
  - `groups` (List of String) - Lista de IDs de grupos permitidos. Se puede cambiar sin recrear el medio.
  - `users` (List of String) - Lista de IDs de usuarios permitidos. Se puede cambiar sin recrear el medio.

### Atributos de Solo Lectura

- `id` (String) - ID único del medio en Isard VDI.

## Notas Importantes

### Requisitos de URL

- **Solo se permiten URLs HTTPS**. Las URLs HTTP serán rechazadas por la API de Isard.
- La URL debe ser accesible desde el servidor Isard VDI.
- El servidor Isard verificará la accesibilidad de la URL antes de aceptar la creación.

### Comportamiento de Creación

- Se crea con `POST /api/v4/item/media`, que devuelve el ID del medio.
- Isard descarga el medio en segundo plano (`DownloadStarting`, `Downloading`, `Downloaded`). Terraform **espera a que termine la descarga** (hasta 60 minutos) antes de dar el recurso por creado, porque Isard no deja adjuntar a desktops ni deployments un medio que aún se está descargando.
- Si la descarga falla, el apply da error y el medio queda marcado para recrearse en el siguiente apply.
- Isard descarga el medio en el pool de hipervisores `default`.

### Actualizaciones

- Los grupos y usuarios de `allowed` se cambian sin recrear el medio (`PUT /api/v4/item/media/{id}/update-allowed`).
- Los campos `name`, `description`, `url`, `kind` y los `roles` y `categories` de `allowed` **requieren reemplazo** del recurso (destruir y recrear): la API v4 no permite modificarlos.
- Los cambios de nombre, descripción o permisos hechos fuera de Terraform se detectan en el siguiente plan.

### Eliminación

- Se elimina con `DELETE /api/v4/item/media/{id}`. Isard lo quita también de los desktops que lo tengan adjunto.
- Isard mantiene el medio con estado `deleted`; el proveedor lo considera eliminado.

## Tipos de Medio

- `iso` - Imagen ISO (típicamente para instalación de sistemas operativos)
- `floppy` - Imagen de disquete (raramente usado)
- `qcow2` - Imagen de disco (antes `disk`; la API v4 ya no acepta ese valor)

## Permisos (allowed)

El bloque `allowed` controla qué usuarios pueden ver y usar este medio cuando creen o modifiquen máquinas virtuales. Si no se especifica:

- El medio solo es visible para el usuario que lo creó
- Los administradores siempre pueden ver todos los medios

Al especificar `allowed`, puedes compartir el medio con:
- Roles específicos (todos los usuarios con ese rol)
- Categorías completas (todos los usuarios en esa categoría)
- Grupos específicos (todos los usuarios en esos grupos)
- Usuarios individuales (solo esos usuarios específicos)

Los permisos son **aditivos**: un usuario solo necesita coincidir con uno de los criterios para tener acceso.
