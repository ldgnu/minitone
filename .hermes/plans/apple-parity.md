# Paridad con la web de Apple Music

Objetivo: que un usuario de minitone no sienta que le falta la web. Todo lo de abajo sale de leer
`internal/engine/apple/musickit.go` y de contrastar con MusicKit REST v1. Nada de esto es código.

## 1. Inventario: qué hay hoy

`musickit.go` expone, todo vía `mk.api.music(...)` (GET, con developer token y media-user-token
inyectados por MusicKit JS):

- `stateJS`: estado del player, cola, cuenta, storefront. `accountJS`, `signOutJS`.
- Transporte: `playPauseJS`, `autoplayJS`, `nextJS`, `prevJS`, `seekJS`, `volumeJS`, `eqJS`,
  `shuffleJS`, `repeatJS`, `jumpJS`.
- `playItemJS`, `queueNextJS`, `queueLaterJS` (estos dos últimos sin superficie en UI).
- `libraryJS`: `/v1/me/library/{songs,albums,playlists}` (limit 100) + `/v1/me/recent/played` (10).
- `searchJS`: `/v1/catalog/{sf}/search` con songs/albums/playlists/artists, limit 12.
- `collectionJS`: tracks de álbum o playlist, resolviendo ids `l.`/`p.` contra `/v1/me`.
- `recommendationsJS`: `/v1/me/recommendations` = "Nueva música".

Es decir: **buscar, mirar biblioteca, reproducir, encolar, EQ**. La app es un reproductor con dos
listas. La web es un catálogo navegable con escritura.

## 2. Gaps

| Feature | Endpoint(s) | Valor | Esf. | Riesgo | Nota |
|---|---|---|---|---|---|
| Charts / top songs-albums | `GET /v1/catalog/{sf}/charts?types=songs,albums,playlists&chart=most-played` | alto | S | bajo | GET puro, cacheable, sin usuario |
| Historial real + heavy rotation | `GET /v1/me/history/recently-played`, `/v1/me/history/heavy-rotation` (`offset`) | alto | S | bajo | Rompe el tope de 10 de `recent/played` |
| Detalle de álbum/playlist | `GET /v1/catalog/{sf}/albums/{id}?include=tracks,genres&extend=editorialNotes`; igual para playlists | alto | S | bajo | releaseDate, copyright, editorialNotes, `audioTraits` |
| Búsqueda con sugerencias | `/v1/catalog/{sf}/search/suggestions`, `/search/hints` | medio | S | bajo | Barato; mejora el panel de búsqueda |
| Página de artista | `/v1/catalog/{sf}/artists/{id}`, `/artists/{id}/albums`, `/view/top-songs`, `/view/similar-artists` | medio | M | bajo | 3-4 llamadas por página, conviene cachear |
| Browse / Listen Now | no hay endpoint editorial vigente (`moods` y `filter[featured]` se retiraron). Queda `recommendations` + `heavy-rotation` | medio | S/M | medio | Las shelves editoriales no se pueden reconstruir; sí un "Para vos" con dos fuentes |
| Love / rating | `GET|PUT|DELETE /v1/me/ratings/songs/{id}` (`attributes.value: 1|-1`) | alto | S | medio | Escritura: `api.music` no sirve, ver §5 |
| Biblioteca de escritura | `PUT|DELETE /v1/me/library?ids[songs|albums|playlists]={id}` | alto | M | medio | Una sola función cubre los tres tipos |
| Playlists CRUD | `POST /v1/me/library/playlists`, `POST .../{id}/tracks`, `DELETE .../{id}/tracks/{trackId}`, `PUT .../{id}/tracks` (reordenar) | alto | M/L | medio | **Renombrar no está documentado**: no prometerlo sin verificar |
| Letras | `GET /v1/catalog/{sf}/songs/{id}/lyrics` (TTML) | medio | S/M | bajo | Requiere parsear TTML a texto plano |
| Radio / estaciones en vivo | `setQueue({station})` sobre ids `ra.`; `GET /v1/catalog/{sf}/stations/{id}` | bajo | M | alto | No hay seed público "radio desde este tema"; sólo estaciones curadas y Apple Music 1 |
| Sing / Atmos / lossless | `audioTraits` en el detalle | no aplica | — | — | Del lado del player sólo hay AAC 256 (EME/Widevine). Se puede *mostrar* el dato, no reproducirlo |
| Exponer `queueNext`/`queueLater` | ya existe | medio | S | bajo | Jugada gratis: el motor ya lo tiene, la UI no |

## 3. Orden en tres cortes

**Corte 1 — paridad mínima útil.** Charts, historial real, detalle de álbum/playlist, y exponer
`queueNext`/`queueLater` en la UI. Todo son GETs sobre infraestructura que ya funciona
(`results`, `evalJSON`, mapeo a `Track`), sin tocar autenticación ni escritura. Con esto la app deja
de ser "un buscador con biblioteca": entrás, ves qué suena hoy, qué escuchaste, y podés abrir un
álbum y leer de qué se trata. Es el 80% de la sensación de "está todo" por ~1/3 del esfuerzo total.

**Corte 2 — curaduría.** Love, biblioteca de escritura (guardar/quitar canción, álbum, playlist) y
CRUD de playlists propias. Va después **porque todas comparten un mecanismo nuevo**: `api.music` es
GET-only, así que toda mutación necesita `fetch` crudo con los dos tokens, manejo de 401/403,
confirmación en UI y refresco de la lista. Pagar eso una vez y colgarlo de tres features rinde más
que hacer tres veces el mismo plumbing. Además son las features donde el usuario nota que le
*escriben* en su cuenta: mejor con el resto del modelo ya estable.

**Corte 3 — descubrimiento.** Página de artista, sugerencias de búsqueda, "Para vos" (recommendations
+ heavy rotation como shelves), letras, radio. Artista es el de mayor superficie de UI nueva
(página con tres paneles); radio es el de mayor riesgo y menor retorno, y va último a propósito.

**Afuera de estos tres cortes:** radio desde un tema, Sing, reproducción lossless/Atmos, video,
Replay, social. Ver §6.

## 4. Por corte: archivos y test

### Corte 1
- `internal/engine/apple/musickit.go`: nuevas `chartsJS`, `historyJS`, `albumJS`, `playlistJS`
  (las dos últimas pueden compartir `detailJS` con un parámetro de tipo). En `engine.go`, métodos
  `Charts()`, `History()`, `Album(id)`, `Playlist(id)`, siguiendo el molde de `Collection`/`Search`
  (`evalJSON` → `[]Track`).
- `internal/source/apple/client.go`: `Charts(ctx)`, `History(ctx)`, `AlbumDetail(ctx, id)`. Ojo:
  `Client` hoy devuelve `models.Song`; el detalle necesita un struct nuevo (fecha, copyright, notas)
  o campos opcionales en `models.Song` — decidir antes de escribir la UI.
- `internal/ui`: una tab `tabCharts` + `appleTab` correspondiente en `tabs.go` (el `tabSpec` ya
  amarra label, dígito y fuente, así que una tab nueva es una entrada en el array, no una pantalla).
  El detalle va como panel en `panels.go`, reusando el patrón del panel de confirmación.
- Test sin sesión: extender `fakeEngine` (`client_test.go`) con `Charts`/`History`/`Album` y table
  tests de mapeo a filas. Para las JS, un `testdata/*.json` con un envelope de charts y de historial
  grabado una vez, evaluado contra el mapeo; el test de `tabs.go` que ya camina las tabs
  (`TestTabWalksTheTabs`) cubre que la nueva sea alcanzable por teclado.

### Corte 2
- `internal/engine/apple/musickit.go`: `rateJS`, `libraryWriteJS(kind, id, add|remove)`,
  `playlistCreateJS`, `playlistAddTracksJS`, `playlistRemoveTrackJS`. Ninguna usa `mk.api.music`:
  son `fetch` con `Authorization: Bearer <developerToken>` y `Music-User-Token: <musicUserToken>`,
  leídos de `MusicKit.getInstance()` en el momento de la llamada (no capturados una vez).
  Un helper JS compartido (`mkWrite(path, method, body)`) que devuelva `{ok, status, err}` para que
  Go distinga 401 (token vencido → reintentar) de 403 (sin suscripción) de 5xx.
- `internal/source/apple/client.go`: `Rate(ctx, id, value)`, `AddToLibrary`, `RemoveFromLibrary`,
  `CreatePlaylist(ctx, name, tracks)`, `AddTracks`, `RemoveTrack`. Todos `error`-only o con el id
  nuevo. Tras una escritura exitosa, invalidar el cache de `library()` (hoy se memoiza) o la tab de
  biblioteca miente hasta el próximo arranque.
- `internal/ui`: en `playlists.go` (que ya tiene teclas `r`/`R`/`q`) agregar `a` agregar, `d`
  quitar, `n` nueva playlist, `l` love. En la tab Liked, reusar `tabFavorites` como espejo de
  ratings: hoy son entidades distintas y confundirlas es el bug más probable de este corte.
- Test: `fakeEngine` con `libraryWriteErr` y un contador de llamadas — el test central es "una
  escritura fallida no debe reflejarse en la lista optimista" y "un 401 dispara un solo reintento".
  El mapeo de errores se testea en Go puro (sin JS) recibiendo los `{ok,status,err}` de un envelope
  fijo.

### Corte 3
- `internal/engine/apple/musickit.go`: `artistJS` (artist + albums + top-songs + similar en un
  `Promise.all`, tolerante a que falle una), `suggestionsJS`, `homeJS` (recommendations +
  heavy-rotation en paralelo), `lyricsJS` (devuelve TTML crudo), `stationsJS`.
- `internal/source/apple/client.go`: `Artist(ctx, id)`, `Suggest(ctx, term)`, `Home(ctx)`,
  `Lyrics(ctx, id)`, `Stations(ctx)`.
- `internal/ui`: la página de artista es lo único de todo el plan que no entra en una tab ni en un
  panel: necesita una vista con foco propio (discografía scrolleable + top songs). Si el diseño de
  una sola lista se respeta, entra como panel con dos sub-listas, no como pantalla nueva.
  Letras: panel a pantalla completa sobre el player, sin scroll sync.
- Test: `fakeEngine` con top-songs y álbumes parciales (una llamada que falla de las cuatro, para
  probar que la página igual se dibuja). Letras: un TTML de fixture con dos líneas y el parser
  testeado aparte, sin red.

## 5. Riesgos

- **`api.music` es GET-only.** Esto es el hecho que ordena todo el plan: las escrituras no pasan por
  el mismo camino que las lecturas y necesitan su propio helper, su propio manejo de errores y sus
  propios tests. Si se intenta estirar `mk.api.music` con un method, no va a funcionar.
- **Tokens.** El developer token lo maneja MusicKit; el media-user-token lo refresca MusicKit cuando
  *él* hace la llamada. Un `fetch` crudo con tokens capturados al inicio funciona una hora y después
  401. Leerlos en cada llamada y reintentar una vez en 401.
- **403 con suscripción vencida.** El código ya trata este caso en `libraryJS`: el body trae
  `errors` en vez de `data` y `detail` nombra el privilegio. Las escrituras tienen que repetir ese
  tratamiento; un 403 silencioso acá se ve como "se guardó" y no se guardó.
- **Rate limits.** No hay número publicado; Apple responde 429 sin `Retry-After` confiable. Las
  páginas de artista (4 llamadas) y el historial paginado son los que más pegan. Cachear por sesión
  y no refrescar shelves en cada tecla.
- **Sin sesión.** `Connect` ya exige `mkAuthorized`; todo lo de §2 falla igual, con el mismo estado
  de "sin sesión". El riesgo real es el otro: con sesión pero sin suscripción, los endpoints `/me/`
  devuelven listas vacías y los de catálogo siguen andando. La UI tiene que distinguir "no hay nada
  guardado" de "no podés guardar".
- **Renombrar playlist** puede no existir en la API. Verificar antes de incluirlo en el corte 2; si
  no está, es crear una nueva y copiar tracks, que es peor que no ofrecerlo.

## 6. Fuera de alcance

- **Radio desde un tema/artista**: no hay endpoint público de seed. Ofrecer sólo estaciones
  existentes y Apple Music 1, y decirlo así en la UI.
- **Sing, karaoke, spatial audio, lossless/Atmos**: el player es AAC 256 por EME/Widevine. Se puede
  mostrar el `audioTraits` del álbum como dato; reproducirlo, no.
- **Video, Music videos, Replay, social/following, Apple Music Classical.**
- **Sync de letras palabra por palabra** (el TTML lo permite, pero es un proyecto aparte).
- **Subida de archivos propios / match**: eso es iTunes Match, no MusicKit.
