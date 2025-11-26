# 🔭 Scope: El Gestor de Tareas CLI Minimalista (Go)

![Banner](img/banner.jpg)

[![Go Version](https://img.shields.io/badge/go-%3E%3D1.18-blue)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![GitHub Repository](https://img.shields.io/badge/GitHub-Repo-brightgreen)](https://github.com/alejandrofonsecacuza/Scope.git)

**Scope** es una herramienta de línea de comandos (CLI) minimalista y rápida para gestionar tus tareas y flujo de trabajo directamente en tu terminal. Inspirado en la sintaxis de Git, utiliza **Go** para ofrecer un rendimiento instantáneo y una interfaz limpia.

## ✨ Características Clave

  * **IDs Únicos y Robustos:** Utiliza identificadores de 8 caracteres basados en **UUIDs** para asegurar la trazabilidad y evitar colisiones de IDs, incluso en grandes historiales.
  * **Gestión Rápida (CRUD):** Soporte completo para añadir, listar, marcar como hecho, y eliminar tareas (`add`, `list`, `done`, `rm`).
  * **Trazabilidad Completa:** El comando `scope log` ofrece un registro inmutable de todo el historial del proyecto.
  * **Estado Visual:** Emojis (🟡 pendiente, ✅ completada) y colorización en la terminal para un reconocimiento instantáneo del estado.
  * **Estadísticas del Proyecto:** El comando `scope status` proporciona un resumen de progreso con porcentajes y una barra de progreso visual.
  * **Control de Versiones:** Todas las tareas se guardan localmente en un archivo JSON simple (por defecto, `.scope/tasks.json`), ideal para integrar con Git y mantener un registro de cambios.

-----

## 🚀 Instalación

### Requisitos

Necesitas tener **Go** instalado (versión 1.18 o superior).

### Desde la Fuente

1.  Clona el repositorio:
    ```bash
    git clone https://github.com/alejandrofonsecacuza/Scope.git
    cd Scope
    ```
2.  Construye el binario y muévelo a tu `$PATH`:
    ```bash
    go build -o scope
    # Opcional: mueve el binario al path para usarlo globalmente
    # mv scope /usr/local/bin/ 
    ```

-----

## 📋 Uso

Antes de empezar, inicializa un repositorio de **Scope** en tu carpeta de proyecto:

```bash
scope init
# >> Scope repository initialized 🔭
```

### Comandos Principales

| Comando | Descripción | Ejemplo |
| :--- | :--- | :--- |
| `scope add` | **Añadir** una nueva tarea (permite `+tags` y `@contexto`). | `scope add 'Crear API de autenticación' +backend @sprint2` |
| `scope list` | Muestra solo las tareas **pendientes**. | `scope list` |
| `scope done` | Marca una tarea como **completada**. | `scope done 59401eeb` |
| `scope undo` | Revierte una tarea a pendiente. | `scope undo 59401eeb` |
| `scope rm` | Elimina permanentemente una tarea. | `scope rm 3405f09c` |
| `scope log` | Muestra el **historial completo** (incluyendo tareas hechas). | `scope log` |
| `scope status` | Muestra un resumen de progreso y estadísticas. | `scope status` |

### Ejemplo de `scope log`

```
S | ID       | DATE       | TASK DESCRIPTION
--|----------|------------|-------------------
✅ | 59401eeb | 26 Nov 25  | task A: Fix crítico en producción
🟡 | 3405f09c | 26 Nov 25  | task B: Documentar el nuevo módulo
--------------------------------
```

-----

## 🤝 Contribuciones

**Scope** es un proyecto de código abierto y agradecemos cualquier contribución. ¡Estamos buscando ideas para **filtros avanzados**, **priorización** y **tareas recurrentes**\!

Si tienes ideas, *bugs* o quieres añadir una funcionalidad:

1.  Haz un "fork" del repositorio.
2.  Crea una nueva rama (`git checkout -b feature/nueva-funcionalidad`).
3.  Implementa tus cambios y haz *commit* (`git commit -m 'feat: Añadir Awesome Feature'`).
4.  Abre un *Pull Request* (PR).

## 📄 Licencia

Este proyecto está bajo la Licencia **MIT**. Consulta el archivo [LICENSE](https://www.google.com/search?q=LICENSE) para más detalles.


<center><img src="img/icon.png"/></center>
