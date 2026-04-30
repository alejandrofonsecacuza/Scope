# 🔭 Scope: El Gestor de Tareas CLI para Humanos y Agentes

![Banner](img/banner.jpg)

[![Go Version](https://img.shields.io/badge/go-%3E%3D1.21-blue)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Version](https://img.shields.io/badge/version-4.0.0-brightgreen)](https://github.com/alejandrofonsecacuza/Scope)

**Scope** es una herramienta CLI minimalista para gestionar tareas directamente desde la terminal. Inspirado en la sintaxis de Git, está diseñado para ser rápido, predecible y operable tanto por humanos como por agentes de IA a través de su modo de salida `--json`.

---

## ✨ Características

- **IDs únicos con prefijo parcial** — UUIDs de 8 caracteres con búsqueda parcial al estilo Docker (`scope done a3f` en lugar del ID completo).
- **Prioridades** — `high`, `medium`, `low`. El listado se ordena automáticamente por prioridad y fecha de vencimiento.
- **Fechas límite** — `today`, `tomorrow` o `YYYY-MM-DD`. Las tareas vencidas se resaltan en rojo.
- **Tags y contextos** — `+tag` y `@contexto` filtrables desde `scope list`.
- **Modo JSON** — Toda salida es parseable con `--json`. Sin ANSI, sin texto decorativo. Pensado para agentes.
- **Historial inmutable** — `scope log` muestra el registro completo con marcas de tiempo.
- **Un solo binario** — Sin dependencias externas en tiempo de ejecución. Datos en `.scope/tasks.json`.

---

## 🚀 Instalación

Requiere **Go 1.21** o superior.

```bash
git clone https://github.com/alejandrofonsecacuza/Scope.git
cd Scope
go build -ldflags "-X main.version=4.0.0" -o scope
sudo mv scope /usr/local/bin/scope
```

Verifica la instalación:

```bash
scope --version
# scope v4.0.0
```

---

## 📋 Uso

Inicializa scope en tu proyecto:

```bash
scope init
```

Esto crea `.scope/tasks.json`. El directorio `.scope/` está en `.gitignore` por defecto — las tareas son locales a tu máquina.

---

## 🛠 Comandos

| Comando | Descripción |
|---|---|
| `scope init` | Inicializa scope en el directorio actual |
| `scope add 'desc' [opts]` | Añade una tarea |
| `scope list [filtros]` | Lista tareas pendientes ordenadas por prioridad |
| `scope done <ID>` | Marca una tarea como completada |
| `scope undo <ID>` | Revierte una tarea a pendiente |
| `scope rm <ID>` | Elimina permanentemente una tarea |
| `scope edit <ID> [opts]` | Edita una tarea existente |
| `scope show <ID>` | Muestra el detalle completo de una tarea |
| `scope next` | Muestra la tarea pendiente más urgente |
| `scope search <query>` | Búsqueda en descripciones y tags |
| `scope log` | Historial completo (todas las tareas) |
| `scope status` | Resumen de progreso con barra visual |
| `scope --version` | Muestra la versión instalada |

### Opciones disponibles

| Opción | Comandos | Efecto |
|---|---|---|
| `--json` | todos | Salida JSON sin ANSI (para agentes) |
| `-p high\|medium\|low` | `add`, `edit`, `list` | Establece o filtra por prioridad |
| `-d YYYY-MM-DD\|today\|tomorrow` | `add`, `edit` | Fecha límite |
| `+tag @contexto` | `add`, `edit`, `list` | Añade o filtra por tag |
| `--all` | `list`, `log` | Incluye tareas completadas |
| `--overdue` | `list` | Solo tareas vencidas |
| `--clear-due` | `edit` | Elimina la fecha límite |
| `--clear-priority` | `edit` | Elimina la prioridad |

---

## 📖 Ejemplos

```bash
# Añadir tareas con metadata
scope add 'Implementar OAuth' -p high -d 2026-05-10 +auth @backend
scope add 'Escribir tests' -p medium +tests
scope add 'Actualizar docs' -p low

# Ver qué toca hacer ahora
scope next

# Listar solo tareas de alta prioridad
scope list -p high

# Filtrar por tag
scope list +auth

# Ver tareas vencidas
scope list --overdue

# Marcar como hecha (prefijo parcial del ID)
scope done a3f

# Editar una tarea
scope edit a3f 'Implementar OAuth y refresh tokens' -d tomorrow

# Buscar en todas las tareas
scope search oauth

# Resumen del proyecto
scope status
```

### Salida de `scope list`

```
PENDING TASKS
ID       | P | DUE        | TASK
---------|---|------------|--------------------------------
a3f9c12b | H | 2026-05-10 | Implementar OAuth +auth @backend
ddb82887 | M |            | Escribir tests +tests
f430297d | L |            | Actualizar docs
```

### Salida de `scope status --json`

```json
{
  "total": 3,
  "done": 0,
  "pending": 3,
  "high_priority_pending": 1,
  "overdue": 0,
  "progress_pct": 0
}
```

---

## 🤖 Uso con agentes de IA

Scope está diseñado para ser operado por agentes como Claude Code. Todas las respuestas en modo `--json` son deterministas:

- **Exit code 0** → éxito, parsea stdout como JSON.
- **Exit code 1** → error, stdout contiene `{"error": "mensaje"}`.

```bash
# El agente puede saber qué hacer a continuación sin contexto previo
scope next --json

# Añadir y obtener el ID del resultado para operar sobre él
result=$(scope add 'Tarea del agente' -p high --json)
id=$(echo $result | python3 -c "import sys,json; print(json.load(sys.stdin)['id'])")
scope done $id --json
```

Si tienes Claude Code, añade `/scope` como comando personalizado global copiando `.claude/commands/scope.md` a `~/.claude/commands/`.

---

## 🤝 Contribuciones

1. Haz un fork del repositorio.
2. Crea una rama (`git checkout -b feature/nueva-funcionalidad`).
3. Haz commit de tus cambios (`git commit -m 'feat: descripción'`).
4. Abre un Pull Request.

## 📄 Licencia

MIT. Consulta el archivo [LICENSE](LICENSE) para más detalles.

<center><img src="img/icon.png"/></center>
