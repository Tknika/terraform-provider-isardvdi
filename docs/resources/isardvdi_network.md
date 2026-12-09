---
page_title: "isardvdi_network Resource - terraform-provider-isardvdi"
subcategory: ""
description: |-
  Manages a network in Isard VDI.
---

# Resource: isardvdi_network

Gestiona una red virtual de usuario en Isard VDI.

> **Requiere rol administrador.** La API v4 de Isard tiene el servicio de redes de usuario, pero sus rutas (`/api/v4/item/user/networks`) están desactivadas. El proveedor gestiona las redes a través de la tabla de administración `user_networks`, reproduciendo lo que hace ese servicio al crearlas (id, `metadata_id`, propietario, `allowed` por defecto solo para el propietario).

## Ejemplo de Uso

### Ejemplo Básico

```hcl
resource "isardvdi_network" "mi_red" {
  name        = "Red de Desarrollo"
  description = "Red virtual para equipo de desarrollo"
}
```

### Con Configuración Completa

```hcl
resource "isardvdi_network" "red_produccion" {
  name        = "Red Producción"
  description = "Red virtual para entorno de producción"
  model       = "virtio"
  qos_id      = "high-performance"
}
```

### Múltiples Redes

```hcl
resource "isardvdi_network" "redes_equipo" {
  count = 3
  
  name        = "Red Equipo ${count.index + 1}"
  description = "Red para equipo ${count.index + 1}"
  model       = "virtio"
  qos_id      = "unlimited"
}
```

## Argumentos

Los siguientes argumentos son soportados:

### Requeridos

- `name` - (Requerido) Nombre de la red. Debe ser único para el usuario.

### Opcionales

- `description` - (Opcional) Descripción de la red.
- `model` - (Opcional) Modelo de interfaz de red. Por defecto: `"virtio"`. Valores: `"virtio"`, `"e1000"`, `"rtl8139"`.
- `qos_id` - (Opcional) ID del perfil QoS de red a aplicar. Por defecto: `"unlimited"`.

## Atributos Exportados

Además de los argumentos anteriores, se exportan los siguientes atributos:

- `id` - ID único de la red en Isard VDI.
- `metadata_id` - ID de metadatos de la red (número grande, almacenado como string).

## Import

Las redes pueden ser importadas usando su ID:

```bash
terraform import isardvdi_network.mi_red a1b2c3d4-e5f6-7890-abcd-ef1234567890
```

## Ciclo de Vida

### Create

Al crear una red:
1. El proveedor genera el ID (UUID) y calcula el `metadata_id` igual que Isard: los 64 bits bajos del UUID
2. Se inserta la red con `POST /api/v4/admin/item/table/add/user_networks`, como propiedad del usuario autenticado y visible solo para él
3. Se lee la información completa

### Read

Al leer una red:
1. Se obtiene la información desde `POST /api/v4/admin/items/table/user_networks` (con el ID)
2. Se actualizan todos los atributos; si la red ya no existe, se elimina del estado

### Update

Al actualizar una red:
1. Se envían solo los campos modificados (`name`, `description`, `model`, `qos_id`) con `PUT /api/v4/admin/item/table/update/user_networks`
2. Se releen los valores actualizados

### Delete

Al eliminar una red:
1. Se elimina con `DELETE /api/v4/admin/item/table/user_networks/{id}`. Si ya no existe, no es un error

## Notas Importantes

- Las redes virtuales de usuario son privadas y solo visibles para el usuario que las crea
- El `metadata_id` es un número grande (uint64) y se maneja como string para evitar overflow. RethinkDB guarda los números como coma flotante, así que el valor que devuelve Isard tiene la precisión de un double (por ejemplo `13229737700044105728`); es el mismo que guardaría el propio servicio de Isard
- Asegúrate de que el perfil QoS especificado existe en el sistema
- El modelo `virtio` ofrece mejor rendimiento en la mayoría de los casos

## Uso con VMs

```hcl
# Crear una red
resource "isardvdi_network" "mi_red" {
  name        = "Red Desarrollo"
  description = "Red para VMs de desarrollo"
}

# Usar la red en una VM (a través de metadata_id)
# Nota: Las redes de usuario se asignan automáticamente,
# para control granular use isard_network_interface
```
