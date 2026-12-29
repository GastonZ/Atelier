# Isekai copy glossary: Dragon Atelier (T3 / S3)

Status: **PROPUESTA**, pendiente de aprobación del usuario. No toca código Go. La implementa T4.

## Vocabulario base

| Concepto actual | Isekai / dragón | Notas |
|---|---|---|
| tomo (proyecto) | **mundo** | "Tus Mundos", "Este mundo…" |
| abrir un proyecto con un agente | **cruzar el portal** / "portal abierto" | solo para los lanzadores (Gentle Shell) |
| lanzador | **portal** | la pantalla `l` pasa a llamarse "Portales" |
| inscribir un tomo | **descubrir** un mundo | la tecla `n` no cambia |
| monitor de agentes / "El Atelier" | **el Gremio** (de aventureros) | sesiones = aventuras, sub-agentes = compañeros |
| costo (pergaminos) | **maná** | "Maná gastado: USD …" |
| uso de disco | **el tesoro** del dragón | guiño a dragón + botín |
| historial | **crónica** | ya se usa en las pantallas Daily |
| se mantiene | sendero, pergamino, "Un dragón rugió", "Invocar PowerShell" | ya tienen tono fantástico |

Reglas: ninguna tecla cambia (`n`, `a`, `l`, `s`, `q`, `j/k`, `enter`, `esc`, …). Los lanzadores siguen siendo reconocibles ("Gentle Shell · Trabajo / Personal"). Las acciones destructivas e instaladoras usan copy claro, sin metáforas ("Borrar", setup/auth). Prioridad **P1** = vocabulario isekai central (mundos/portal). **P2** = ambientación opcional, se puede dejar afuera sin romper la coherencia.

Columna **Tests**: aserciones que hoy usan el literal y que T4 tiene que actualizar. Las referencias que son solo un comentario se marcan `(coment.)`. `golden:` = archivos de `internal/tui/testdata/*.golden` que se regeneran con `go test ./internal/tui/... -update`. "—" = ningún test aserta el literal.

## Tabla de strings

Rutas relativas a `internal/tui/` salvo que se indique otra cosa.

### Bienvenida (welcome)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| W1 | view.go:17 | `See you later.` | `Hasta el próximo cruce.` | P2 | — |
| W2 | view.go:78, view.go:104 | `Dragon Atelier` | *(se mantiene: marca)* | — | view_test.go:54-55 |
| W3 | view.go:79 | `Mission Control for AI Workflows` | `Portal entre mundos para tus agentes` | P1 | view_test.go:69-70 (también cmd/atelier/main.go:32, opcional) |
| W4 | view.go:80, view.go:106 | `press q to quit` | `q: volver a tu mundo` | P1 | — |
| W5 | view.go:81, view.go:107 | `presioná Enter para abrir tus tomos` | `presioná Enter para cruzar a tus mundos` | P1 | view_test.go:80 aserta `presioná Enter` (se conserva, sigue pasando) |
| W6 | view.go:82 | `a: monitor de agentes  ·  l: gestionar lanzadores  ·  s: setup` | `a: gremio de agentes  ·  l: portales  ·  s: setup` | P1 | — |
| W7 | view.go:105 | `Resize terminal for full art` | `Agrandá la ventana para ver el portal` | P1 | view_test.go:65 |

### Mundos (lista, alta, borrado)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| P1 | view.go:128 | `=== Tus Tomos ===` | `=== Tus Mundos ===` | P1 | — |
| P2 | view.go:135 | `  Las páginas están vacías.` | `  Todavía no descubriste ningún mundo.` | P1 | — |
| P3 | view.go:136 | ``  Presioná `n` para inscribir tu primer tomo.`` | ``  Presioná `n` para descubrir tu primer mundo.`` | P1 | — |
| P4 | view.go:143 | `  Invocando los tomos...` | `  Invocando los mundos...` | P1 | update_test.go:286 (aserción **negativa**: si no se actualiza, queda vacía y siempre pasa) · update_test.go:246 (coment.) |
| P5 | view.go:153 | `  n: inscribir  ·  esc: volver` | `  n: descubrir  ·  esc: volver` | P1 | — |
| P6 | copy.go:122 | `  n: inscribir  ·  /: buscar  ·  d: borrar  ·  m: monitor  ·  r: refrescar  ·  esc: volver` | `  n: descubrir  ·  /: buscar  ·  d: borrar  ·  m: monitor  ·  r: refrescar  ·  esc: volver` | P1 | — |
| P7 | view.go:169 | `=== Inscribir nuevo tomo ===` | `=== Descubrir un nuevo mundo ===` | P1 | — |
| P8 | model.go:239 | `Nombre del tomo` | `Nombre del mundo` | P1 | — |
| P9 | model.go:245 | `C:\Sendero\hacia\el\tomo` | `C:\Sendero\hacia\el\mundo` | P1 | — |
| P10 | keys.go:251 | `El tomo necesita un nombre` | `El mundo necesita un nombre` | P1 | — |
| P11 | keys.go:268 | `El pergamino no aceptó el tomo: ` | `El pergamino no aceptó el mundo: ` | P1 | — |
| P12 | update.go:75, update.go:264 | `Los tomos están sellados: ` | `Los mundos están sellados: ` | P1 | — |
| P13 | view.go:248 | `¿Borrar el tomo %q?` | `¿Borrar el mundo %q?` | P1 | — |
| P14 | view.go:172 / keys.go:260 | `  Sendero` / `El sendero indicado no existe: %s` | *(se mantiene)* | — | — |

### Menú de acciones del mundo

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| A1 | project_actions.go:48 | `Abrir en ` + label → `Abrir en Gentle Shell · Trabajo` | `Cruzar el portal: ` + label → `Cruzar el portal: Gentle Shell · Trabajo` / `… · Personal` (ver **D1**) | P1 | view_test.go:154-155 |
| A2 | project_actions.go:58 | `Abrir en VS Code` | `Forjar en VS Code` | P2 | view_test.go:156 |
| A3 | project_actions.go:59 | `Invocar PowerShell` | *(se mantiene)* | — | view_test.go:157 |
| A4 | project_actions.go:60 | `Copiar el sendero` | *(se mantiene)* | — | view_test.go:158 |
| A5 | project_actions.go:61 | `Ver memoria` | `Leer memorias` | P2 | view_test.go:159 (+ citado en memory_link.go:144, ver M2) |
| A6 | project_actions.go:62 | `Vincular memoria (Engram)` | *(se mantiene)* | — | memory_link_test.go:36 (coment.) |
| A7 | project_actions.go:63 | `Ver historial` | `Ver crónica` | P2 | view_test.go:160 |
| A8 | project_actions.go:64 | `Ver disco` | `Ver tesoro` | P2 | view_test.go:161 |
| A9 | project_actions.go:65 | `Borrar` | *(se mantiene: destructivo, tiene que ser claro)* | — | view_test.go:162 |
| A10 | view.go:215 / launchers.go:235 | ` (no instalado)` | *(se mantiene)* | — | — |
| A11 | view.go:232 | `  j/k: navegar  ·  enter: ejecutar  ·  esc: volver` | *(se mantiene)* | — | — |

### Flash messages de acciones

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| F1 | messages.go:47 | `Tomo abierto en ` + name | `Portal abierto: ` + name → `Portal abierto: Gentle Shell · Trabajo` | P1 | — |
| F2 | messages.go:45 | `Tomo abierto en ` + name + ` (no se pudo registrar la lectura)` | `Portal abierto: ` + name + ` (no se pudo registrar el cruce)` | P1 | — |
| F3 | messages.go:360 | `Tomo abierto en VS Code` | `Mundo abierto en VS Code` | P1 | — |
| F4 | messages.go:358 | `Tomo abierto en VS Code (no se pudo registrar la lectura)` | `Mundo abierto en VS Code (no se pudo registrar el cruce)` | P1 | — |
| F5 | messages.go:58 | `PowerShell invocado en el tomo` | `PowerShell invocado en el mundo` | P1 | — |
| F6 | messages.go:69 | `Sendero copiado al pergamino` | *(se mantiene)* | — | — |
| F7 | messages.go:42, messages.go:56, messages.go:67, keys.go:546, update.go:89 | `Un dragón rugió: ` | *(se mantiene: ya es tema dragón)* | — | — |
| F8 | keys.go:345 | `Engram no disponible (no se encontró la base)` | *(se mantiene)* | — | — |

### Portales (antes "Lanzadores", tecla `l`)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| L1 | launchers.go:221 | `=== Lanzadores de agentes ===` | `=== Portales ===` | P1 | — |
| L2 | launchers.go:222 | `  Se abren en el directorio del proyecto · guardado en ~/.atelier/config.yaml` | `  Cada portal se abre en la carpeta del mundo · guardado en ~/.atelier/config.yaml` | P1 | — |
| L3 | launchers.go:226 | ``  No hay lanzadores. Presioná `a` para agregar uno.`` | ``  No hay portales. Presioná `a` para abrir uno.`` | P1 | — |
| L4 | launchers.go:120 | `Lanzador eliminado` | `Portal eliminado` | P1 | — |
| L5 | launchers.go:205 | `Lanzador actualizado` | `Portal actualizado` | P1 | — |
| L6 | launchers.go:209 | `Lanzador agregado` | `Portal agregado` | P1 | — |
| L7 | launchers.go:191 | `El lanzador necesita un nombre` | `El portal necesita un nombre` | P1 | — |
| L8 | launchers.go:195 | `El lanzador necesita un comando` | `El portal necesita un comando` | P1 | — |
| L9 | launchers.go:259 | `Nuevo lanzador` | `Nuevo portal` | P1 | — |
| L10 | launchers.go:261 | `Editar lanzador` | `Editar portal` | P1 | — |
| L11 | launchers.go:251 | `  a: agregar  ·  e: editar  ·  d: borrar  ·  J/K: mover  ·  esc: volver` | *(se mantiene)* | — | — |
| L12 | model.go:250 | `Claude Code` (placeholder) | `Gentle Shell · Trabajo` | S1 | — |
| L13 | model.go:255 | `claude` (placeholder) | `gentle-shell` | S1 | — |

L12/L13 son restos de antes de S1 (el placeholder del formulario todavía sugiere Claude Code). No son isekai. Los anoto porque T4 toca este mismo formulario.

### Gremio (monitor de agentes)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| G1 | view.go:275 | `=== El Atelier ===` | `=== El Gremio ===` | P2 | golden: agent_monitor_empty, agent_monitor_one_tile, agent_monitor_one_tile_subagents_expanded |
| G2 | view.go:379 | `=== El Atelier — Detalle ===` | `=== El Gremio — Detalle ===` | P2 | golden: agent_zoom |
| G3 | copy.go:10 | `El atelier duerme.` | `El gremio descansa.` | P2 | monitor_regression_test.go:30-31; monitor_view_test.go:28-29,44-45; monitor_test.go:156 (aserta que contenga `duerme`); golden: agent_monitor_empty · (coment.: monitor_regression_test.go:16, monitor_test.go:14,151) |
| G4 | copy.go:13 | `El atelier despierta…` | `El gremio se reúne…` | P2 | — |
| G5 | copy.go:16 | `Sin tomo registrado` | `Sin mundo registrado` | P1 | internal/transcripts/mapping_test.go:110-112 aserta `UnmatchedLabel` (internal/transcripts/mapping.go:11, también hay que cambiarlo); monitor_coverage_test.go:308 usa la constante (sigue pasando) · (coment.: monitor_coverage_test.go:288, monitor_regression_test.go:222,229,388) |
| G6 | copy.go:22 | `Pergaminos gastados: USD %0.4f` | `Maná gastado: USD %0.4f` | P2 | golden: agent_monitor_one_tile, agent_monitor_one_tile_subagents_expanded, agent_zoom |
| G7 | copy.go:25 | `Último trazo:` | `Último hechizo:` | P2 | — |
| G8 | copy.go:30 | `Crónica del taller` | `Crónica de la aventura` | P2 | monitor_view_test.go:203; monitor_test.go:166 aserta que contenga `Crónica` (sigue pasando); golden: agent_replay_paused · (coment.: monitor_test.go:161, monitor_view_test.go:195) |
| G9 | copy.go:40 | `Los oídos del atelier perdieron el rastro: %s` | `El vigía del gremio perdió el rastro: %s` | P2 | — |
| G10 | view.go:341, view.go:343 | `  %d sub-agentes (abiertos)` / `  %d sub-agentes` | `  %d compañeros (abiertos)` / `  %d compañeros` | P2 | golden: agent_monitor_one_tile_subagents_expanded |
| G11 | view.go:371 | `sub-agente` | `compañero` | P2 | — |
| G12 | view.go:392 | `  Sesión no encontrada.` | `  Sesión perdida entre mundos.` | P2 | — |
| G13 | copy.go:36, view.go:617, copy.go:45-51 | precio desconocido, `ahora mismo`, footers del monitor | *(se mantienen)* | — | monitor_coverage_test.go:257-258 (`ahora mismo`) |

### Memorias / Crónica / Tesoro (Daily)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| D2 | view.go:466 | `=== Memorias ===` | `=== Memorias del mundo ===` | P2 | golden: memory_browser_empty, memory_browser_populated |
| D3 | view.go:506 | `=== Historial ===` | `=== Crónica ===` | P2 | golden: project_history_mixed |
| D4 | view.go:542 | `=== Uso de Disco ===` | `=== Tesoro del Dragón ===` | P2 | golden: disk_usage_standard |
| D5 | copy.go:60 | `Este tomo aún no tiene memorias.` | `Este mundo aún no tiene memorias.` | P1 | daily_messages_test.go:96; golden: memory_browser_empty |
| D6 | copy.go:72 | `Este tomo no tiene crónicas registradas.` | `Este mundo no tiene crónicas registradas.` | P1 | daily_messages_test.go:98 |
| D7 | copy.go:83 | `Pesando los pergaminos…` | `Contando el tesoro…` | P2 | daily_messages_test.go:100 |
| D8 | copy.go:63, 67, 75, 78, 86, 91, 94; update.go:448 | pergaminos/cronista/`Sin crónica`/VS Code/git | *(se mantienen)* | — | daily_messages_test.go:97,99,101-103 |

### Vincular memoria

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| M1 | memory_link.go:143 | `=== Vincular memoria: ` + nombre + ` ===` | *(se mantiene)* | — | — |
| M2 | memory_link.go:144 | `  Elegí la clave de Engram que "Ver memoria" debe mostrar para este tomo` | `  Elegí la clave de Engram que "Leer memorias" debe mostrar para este mundo` (si A5 no se aprueba: `"Ver memoria" … para este mundo`) | P1 | — |
| M3 | memory_link.go:64, 114, 128, 149, 153 | mensajes de Engram | *(se mantienen)* | — | — |

### Setup (primera vez)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| S1 | setup.go:16 | `poné un nombre para tu primer tomo` | `poné un nombre para tu primer mundo` | P1 | — |
| S2 | setup_keys.go:190 | `Mi primer tomo` | `Mi primer mundo` | P1 | — |
| S3 | setup_view.go:141 | `enter: crear tu primer tomo` | `enter: fundar tu primer mundo` | P1 | — |
| S4 | setup_view.go:162 | `=== Tu primer tomo ===` | `=== Tu primer mundo ===` | P1 | — |
| S5 | setup_view.go:203 | `Poder abrir ` + label + ` desde tus tomos` | `Poder abrir ` + label + ` desde tus mundos` | P1 | — |
| S6 | setup_view.go:14 | `=== Primera vez ===` | `=== Tu llegada a este mundo ===` | P2 | — |
| S7 | setup_view.go / setup_auth.go (resto) | instalación, cuentas, errores | *(se mantienen: claridad durante la instalación)* | — | — |

### Now playing (opcional)

| # | Ubicación | Actual | Propuesta | P | Tests |
|---|---|---|---|---|---|
| N1 | nowplaying.go:109, nowplaying.go:112 | `▶ playing` | `▶ sonando` | P2 | — |
| N2 | nowplaying.go:115 | `⏸ paused` | `⏸ en pausa` | P2 | — |

## Decisiones abiertas para el usuario

- **D1: etiqueta del lanzador en el menú.**
  - (a) **Recomendada:** cambiar solo el prefijo en project_actions.go:48: `Cruzar el portal: Gentle Shell · Trabajo`. No hay que tocar la config, y los `config.yaml` que ya existen siguen andando.
  - (b) Usar el ejemplo literal `Cruzar el portal · Trabajo`. Para eso las etiquetas por defecto de internal/config/atelier.go:56,61 pasan a `Trabajo` / `Personal`. Cambian internal/config/atelier_test.go:62-67,340-341 y view_test.go:154-155. Los usuarios que ya tienen la etiqueta guardada en `~/.atelier/config.yaml` verían `Cruzar el portal · Gentle Shell · Trabajo` hasta que la editen. Además el flash F1 quedaría como `Portal abierto: Trabajo`.
- **D2: alcance P2.** Se puede aprobar solo P1: mundos/portal, 43 filas de la tabla. Cambian aserciones en 4 archivos de test (view_test, update_test, daily_messages_test, transcripts/mapping_test) y 1 golden (memory_browser_empty). O P1+P2: suma gremio/maná/tesoro, 23 filas más. Ahí se regeneran las 9 goldens y cambian los tests del monitor.
- **D3:** si W3 se aplica también a `cmd/atelier/main.go:32` (salida de `--version`), que hoy dice `Dragon Atelier — Mission Control for AI Workflows`.

## Impacto en tests (resumen para T4)

- Aserciones en `*_test.go` que cambian. **P1:** view_test.go:65,69-70,154-155 · update_test.go:286 · daily_messages_test.go:96,98 · internal/transcripts/mapping_test.go:110-112 · internal/config/atelier_test.go:62-67,340-341 (solo con D1-b). **P2:** view_test.go:156,159-161 (A2/A5/A7/A8) · daily_messages_test.go:100 · monitor_view_test.go:28-29,44-45,203 · monitor_regression_test.go:30-31 · monitor_test.go:156. Los comentarios que citan el texto viejo (update_test.go:246, monitor_*_test.go) conviene actualizarlos igual.
- Siguen pasando sin cambios: view_test.go:54-55 (`Dragon Atelier`), view_test.go:80 (`presioná Enter`), view_test.go:157-158,162 · monitor_test.go:166 (`Crónica`) · monitor_coverage_test.go:308 (usa la constante).
- Goldens (`-update`): agent_monitor_empty, agent_monitor_one_tile, agent_monitor_one_tile_subagents_expanded, agent_zoom, agent_replay_paused (solo P2) · memory_browser_empty (P1 por D5, P2 por D2) · memory_browser_populated, project_history_mixed, disk_usage_standard (solo P2).
- copy.go se declara "LOCKED (design §10)". Cambiar sus constantes y footers implica reabrir esa decisión de diseño. Este documento es la propuesta para hacerlo.
