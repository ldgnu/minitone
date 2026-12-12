# Rediseño de la UI — minitone

Plan de diseño sobre `HEAD 29c87c1`, rama `feat/apple-music`. Alcance: sólo `internal/ui` y los escenarios de `--screenshot`. Este documento no implementa código Go.

Stack que no se toca en este plan: bubbletea v1.3.10 + lipgloss v1.1.0, sin `charmbracelet/bubbles`.

Traducción de referencias: lazygit → modal de ayuda y confirmación inline; k9s → contador de resultados y breadcrumb; btop → paneles con borde y densidad; yazi → panel de preview fijo en la biblioteca; cliamp → pantalla única, hero del tema, tiempo grande, cola al costado y espectro.

## 1. Principios, grilla y sistema visual

### 1.1 Fuera de alcance (explícito)

- **Motores**: mpv por IPC y MusicKit/Apple. No se cambia `internal/player`, `internal/engine/apple`, `internal/source/*` ni `internal/app`.
- **Fuentes**: YouTube, Radio Browser, Navidrome, biblioteca local, favoritos, historial y playlists siguen con la misma semántica de datos.
- **Control headless/remoto tipo cliamp** (`status --json`, `toggle`, `next` por socket/CLI): es otra capa (`cmd/minitone`, `internal/app`), no UI. No entra en este plan.
- **No se migra de bubbletea/lipgloss** en la implementación de este plan (ver decisión 8a).

### 1.2 Grilla por zonas

Cinco zonas verticales, siempre en este orden. Ninguna se negocia: el player y el footer nunca desaparecen (hoy `View()` ya reserva ambos).

| Zona | 100×28 | 64×16 (compact) | 40×14 (narrow) |
|---|---:|---:|---:|
| 1. header | 1 | 1 | 1 |
| 2. tabs | 1 | 1 | 1 |
| 3. filtro + contador | 1 | 1 | 1 |
| 4. cuerpo | 21 | 10 | 8 |
| 5. player bar | 3 | 2 | 2 |
| 6. footer | 1 | 1 | 1 |
| **total** | **28** | **16** | **14** |

- `compact()` ya existe con `compactWidth = 76` y `compactHeight = 18` en `view.go`: se conservan.
- Player expandido (sección 3) a 100×28: header 1 + tabs 1 + filtro 1 + **cuerpo 13** + **player 11** + footer 1 = 28.
- Ancho útil: 1 celda de gutter izquierdo y 1 derecho. A 100 columnas, contenido = 98 celdas.
- Columnas internas: siempre se calculan con `lipgloss.Width`, nunca con `len()`. Los helpers existentes `fitTwo`, `truncate`, `truncateWidth`, `clipBlock` y `window` se conservan.
- El cuerpo nunca dibuja fuera de su rectángulo: el recorte final sigue siendo `clipBlock(...)` en `View()`.

### 1.3 Espaciado

Escala única: **0, 1 y 2 celdas**. Nada de 3+.

- Padding horizontal dentro de paneles: 1 celda.
- Separación entre paneles hermanos: 1 celda.
- Filas en blanco: sólo en welcome/hero, máximo 2 consecutivas. En listas y paneles: 0.
- Altura de fila de lista: 1. Sin filas de dos líneas.
- Un panel con borde consume 2 columnas y 2 filas (borde incluido en su medida).
- El borde es el separador: no se suma una línea `─` extra entre zonas.

### 1.4 Tres niveles tipográficos

La terminal no tiene fuentes: la jerarquía se hace con peso, color y posición.

| Nivel | Uso | Estilo |
|---|---|---|
| **H1 hero** | título del tema que suena; nombre en welcome | `Primary` (o `Highlight`) + bold, 1 línea, máx. `W−10`; una sola vez por pantalla |
| **H2 sección** | títulos de panel, grupo de resultados, encabezado de columna | `Primary`/`Highlight` + bold, 1 línea |
| **Lista** | filas de temas, valores de detalle | `Active`, sin bold |
| **Secundario** | artista, álbum, fuente, duración, ayudas | `Dimmed`; separador `·`; nunca bold |

Reglas: no se usa itálica ni subrayado (varían por terminal); no hay dos bold en la misma fila; el tiempo transcurrido es `Progress` + bold, la duración es `Dimmed`.

### 1.5 Color por estado, no decorativo

Sólo los 7 colores que ya define `Theme`: `Primary`, `Dimmed`, `Highlight`, `Active`, `Error`, `Progress`, `ProgressBg`.

| Estado | Color | Marca |
|---|---|---|
| sonando | `Progress` | `▶` / `❚❚` / `■` (`status.State.Icon()`) |
| fila seleccionada | `Highlight` + bold | `▸` (`CursorMark`) |
| favorito | `Highlight` | `★` |
| fuente disponible | `Primary` | texto normal |
| fuente no disponible | `Dimmed` | `✕` + `Hint` de `search.Source` |
| cargando | `Dimmed` | spinner de `spinnerFrames` |
| aviso ok/info | `Notice` (`Active`) | `·` |
| aviso warn | `NoticeWarn` (`Primary`) | `!` |
| aviso error | `NoticeError` (`Error`) + bold | `✗` |
| confirmación destructiva | `Error`/`Primary` | `!` + segunda pulsación |

No se usan fondos de color: los temas no definen background y pintar celdas rompe la estética de terminal limpia. El color no decora; sólo distingue estado, foco y selección.

### 1.6 Los 11 temas existentes

Nombres verificados en `themes.go`: `terminal`, `fallout`, `tokyonight`, `everforest`, `catppuccin`, `gruvbox`, `nord`, `kanagawa`, `dracula`, `monochrome`, `amber`.

Cómo conviven con el rediseño:

1. **No se agregan ni se quitan nombres.** `ThemeIndex` y la config siguen igual; quitar un tema rompería configuraciones existentes.
2. **Normalización semántica en `NewStyles`**: si un campo viene vacío, se usa un fallback (`Highlight → Primary`, `ProgressBg → Dimmed`, `Primary → Active`). Así ningún tema queda sin color de selección ni de progreso.
3. **`terminal`** deja de tener colores vacíos y pasa a ANSI-16 explícito: `Primary 6`, `Dimmed 8`, `Highlight 3`, `Active` default, `Error 1`, `Progress 2`, `ProgressBg 8`.
4. **`fallout` y `monochrome` dejan de ser idénticos.** `fallout` queda como fósforo verde CRT (`Primary #00FF41`, `Highlight #B6FFB6`, `Active #C8FFC8`, `Error #FF6B35`, `Progress #00FF41`, `ProgressBg #003300`). `monochrome` pasa a gris real (`Primary #E6E6E6`, `Dimmed #5A5A5A`, `Highlight #FFFFFF`, `Active #C8C8C8`, `Error #FF5F5F`, `Progress #B0B0B0`, `ProgressBg #333333`).
5. El nombre del tema **sale del header** (ver 5.2): `toggleTheme()` ya lo comunica con `okNotice("theme: …")`. No se pierde información y se gana contexto.

## 2. Mapa de pantallas con medidas en celdas

Medidas base: 100×28. Cuerpo = 21 filas. El player bar fijo (3 filas) y el footer (1) están siempre; no se repiten en cada pantalla.

### 2.1 Welcome

Cuerpo (21 filas × 98 celdas):

| Filas | Contenido |
|---|---|
| 1 | vacía |
| 2 | `minitone` — H1, bold, `Primary`, 1 línea |
| 3 | tagline `buscá y reproducí · youtube · radio · navidrome · local` — `Dimmed` |
| 4 | vacía |
| 5–13 | **tres paneles de 32×9** (borde incluido, interior 30×7), separados por 1 celda: 32+1+32+1+32 = 98 |
| 14 | vacía |
| 15–21 | `seguir escuchando` (H2) + hasta 5 filas de la cola/sesión, o checklist de setup |

Paneles:

1. **empezar** (32): `escribí un tema, artista o álbum`; `/youtube lofi`; `/radio jazz`; `/local flac`; `enter reproduce`; `a agrega a la cola`.
2. **fuentes** (32): una fila por fuente con estado real, leído de `search.Source` (`Enabled`, `Hint`), `libraryScanner.Len()`/`Scanning()` y `appleOK()`: `youtube · listo`, `radio · listo`, `navidrome · sin configurar`, `local · 412 temas`, `apple · ctrl+a`.
3. **atajos** (32): `? ayuda completa`, `ctrl+k ayuda`, `ctrl+b player grande`, `ctrl+j cola`, `ctrl+t tema`.

Estado vacío / primer arranque: si faltan mpv, yt-dlp, `library_paths` o Apple, el panel 2 y la fila 15 muestran el problema **con la acción concreta** (`instalá mpv`, `instalá yt-dlp`, `ctrl+s configurar/escancar`, `ctrl+a conectar`). Nunca queda el 70% de pantalla vacío como hoy.

Compact 64×16 (cuerpo 10): filas 1–2 hero; 3–6 estado de fuentes (4 filas); 7–10 acciones (4 filas). Sin paneles con borde.

Narrow 40×14 (cuerpo 8): filas 1–2 hero; 3–8 seis líneas: `escribí para buscar`, `/youtube term`, `enter reproduce`, `a agrega`, `? ayuda`, `ctrl+j cola`.

### 2.2 Búsqueda con resultados

La fila de filtro (global, fila 3 de la pantalla) muestra a la izquierda `› lofi` con caret y a la derecha el contador: `12 resultados · 4 fuentes`; mientras streamea, `⠋ 2/4 fuentes · 7 recibidos`; si una fuente falló, `✕ radio · r reintentar`.

Cuerpo (21 filas): grupos en el orden de `search.SourceOrder()`.

- Encabezado de grupo: `▸ YouTube (4)` — H2 `Primary`, contador `Dimmed`. 1 fila.
- Fila de tema: `mark` 2 celdas (`▸ ` seleccionada, `  ` normal) + título + meta alineada a la derecha.
- `M = min(38, W/3)` celdas para la meta a 100 y 64; a 40 se reduce a duración (5 celdas).
  - 100: `M=33`, título ≈ 62.
  - 64: `M=21`, título ≈ 38.
  - 40: sólo `3:24`, título ≈ 31.
- Meta completa: `Artist · Album · 3:24` (W ≥ 76); compacta: `Artist · 3:24` (56–75); narrow: `3:24` (<56). Reutiliza `songMeta(song, compact)`.
- Fuente fallida: última fila del cuerpo, `✕ Radio · r reintentar` en `Error`/`Dimmed` (no ocupa grupo propio).
- Ejemplo 100×28: YouTube (4)=5 filas, Radio (2)=3, Navidrome (5)=6, Library (1)=2 → 16 filas, 5 libres.

Estados vacíos:

- Buscando sin resultados aún: 1 línea centrada `⠋ buscando “x” · 2 fuentes` (`spinnerFrames`), player visible.
- Sin resultados: fila 1 `sin resultados para “x”` (`Primary`); fila 2 `probá otra ortografía o /youtube x · /radio x · /local x` (`Dimmed`); fila 3 `r reintentar · esc limpiar` si hubo fallas.
- Fuente fallida con resultados de otras: se conserva la notice de `retryNotice` (ya existe) y el contador sigue mostrando lo recibido.

### 2.3 Playing

Dos variantes, ambas con el player bar fijo.

**A. Idle con tema sonando (sin expandir), cuerpo 21:**

- W ≥ 88 (100): portada braille 20×8 en columnas 2–21, filas 3–10; info a la derecha (columnas 24–98): H1 título (fila 3), artista (4), álbum (5), `youtube · 320k · ★` (6), fila 7 vacía, `vol`/`shuffle`/`repeat` (8), fuente (9). `a continuación` (H2) filas 11–17: 6 temas. Filas 18–21 libres.
- W < 88: sin portada. Filas 3–5 hero (título, artista, álbum/fuente); filas 7–13 `a continuación` (6 temas); filas 14–17 acciones.

**B. Expandido** (`ctrl+b`): ver sección 3. Es la misma pantalla con el player de 3 → 11 filas y el cuerpo de 21 → 13.

Estado vacío (nada sonando): fila 3 `nada sonando` (`Primary`); fila 5 `la cola está vacía` (`Dimmed`); fila 6 `enter sobre un resultado · 1 Todo`; el resto queda para los paneles de welcome (no se duplica el hero).

### 2.4 Cola (tab 8)

Cuerpo 21:

| Fila | Contenido |
|---|---|
| 1 | `Cola · 12 temas · 43:18 · 3/12` (H2; duración total y posición) |
| 2–21 | 20 temas |

Fila: gutter 1 + índice 3 (`%3d `) + mark 2 (`♪ ` sonando / `▸ ` seleccionado / `  `) + título + meta a la derecha `M=33` a 100. A 100: título ≈ 59.

- Sonando: `♪` en `Progress`, índice `Dimmed`.
- Seleccionado: `Highlight` + bold.
- `J`/`K` reordenan el tema en la cola (ya existen `MoveUp`/`MoveDown`).
- Estado vacío: `la cola está vacía` (H2); `enter sobre un tema lo agrega`; `1 Todo · a agrega sin salir`. Footer contextual con `1`, `a`, `esc`.

### 2.5 Biblioteca (`PanelLibrary`)

Overlay que reemplaza el cuerpo, no el player. Cuerpo 21:

- Filas 1–20: tres paneles con borde y título en el borde superior, estilo yazi.
- Fila 21: estado (`412 temas · escaneado 3/3 carpetas` o `ctrl+s escanear`).

Anchos a 100: **18 / 26 / 52** + 2 gaps de 1 = 98 (+ gutters). Interior: 16 / 24 / 50.

- Izquierda (18): secciones de `libraryScanner.Groups()` — Artists, Albums, Folders, Recently added, Random.
- Centro (26): nombres del nivel (`lib.names`) o `sin nada indexado · ctrl+s escanear`.
- Derecha (52): temas del nivel (`lib.items`), fila con duración/álbum a la derecha.
- Panel enfocado: título `Highlight`; los otros `Primary`.
- `enter` avanza de nivel, `esc` retrocede (`handleEscape` ya lo hace), `a`/`A` encola, `d` olvida archivo faltante, `ctrl+s` reescanea.
- Narrow < 76: se conserva el drill-down de un solo panel actual (`libLevel`), sin tres columnas.
- Vacío: centro `configurá library_paths en config.json` si `Dirs()` está vacío; si hay dirs pero 0 temas, `ctrl+s para escanear`.

### 2.6 Ayuda (`PanelHelp`)

Modal flotante de **78×22**, centrado sobre la región de contenido (filas 2–27; a 100 columnas arranca en la columna 11). El header (fila 1) y el footer (fila 28) quedan visibles.

- Borde 2 filas/2 columnas; interior 76×20.
- Fila 2: título `atajos` (H2).
- Filas 3–19: **3 columnas de 24** + 2 separadores = 74, con 1 celda de padding a cada lado.
- Fila 20: pie `esc cerrar · ctrl+k`.
- Fila 21–22: borde/aire.

Grupos (generados desde `helpRows`):

1. **reproducir**: `space/x/c`, `z/b`, `n/p`, `←/→`, `+/-`, `m`, `v`.
2. **navegar**: `escribí`, `/`, `esc`, `tab/shift+tab`, `j/k ↑↓`, `g/G`, `enter`, `1–0`, `ctrl+b`.
3. **fuentes y listas**: `ctrl+j` Cola, `ctrl+l` Biblioteca, `ctrl+p` Playlists, `ctrl+a` Apple, `ctrl+s` rescan, `f` favorito, `i` detalles, `d` quitar, `X` vaciar cola, `a/A` agregar, `ctrl+t` tema, `?`/`ctrl+k` ayuda, `q` salir.

Si el alto es menor a 22 (64×16), el modal ocupa todo el cuerpo, 1 columna y scroll con `j/k` / `↑↓` (`panelCursor` ya existe). Si el ancho es menor a 60, 1 columna.

## 3. Player bar de altura fija y modo expandido

### 3.1 Barra fija: 3 filas siempre

No cambia de altura al empezar/parar: eso evita el reflow de la lista.

| Fila | Contenido |
|---|---|
| P1 | ` ▶ ♥ Midnight City — M83` a la izquierda; `1:42 / 4:04` a la derecha (11 celdas). Título truncado a `W − 11 − 4`. |
| P2 | barra de progreso de `W−2` celdas: llena `Progress`, knob `Highlight`, vacía `ProgressBg` (`renderProgress`). |
| P3 | ` vol ▮▮▮▯ 72%  ⇄  ↻1  queue 12  youtube` — `Dimmed`, separador doble espacio. |

- Sin duración (radio/stream): P1 derecha `live`; P2 vacía.
- Video (`m.player.VideoPlaying()`): P1 `🎬 title` + `video mode`, sin progreso.
- Compact (2 filas): P1 título + tiempo; P2 progreso + `vol … %`. Se ocultan fuente, shuffle, repeat y `queue` en ese orden. `TestPlayerBarCompactKeepsEssentials` exige que `youtube` no aparezca en compact: se respeta.
- Vacío: 3 filas iguales: P1 `■ nothing playing`; P2 vacía; P3 `escribí para buscar · ? ayuda`. Se conserva el literal `nothing playing` que verifica `TestPlayerBarAlwaysPresent`.
- `queue` y `%` se conservan (los verifica `TestPlayerBarShowsEverything`).

### 3.2 Expandido: 11 filas

Se activa con `ctrl+b` (`openPlayer()`), que ya existe y pide el thumbnail (`fetchThumb`) y arma `spectrumTick()`.

A 100×28, 11 filas:

| Fila | Contenido |
|---|---|
| 1 | regla `─ now playing ───` (`Progress`), derecha `ctrl+b cerrar` |
| 2–8 | **portada 22×7** + 1 + **info 46×7** + 1 + **cola 28×7** (22+1+46+1+28 = 98, más gutters = 100) |
| 9 | progreso `W−2` + tiempo a los extremos |
| 10–11 | **espectro de 2 filas** × 98 columnas, plegando `spectrum.BANDS = 96` |

- Portada: `coverArt` + `brailleImage` 22×7; sin imagen, una línea centrada `♪ title` (`Dimmed`).
- Info: título H1 (1), artista (2), álbum (3), `fuente · bitrate · ★` (4), vacía (5), `vol` (6), `⇄ ↻1 cola 12` (7).
- Cola: `a continuación` + 6 filas `▸ title · artist` truncadas a 26.
- El cuerpo queda en 13 filas y sigue mostrando la lista/pestaña actual: el player crece en el lugar, no abre otra pantalla.
- Requisito mínimo: 72×20. Si no se cumple, no se expande y se muestra `player grande necesita 72×20` (notice corto), conservando la barra de 2/3 filas.
- Al colapsar se vuelve a 3 filas (2 en compact) **sin** dejar una fila de espectro congelada.

### 3.3 Espectro: sólo expandido

Hoy `spectrumTick()` ya se arma únicamente con `bigPlayer`, pero `View()` agrega una fila si `barsLive()` es verdadero, y `m.bars` conserva el último frame al cerrar. Se elimina esa fila de `View()`/`barsLive()` en modo normal y se limpia `m.bars` al colapsar. La captura PulseAudio arranca siempre en `app.go` (`spectrum.Start`): cambiarla es capa app y queda fuera de alcance; se documenta el costo.

## 4. Keymap: un input, contextos y footer

### 4.1 Un solo input

El filtro de la fila 3 es el único campo de texto. `/` sólo le da foco; escribir desde la lista cae al filtro (`handleListKey` ya lo hace con `isPrintable`). `FocusSearch` / `FocusList` (`model.go`) se conservan: en `FocusSearch` toda tecla imprimible se escribe; en `FocusList` viven los atajos de una tecla.

Semántica del filtro por pestaña (hoy incompleta, ver 5.1): Todo busca en fuentes; Apple recarga catálogo (`refreshApple(m.search.term)`); Cola/Favs/Hist/Playlists filtran localmente las filas ya cargadas.

### 4.2 Atajos por contexto

| Contexto | Teclas |
|---|---|
| Global | `ctrl+c` salir, `?` / `ctrl+k` / `ctrl+/` ayuda, `tab` / `shift+tab` pestaña, `ctrl+t` tema, `ctrl+b` player, `ctrl+s` rescan, `ctrl+a` Apple, `ctrl+v` video |
| Filtro (`FocusSearch`) | escribir, `backspace`, `esc` salir del filtro (no borra), `enter` reproducir, `tab` pestaña, flechas mover |
| Lista (`FocusList`) | `j/k` `↑↓`, `g/G` inicio/fin, `enter` abrir/reproducir, `/` filtrar, `a` encolar, `A` encolar todo, `f` favorito, `i` detalles, `d` quitar, `X` vaciar, `J/K` reordenar, `n/p` `z/b` next/prev, `x/c` pausa, `v` stop, `m` mute, `space` pausa, `1–0` pestañas |
| Panel | `enter`, `a/A`, `f`, `d`, `J/K`, `esc`, y por panel: `r/R` playlists, `ctrl+s` biblioteca |
| Confirmación | la misma tecla otra vez ejecuta; `esc` o cualquier otra tecla cancela |
| Player grande | `ctrl+b` cerrar, transporte y volumen iguales |

`ctrl+k` es nuevo. `KeyMap` tiene un solo `binding` por acción: se agrega `HelpAlt` (configurable como `help_alt`) y se resuelve junto a `HelpKey`, igual que hoy `?` convive con `ctrl+/`.

### 4.3 Footer que cambia con el foco

Se genera desde `hintsFor()` / `panelHints()` / `noticeHints()`, con prioridad y ancho:

- W ≥ 76: hasta 6 hints.
- 56–75: hasta 4.
- < 56: hasta 3.
- Si hay notice activa: reemplaza los hints por el texto + acción (comportamiento actual de `renderHints`).
- Si hay confirmación pendiente: reemplaza todo por `! vaciar la cola (12) · X de nuevo · esc cancela`.

Ejemplos:

- Filtro: `escribí buscar · tab pestaña · esc salir · ctrl+b player · ? ayuda`.
- Lista: `j/k mover · enter abrir · / filtrar · a cola · f favorito · ? ayuda`.
- Cola: `j/k mover · J/K reordenar · enter reproducir · d quitar · X vaciar · esc volver`.
- Biblioteca: `enter abrir · a encolar · d olvidar · ctrl+s escanear · esc volver`.

### 4.4 Modal de ayuda agrupado

`helpRows()` deja de ser una lista plana: se estructura en tres grupos (2.6) y se renderiza en 3 columnas a 78×22; `helpLabel` sigue traduciendo `left/right/up/down/space` a símbolos. En compacto, una columna con scroll.

## 5. Feedback

### 5.1 Contador de resultados

- En la fila del filtro, a la derecha: `12 resultados · 4 fuentes`; durante el stream, `⠋ 2/4 fuentes · 7 recibidos`; filtrado local, `7 de 37`.
- **Gap verificado**: `tabRows()` no aplica `m.search.term`; `switchTab()` fija `m.search.restrict = m.tabScope()` y `tabScope()` devuelve `"apple"` para **toda** pestaña que no sea Todo. Por eso hoy Cola/Favs/Hist no filtran ni muestran “7 de 37”.
- Se agrega un filtro local en `tabRows` (o un helper `filteredTabRows`) que compara título/artista/álbum en minúsculas; el contador usa el largo filtrado y el total de `tabListLen()`.
- Apple sigue mostrando su total de catálogo tras `refreshApple`; el filtro de caja es el mismo texto.
- No se agrega una fila nueva: el contador vive en la fila 3 que ya existe.

### 5.2 Breadcrumb en el header

Hoy el header muestra `minitone <tema>` a la derecha; el tema es redundante porque `toggleTheme()` ya lo anuncia con `okNotice("theme: …")`. Se reemplaza por contexto:

- `minitone › Todo › “lofi”`
- `minitone › Songs › Instant Crush`
- `minitone › Cola`
- `minitone › Biblioteca › Artists`

Reglas: separador `›`; ancestros `Dimmed`; segmento actual `Primary` + bold; ancho máximo `W − width(brand) − 2`; si no entra, se colapsa a `‹ actual` (mismo criterio que `renderHeader` usa hoy para no empujar el título).

### 5.3 Notices existentes

`notice.go` ya está resuelto: `infoNotice`, `okNotice`, `warnNotice`, `errorNotice`, `retryNotice`, con `noticeKind`, TTL y `retryable`. No se reescribe. Sólo se usa:

- `okNotice` para acciones completadas (encolar, favorito, tema, volumen).
- `warnNotice` para degradaciones (Apple sin conectar, video mode).
- `retryNotice` para fallas de fuente, con `r` como retry (ya cableado en `handleKey`).
- `errorNotice` sticky para mpv ausente o error de reproducción.

### 5.4 Confirmación de destructivos

Acciones: `X` vaciar cola, `d` borrar playlist, `d` quitar tema de playlist, `d` olvidar archivo faltante, descartar sesión restaurada.

Estado: `confirm { action, at }` con TTL 3 s, expirado en `onTick` (el tick de 200 ms ya existe). Primera pulsación: no ejecuta; muestra en el footer/notice `! vaciar la cola (12 temas) · X de nuevo para confirmar · esc cancela`. Segunda pulsación de la misma tecla dentro del TTL: ejecuta. Cualquier otra tecla o `esc`: cancela. No hay modal: es lazygit inline.

**Impacto en tests**: `TestListFocusActions` subtests `"X clears the queue"` pulsa `X` una vez y espera la cola vacía. Debe pasar a dos pulsaciones + un subtest de cancelación/TTL. Revisar también los tests que pulsan `d` una vez (`TestQueuePanelKeys`, `TestPlaylistsDelete`) y actualizarlos al flujo de confirmación.

### 5.5 Estado de carga por fuente

- Fuente pendiente: `⠋` + alias (`sourceAlias`) en el contador y en el panel de fuentes de welcome.
- Fuente con resultados: contador del grupo `▸ YouTube (4)`.
- Fuente fallida: `✕` + `Hint`/error y `r reintentar`; no se oculta (hoy `renderSources` era el único lugar que lo hacía y está muerto).
- Biblioteca: `scanning…` en la fila de estado; `412 temas` al terminar (`library.Scanner.Scanning()` / `Len()`).
- Apple: `loading…` ya está en `renderTabBar`; se conserva y se mueve al breadcrumb/filtro si la barra se compacta.

## 6. Mapa de reutilización

| Archivo / símbolo | Acción | Detalle |
|---|---|---|
| `styles.go` (`Styles`, `NewStyles`) | **conservar y extender** | Agregar `Hero`, `Box`/`BoxFocused`, `Confirm`; conservar `Chip*`, `SearchBox*`, `Progress*`, `Notice*`, `PanelTitle`. Aplicar fallbacks de 1.6. |
| `themes.go` (`Theme`, `themes`, `ThemeIndex`) | **conservar y normalizar** | Mismos 11 nombres; arreglar `terminal` vacío y diferenciar `fallout`/`monochrome`. |
| `notice.go` | **conservar intacto** | Ya resuelto: kinds, TTL, retry. |
| `screenshot.go` (`Scenarios`, `Screenshot`) | **conservar y extender** | Agregar `welcome-playing` y `confirm`. Sigue siendo el arnés de aceptación. |
| `view.go` | **reescribir** | `View()` con grilla de 1.2, header con breadcrumb, player fijo, footer; borrar muertas (abajo). |
| `panels.go` | **reescribir la capa de render** | `renderListPanel`, `renderEmptyPanel`, `renderHelpPanel`, `renderLibraryPanel`, `renderDetailsPanel`, `renderPlaylistsPanel`; conservar handlers (`handlePanelKey`, `handleLibraryPanelKey`, `handlePlaylistsPanelKey`) y la lógica de cola/favoritos. |
| `tabs.go` | **conservar datos, reescribir render** | Se quedan `tabRows`, `tabCursor`, `tabListLen`, `switchTab`, `stepTab`, `tabByDigit`, `activateTab`, `tabIsApple`. Se reescriben `renderTabBar`, `renderTabContent`, `renderRows`, `emptyState`. Agregar filtro local y contador. |
| `player_view.go` | **conservar mecánica, reescribir render** | Se quedan `spectrumTick`, `drainSpectrum`, `spectrumFrame` (42 ms), `openPlayer`, `artworkURL`, `coverSize`, `playerStatus`. Se reescriben `renderPlayerPanel`, `playerInfo`, `queueColumn`, `progressLine`, `renderSpectrum`. |
| `keys.go` | **conservar y extender** | `KeyMap`, `binding`, `Apply`, `resolve`; agregar `HelpAlt`; `helpRows` agrupado; `hintsFor` con prioridad por ancho. |
| `handle.go` | **conservar y extender** | Un solo dispatcher (`handleKey`, `handleGlobalKey`, `handleEscape`); agregar `ctrl+k` y el estado de confirmación. |
| `update.go` | **conservar** | Toda la lógica de búsqueda/reproducción/cola; sólo agregar expiración de confirmación en `onTick` y limpieza de `bars` al colapsar. |
| `model.go` | **conservar** | `Focus`, `Deps`, `Model`, `New`, canales y mensajes; agregar el campo de confirmación. |
| `library.go`, `playlists.go`, `apple.go`, `refresh.go` | **conservar lógica** | Drill-down, refresh, shelves y mensajes; sólo adaptar el render del panel. |
| `thumbnail.go`, `helpers.go`, `sanity`/tests | **conservar** | `fetchThumb`, `songMeta`, `formatAgo`, `formatSeconds`. |

**Borrar**: `renderResults`, `renderIdle`, `renderNoResults` y `renderSources` en `view.go` (~250 líneas). No se llaman desde `View()`: el flujo actual es `renderTabContent → renderRows`; `renderResults`/`renderIdle` sólo se referencian entre sí y `renderSources` no tiene llamador. También se elimina la fila de espectro de `View()`/`barsLive()`.

**Nuevos, acotados**: `layout.go` (constantes de grilla, `box(title,w,h)`, `breadcrumb()`), `confirm.go` (estado y transición). Nada más.

**Assets**: los PNG inspeccionados (`screenshot-welcome.png`, `screenshot-playing.png`, `screenshot-queue.png`, `screenshot-help.png`) muestran la fila de fuentes de un layout anterior (no el tab bar actual). Regenerar **todos**, como mínimo `queue` y `help`, al cerrar la fase 6.

**Tests**: se conservan como red de seguridad `TestViewNeverOverflows`, `TestPlayerBarAlwaysPresent`, `TestPlayerBarShowsEverything`, `TestPlayerBarCompactKeepsEssentials`, `TestCompactThreshold`, `TestResultsScrollToKeepSelectionVisible`, `TestNarrowTabBarShowsPosition`. Actualizar los de destructivos (5.4) y los asserts de texto de `emptyState` si cambia la copia.

**No se toca**: `internal/player`, `internal/engine/apple`, `internal/source/*`, `internal/app`, `internal/spectrum`, MPRIS, `cmd/minitone`.

## 7. Fases de implementación con aceptación medible

Criterio transversal en todas las fases: `TestViewNeverOverflows` debe pasar para **todos** los `Scenarios` en 40×12, 50×16, 64×16, 76×18, 80×24, 100×30, 120×40 y 200×50: ninguna línea supera `w` celdas y no se emiten más de `h` líneas. Los escenarios nuevos se agregan a `Scenarios` para que ese test los cubra.

### Fase 0 — Baseline y arnés

- Regenerar assets actuales; agregar escenarios `welcome-playing` y `confirm`.
- Aceptación:
  - `go run ./cmd/minitone --screenshot help 100 28 tokyonight` muestra el tab bar actual (`1 Todo … 0 Hist`), no la fila vieja `all youtube radio navidrome local`.
  - `--screenshot compact` y `--screenshot narrow` no desbordan.
  - `go test ./internal/ui` pasa sin cambios de comportamiento.

### Fase 1 — Grilla, header, filtro y footer

- Implementar 1.2–1.4, breadcrumb (5.2) y footer contextual (4.3).
- Aceptación:
  - `--screenshot welcome 100 28 tokyonight`: fila 1 con `minitone › …` (sin nombre de tema); fila 3 con el filtro; filas 25–27 player; fila 28 footer.
  - `--screenshot search 100 28 tokyonight`: footer contiene `j/k mover` (foco lista); `--screenshot welcome` contiene `escribí` (foco filtro).
  - `--screenshot search 40 14` no muestra más de 3 hints y ninguna línea excede 40.

### Fase 2 — Player bar fija

- Implementar 3.1.
- Aceptación:
  - `--screenshot playing 100 28 tokyonight`: exactamente 3 filas de player (25–27) con `Midnight City`, `M83`, `1:42`, `4:04`, `%`, `queue`; título en una sola línea.
  - `--screenshot playing 64 16`: player de 2 filas, conserva título y `%`, **no** muestra `youtube`.
  - `--screenshot welcome 100 28`: `■ nothing playing` sigue presente.
  - `TestPlayerBarShowsEverything` y `TestPlayerBarCompactKeepsEssentials` pasan sin cambios.

### Fase 3 — Player expandido y espectro

- Implementar 3.2–3.3.
- Aceptación:
  - `--screenshot bigplayer 100 28 tokyonight`: player de 11 filas; portada 22, info 46, cola 28; 2 filas de espectro; `a continuación` con 6 temas.
  - `--screenshot bigplayer 64 16`: no se expande; no hay overflow; aparece `player grande necesita 72×20`.
  - `--screenshot playing 100 28`: no hay fila de espectro en modo normal (0 bloques `▁…█`).
  - Colapsar tras `bigplayer` no deja barras congeladas (test unitario + escenario).

### Fase 4 — Welcome y playing idle

- Implementar 2.1 y 2.3A.
- Aceptación:
  - `--screenshot welcome 100 28 tokyonight`: filas 5–13 con 3 paneles de 9 filas; no hay más de 2 filas en blanco consecutivas; las 21 filas del cuerpo tienen contenido o separación deliberada.
  - `--screenshot welcome-playing 100 28`: H1 en la fila 3 del cuerpo con el título, artista, álbum y fuente; portada sólo si `W ≥ 88`.
  - `--screenshot welcome 64 16` y `40 14`: sin paneles, sin overflow, con acción sugerida.

### Fase 5 — Listas, cola, biblioteca y ayuda

- Implementar 2.2, 2.4–2.6 y contador/breadcrumb de 5.1–5.2.
- Aceptación:
  - `--screenshot search 100 28`: `▸ YouTube (4)` y `12 resultados`; una fila por tema, meta alineada a la derecha; sin resultados muestra las 3 líneas con acción.
  - `--screenshot queue 100 28`: fila 1 `Cola · N temas`; 20 filas; `♪` en el tema actual.
  - `--screenshot library 100 28`: tres paneles 18/26/52 con borde; estado en la fila 21; vacío con `ctrl+s`.
  - `--screenshot help 100 28`: modal 78×22, 3 columnas, pie `esc cerrar · ctrl+k`.
  - Repetir los cuatro en 40×14: sin overflow; biblioteca y ayuda caen a 1 columna/pane.

### Fase 6 — Keymap, confirmación, temas y cierre

- Implementar 4.2 (ctrl+k, g/G), 5.4, normalización de temas (1.6) y regenerar assets.
- Aceptación:
  - `--screenshot confirm 100 28`: footer `! vaciar la cola (N) · X de nuevo · esc cancela`; no se vació nada.
  - Test actualizado: 1.ª `X` no vacía, 2.ª `X` vacía, `esc` entre ambas cancela.
  - `--screenshot help 100 28` lista `ctrl+k`.
  - Los 11 temas renderizan `--screenshot search 100 28 <tema>` con selección y progreso visibles; `fallout` y `monochrome` se distinguen; `terminal` tiene color de selección.
  - Assets `screenshot-*.png` regenerados y sin la fila de fuentes vieja.

## 8. Decisiones abiertas (con recomendación)

### (a) bubbletea v1 vs v2

**Recomendación: quedarse en v1.3.10 para este rediseño.**

- v2 aporta cursor real y *synchronized output*, que ayudarían al redibujo del espectro; pero cambia el modelo de eventos (`tea.KeyMsg` deja de ser el string que hoy usa `handleKey`), la interfaz de `Model`/`Cmd` y el renderer. Toda la capa UI y ~75 funciones `Test` de `internal/ui` dependen de esa semántica.
- El rediseño no necesita cursor real: el filtro es de una línea y el caret `█`/`▌` actual alcanza.
- Mitigación de CPU: espectro sólo en expandido, tick de 42 ms (`spectrumFrame`) ya limitado a `bigPlayer`, y sin repintar una fila extra en modo normal.
- Revisión posterior: hacer un spike aislado de v2 al terminar la fase 6 y medir CPU con `bigplayer` abierto; si el redibujo es el cuello, evaluar la migración como cambio separado, no dentro de este plan.

### (b) seguir sin `charmbracelet/bubbles` o adoptar `textinput`/`list`

**Recomendación: seguir sin bubbles.**

- El valor del filtro actual es que convive con el foco: en `FocusSearch` toda tecla se escribe; en `FocusList` una tecla imprimible que no es atajo cae al filtro (`handleListKey`). Un `textinput` impone su propio manejo de foco/cursor y habría que puentearlo.
- `list` no cubre encabezados de grupo, columna de marca (`♪`/`▸`), meta alineada a la derecha ni el cursor compartido con la cola (`tabCursor`).
- El input actual es de una línea y ya maneja ancho, caret y `backspace`; el costo de mantenerlo es menor que el de integrar dos componentes que no modelan el caso.
- Se reconsidera sólo si se migra a v2 (donde `textinput`/`list` v2 podrían simplificar el cursor real).

### (c) los 11 temas

**Recomendación: mantener los 11 nombres, normalizar y diferenciar; no agregar temas ni editor.**

- Quitar nombres rompe `ThemeIndex` y configuraciones existentes; agregar campos nuevos a `Theme` obliga a tocar 11 entradas y no aporta estado que los 7 colores actuales no cubran.
- `terminal` con colores vacíos impedía la codificación por estado; se resuelve con ANSI-16 explícito y fallbacks en `NewStyles`.
- `fallout` y `monochrome` eran idénticos; se separan (verde CRT vs gris real) sin cambiar sus nombres.
- El tema deja de ocupar el header (breadcrumb) y se anuncia por `okNotice`, como ya hace `toggleTheme`.

### (d) espectro siempre visible vs sólo en expandido

**Recomendación: sólo en expandido; configurable más adelante.**

- El espectro se dibuja a 24 fps (`spectrumFrame = 42 ms`) y bubbletea v1 repinta la pantalla completa en cada frame; una fila permanente paga ese costo todo el tiempo, incluso sin música.
- La captura PulseAudio (`spectrum.Start`) corre desde `app.go` aunque no se dibuje; apagarla es capa app (fuera de alcance). Lo que sí controla la UI es el tick y el repintado.
- Con el tick limitado a `bigPlayer` y sin la fila de `barsLive()` en `View()`, el modo normal no gasta frames.
- Si Javi quiere la fila permanente, se agrega después una config `spectrum: "expanded" | "always" | "off"` con default `expanded`; no entra en este plan.
