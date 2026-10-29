# Apple Music en minitone + player estilo climat

Rama: `feat/apple-music` (worktree `/home/ldgnu/Proyectos/minitone-apple`).
Base: minitone. Referencias: `SoftARV/Slipmat` (arquitectura + UI climat),
`k1y0miiii/applemusic-tui` (motor Go ya probado en esta máquina, MIT).

## Por qué no copiamos Slipmat entero

Slipmat son tres procesos (GTK + TUI → socket Unix → daemon → sidecar Electron)
porque tiene dos clientes sobre el mismo estado. Nosotros tenemos un cliente:
no hay nada que compartir, así que el daemon solo agregaría un socket que se
puede colgar. Lo que sí copiamos es lo que resuelve el problema real:

- el audio lo reproduce music.apple.com dentro de un Chromium oculto (Widevine),
- el control va por MusicKit sobre CDP,
- los tokens se cosechan en vivo del propio MusicKit, nunca se persisten,
- el visualizador **escucha** el monitor del sink, no le preguntamos al player.

## Arquitectura resultante (un proceso)

```
minitone (TUI, Bubble Tea)
├── internal/engine/apple   Chromium oculto + CDP + MusicKit (portado de amtui)
├── internal/source/apple   catálogo → models.Song, poller, transporte
├── internal/player         Controller (interfaz) + Router
│     ├── *Player  → mpv IPC   (YouTube, radio, Navidrome, local)
│     └── apple    → MusicKit  (catálogo Apple)
└── internal/spectrum       monitor PulseAudio → FFT → 96 bandas (climat)
```

Regla: `internal/source/apple` **no** importa `internal/player` (ciclo). Devuelve
su propio `Snapshot`; el Router lo traduce a `player.Status`.

## Fases

### Fase 1 — motor y fuente (en curso)
- [x] portar `engine/` de amtui → `internal/engine/apple` (compila)
- [ ] `internal/source/apple`: Search / Play / transporte / poller / Snapshot
- [ ] `player.Controller` + `player.Router`
- [ ] wiring en `app.New`, `search.Manager` (fuente "Apple Music"), `cfg`
- [ ] play path en `ui.update` sin resolver URL para Apple

### Fase 2 — visualizador (en curso, en paralelo)
- [ ] `internal/spectrum`: constantes de climat (WINDOW 2048, HOP 512, 96 bandas
      por octava 30Hz–16kHz, ventana Hann, piso 0.002, caída a 2% en 250ms,
      dB -62..-26), FFT radix-2 propia, captura por `jfreymuth/pulse`
- [ ] `cmd/spectrum-probe`: barras en ASCII para verificar captura en vivo

### Fase 3 — player inspirado en climat
- [ ] vista expandida: artwork en half-blocks, transporte, cola al costado,
      barras del espectro, fondo teñido con el color del artwork

## Decisiones

- Perfil de Chromium propio: `~/.config/minitone/apple`. Si no hay sesión, se
  abre la ventana visible para loguearse una vez (mismo flujo que amtui).
- Volumen/seek/pausa de Apple van por MusicKit; la cola la seguimos manejando
  nosotros, así `n`/`p` y el auto-avance siguen siendo de minitone.
- El visualizador dibuja solo mientras el player dice "playing" (climat hace lo
  mismo): evita que un chime de notificación mueva las barras.
