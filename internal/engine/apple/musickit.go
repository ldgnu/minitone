package apple

// MusicKit JS snippets evaluated in the music.apple.com page context.
// Action snippets end with `return true` so Evaluate always has a value.

const stateJS = `(async () => {
  const mk = MusicKit.getInstance();
  const err = window.__amtuiErr || '';
  window.__amtuiErr = '';
  const fmt = (x) => {
    const a = (x && x.attributes) || {};
    return {
      id: String((x && x.id) || (a.playParams && a.playParams.id) || ''),
      title: a.name || '',
      artist: a.artistName || '',
      album: a.albumName || '',
      durMs: a.durationInMillis || 0,
      // Template URL with {w}/{h} placeholders; the Go side picks the size.
      art: (a.artwork && a.artwork.url) || '',
    };
  };
  const q = mk.queue;
  const mip = (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
  const cp = mip && mip._currentPlayer;
  const audio = document.querySelector('audio');
  const buffer = cp && cp._buffer;
  const mediaSource = buffer && buffer.mediaSource;
  const hasSourceBuffer = !!(
    mediaSource &&
    mediaSource.sourceBuffers &&
    mediaSource.sourceBuffers.length > 0
  );
  const initializing = !!(
    (cp && cp._deferredPlay) ||
    (mk.nowPlayingItem && mk.playbackState === 1) ||
    (mk.nowPlayingItem && audio && !audio.paused && audio.readyState < 2)
  );
  const mseFullyUsable = !!(
    mediaSource &&
    hasSourceBuffer &&
    (mediaSource.readyState === 'ended' || buffer.isFullyBuffered === true)
  );
  // Raw/non-MSE assets have no MediaSource. playbackState plus HAVE_FUTURE_DATA
  // is the safe fallback; an MSE pipeline without attached data stays below it.
  const nonMSEReady = !mediaSource;
  const engineReady = !!(
    mk.playbackState === 2 &&
    audio &&
    audio.readyState >= 3 &&
    !(cp && cp._deferredPlay) &&
    (mseFullyUsable || nonMSEReady)
  );
  const hiddenStall = !!(
    document.visibilityState === 'hidden' &&
    initializing &&
    mk.playbackState !== 2 &&
    cp &&
    cp._deferredPlay &&
    mediaSource &&
    mediaSource.readyState === 'closed' &&
    !hasSourceBuffer &&
    audio &&
    audio.readyState === 0
  );
  return JSON.stringify({
    err,
    // A session can die mid-run; the UI watches this to re-run the login flow.
    authed: mk.isAuthorized === true,
    playing: mk.playbackState === 2,
    initializing,
    engineReady,
    hiddenStall,
    eq: !!(window.__amtuiEQ && audio && window.__amtuiEQ.graphs.has(audio)),
    pos: mk.currentPlaybackTime || 0,
    dur: mk.currentPlaybackDuration || 0,
    volume: Math.round((mk.volume || 0) * 100),
    shuffle: (mk.shuffleMode || 0) === 1,
    repeat: mk.repeatMode || 0,
    now: mk.nowPlayingItem ? fmt(mk.nowPlayingItem) : null,
    queuePos: q ? q.position : -1,
    queue: q ? q.items.slice(0, 200).map(fmt) : [],
  });
})()`

// accountJS reads who is signed in. The social profile is the only place Apple
// puts a name — /v1/me/account carries an avatar and nothing else — and a user
// who never created one has no profile, which is not an error, just no name.
const accountJS = `(async () => {
  const mk = MusicKit.getInstance();
  const first = async (path) => {
    try {
      const r = await mk.api.music(path);
      const d = r && r.data && r.data.data;
      return (d && d[0]) || null;
    } catch (e) {
      return null;
    }
  };
  const profile = await first('/v1/me/social-profile');
  const store = await first('/v1/me/storefront');
  const pa = (profile && profile.attributes) || {};
  const sa = (store && store.attributes) || {};
  return JSON.stringify({
    name: pa.name || '',
    handle: pa.handle || '',
    storefront: sa.name || '',
    country: (store && store.id) || mk.storefrontId || '',
  });
})()`

// unauthorize() drops the MusicKit user token. It is fired rather than awaited
// for the same reason as every other action here; SignOut waits on isAuthorized.
const signOutJS = `(() => { MusicKit.getInstance().unauthorize(); return true; })()`

// Actions are fire-and-forget: MusicKit promises sometimes never resolve
// (awaiting them held the engine mutex until the 10s deadline), and the
// 500ms state poll picks up the real result anyway. Rejections are recorded
// in window.__amtuiErr and surfaced by the next state poll.

// trap(name) attaches a rejection recorder to a promise.
const trapJS = `const trap = (name) => (p) => { if (p && p.catch) p.catch((e) => { window.__amtuiErr = name + ': ' + ((e && e.message) || e); }); };`

// MusicKit action promises can remain pending after the action has succeeded.
// Wait for observable state instead: cold DRM setup to finish, audio to
// play/pause, or the queue position to move.
const playerWaitJS = `
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const mipOf = (mk) => (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
  const cpOf = (mk) => {
    const mip = mipOf(mk);
    return mip && mip._currentPlayer;
  };
  const waitFor = async (condition, timeout, label) => {
    const deadline = Date.now() + timeout;
    while (!condition()) {
      if (Date.now() >= deadline) throw new Error('timeout waiting for ' + label);
      await sleep(25);
    }
  };
  const waitForColdStart = (mk) =>
    waitFor(() => {
      const cp = cpOf(mk);
      return !cp || !cp._deferredPlay;
    }, 30000, 'initial Apple Music playback');
`

// Pause and resume only through MusicKit so its PlayActivity state stays in
// sync. During the first DRM load, wait for _deferredPlay instead of starting
// overlapping operations. Never await play/pause promises themselves.
const playPauseJS = `(() => {
  ` + trapJS + playerWaitJS + `
  const mk = MusicKit.getInstance();
  const el = document.querySelector('audio');
  const playing = mk.playbackState === 2 && (!el || !el.paused);
  if (window.__amtuiTransportRunning) return true;
  window.__amtuiTransportRunning = true;
  const toggle = async () => {
    try {
      await waitForColdStart(mk);
      const mip = mipOf(mk);
      const cp = cpOf(mk);
      if (playing) {
        if (cp && cp.pause) trap('pause')(cp.pause());
        else if (mip && mip.pause) trap('pause')(mip.pause());
        else if (mk.pause) trap('pause')(mk.pause());
        else if (el) el.pause();
        await waitFor(() => {
          const audio = document.querySelector('audio');
          return !audio || audio.paused || mk.playbackState !== 2;
        }, 3000, 'pause');
        return;
      }

      const started = () => {
        const audio = document.querySelector('audio');
        return !!audio && !audio.paused && audio.readyState >= 2;
      };
      // startPlaying may already be completing the cold start.
      if (started()) return;
      if (cp && cp.play) trap('resume')(cp.play(true));
      else if (mip && mip.play) trap('resume')(mip.play());
      else trap('resume')(mk.play());
      await waitFor(started, 3000, 'resume');
    } finally {
      window.__amtuiTransportRunning = false;
    }
  };
  trap(playing ? 'pause' : 'resume')(toggle());
  return true;
})()`

// autoplayJS keeps Apple Music's infinity autoplay off. minitone owns the
// queue and its own auto-advance; if MusicKit also appends and advances
// similar tracks, the two owners race for the next track.
const autoplayJS = `(() => {
  try { MusicKit.getInstance().autoplayEnabled = false; } catch (e) {}
  return true;
})()`

const nextJS = `(() => {
  ` + trapJS + `
  trap('next')(MusicKit.getInstance().skipToNextItem());
  return true;
})()`
const prevJS = `(() => {
  ` + trapJS + `
  trap('prev')(MusicKit.getInstance().skipToPreviousItem());
  return true;
})()`

const seekJS = `(() => {
  ` + trapJS + `
  trap('seek')(MusicKit.getInstance().seekToTime(%f));
  return true;
})()`

const volumeJS = `(() => { MusicKit.getInstance().volume = %f; return true; })()`

// eqJS builds/updates a Web Audio graph on the current <audio> element: a
// preamp GainNode (anti-clip headroom) feeding 10 BiquadFilterNodes (low/high
// shelf on the ends, peaking in between) into the destination. The
// AudioContext is shared (window.__amtuiEQ) but the graph is per-element,
// since createMediaElementSource can only be called once per element; a
// WeakMap keys the graph by element so a track change or reload reuses it
// instead of throwing. An element that failed once (already wired by someone
// else, Context creation blocked, …) is remembered and never retried.
const eqJS = `(() => {
  try {
    const gains = %s;
    const preampDb = %f;
    const freqs = [32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000];
    const state = window.__amtuiEQ || (window.__amtuiEQ = {
      ctx: null, graphs: new WeakMap(), failed: new WeakSet(),
    });
    const audio = document.querySelector('audio');
    if (!audio) return true; // nothing to attach to yet — next poll retries
    if (state.failed.has(audio)) return true;
    if (!state.ctx) {
      state.ctx = new (window.AudioContext || window.webkitAudioContext)();
    }
    const ctx = state.ctx;
    if (ctx.state === 'suspended') ctx.resume().catch(() => {});
    let g = state.graphs.get(audio);
    if (!g) {
      const source = ctx.createMediaElementSource(audio);
      const preamp = ctx.createGain();
      const filters = freqs.map((f, i) => {
        const filt = ctx.createBiquadFilter();
        filt.frequency.value = f;
        filt.Q.value = 1.41;
        filt.type = i === 0 ? 'lowshelf' : i === freqs.length - 1 ? 'highshelf' : 'peaking';
        return filt;
      });
      source.connect(preamp);
      let node = preamp;
      for (const filt of filters) {
        node.connect(filt);
        node = filt;
      }
      node.connect(ctx.destination);
      g = { preamp, filters };
      state.graphs.set(audio, g);
    }
    g.preamp.gain.value = Math.pow(10, preampDb / 20);
    gains.forEach((db, i) => { g.filters[i].gain.value = db; });
    return true;
  } catch (e) {
    const audio = document.querySelector('audio');
    if (audio && window.__amtuiEQ) window.__amtuiEQ.failed.add(audio);
    window.__amtuiErr = 'eq: ' + ((e && e.message) || e);
    return true;
  }
})()`

const shuffleJS = `(() => {
  const mk = MusicKit.getInstance();
  mk.shuffleMode = mk.shuffleMode === 1 ? 0 : 1;
  return true;
})()`

const repeatJS = `(() => {
  const mk = MusicKit.getInstance();
  mk.repeatMode = ((mk.repeatMode || 0) + 1) % 3;
  return true;
})()`

// Jump by walking the already-resolved queue. A skip changes queue.position in
// ~50 ms but its Promise may never settle, so observe position directly.
// Repeated Enter updates one pending target instead of spawning races.
const jumpJS = `(() => {
  ` + trapJS + playerWaitJS + `
  const mk = MusicKit.getInstance();
  const q = mk.queue;
  if (!q || !q.items || !q.items.length) return true;
  const i = %d;
  if (i < 0 || i >= q.items.length) return true;
  window.__amtuiJumpTarget = i;
  if (window.__amtuiJumpRunning) return true;
  window.__amtuiJumpRunning = true;
  const jump = async () => {
    try {
      await waitForColdStart(mk);
      let guard = 0;
      while (guard++ < 200) {
        const target = window.__amtuiJumpTarget | 0;
        const queue = mk.queue;
        if (!queue || target < 0 || target >= queue.items.length) {
          throw new Error('jump target left the queue');
        }
        const before = queue.position | 0;
        if (before === target) return;
        try {
          const pending = before < target
            ? mk.skipToNextItem()
            : mk.skipToPreviousItem();
          trap('jump step')(pending);
        } catch (e) {
          throw e;
        }
        await waitFor(
          () => !!mk.queue && (mk.queue.position | 0) !== before,
          3000,
          'queue position'
        );
      }
      throw new Error('jump exceeded queue length');
    } finally {
      window.__amtuiJumpRunning = false;
    }
  };
  trap('jump')(jump());
  return true;
})()`

const playItemJS = `(() => {
  const mk = MusicKit.getInstance();
  const generation = window.__amtuiPlayGeneration =
    (window.__amtuiPlayGeneration | 0) + 1;
  const reportSetQueueError = (e) => {
    if (window.__amtuiPlayGeneration === generation) {
      window.__amtuiErr = 'setQueue: ' + ((e && e.message) || e);
    }
  };
  try {
    const setQueuePending = mk.setQueue({ %s: %s, startPlaying: true });
    if (setQueuePending && setQueuePending.catch) {
      setQueuePending.catch(reportSetQueueError);
    }
  } catch (e) {
    reportSetQueueError(e);
  }
  // minitone owns the queue: MusicKit must not append or advance similar tracks.
  try { mk.autoplayEnabled = false; } catch (e) {}
  const watchdog = async () => {
    const superseded = () => window.__amtuiPlayGeneration !== generation;
    const reportRecoveryError = (e) => {
      if (!superseded()) {
        window.__amtuiErr = 'recovery: ' + ((e && e.message) || e);
      }
    };
    const trapRecovery = (pending) => {
      if (pending && pending.catch) pending.catch(reportRecoveryError);
    };
    let ownsRecovery = false;
    try {
      const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
      const healthy = () => {
        const audio = document.querySelector('audio');
        return mk.playbackState === 2 || !!(audio && audio.readyState >= 2);
      };
      const configuredDelay = window.__amtuiWatchdogDelay;
      const delay = Number.isFinite(configuredDelay)
        ? Math.max(0, configuredDelay)
        : 4000;
      const watchdogDeadline = Date.now() + delay;
      while (Date.now() < watchdogDeadline) {
        if (superseded() || healthy()) return;
        await sleep(Math.min(50, watchdogDeadline - Date.now()));
      }
      if (superseded() || healthy()) return;

      const mip = (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
      const cp = mip && mip._currentPlayer;
      const audio = document.querySelector('audio');
      const mediaSource = cp && cp._buffer && cp._buffer.mediaSource;
      const hasSourceBuffer = !!(
        mediaSource &&
        mediaSource.sourceBuffers &&
        mediaSource.sourceBuffers.length > 0
      );
      const stalled = !!(
        mk.playbackState !== 2 &&
        cp &&
        cp._deferredPlay &&
        mediaSource &&
        mediaSource.readyState === 'closed' &&
        !hasSourceBuffer &&
        audio &&
        audio.readyState === 0
      );
      if (
        !stalled ||
        window.__amtuiRecovering ||
        window.__amtuiRecoveredGeneration === generation
      ) return;
      window.__amtuiRecovering = true;
      window.__amtuiRecoveredGeneration = generation;
      ownsRecovery = true;

      cp.finishPlaybackSequence();

      const cleanupDeadline = Date.now() + 1500;
      const waitForCleanup = async () => {
        while (Date.now() < cleanupDeadline) {
          const buffer = cp._buffer;
          if (!buffer || !buffer.mediaSource || buffer.mediaSource.readyState !== 'closed') return;
          await sleep(Math.min(25, cleanupDeadline - Date.now()));
        }
      };
      const stopped = Promise.resolve(cp.stopMediaAndCleanup());
      await Promise.race([stopped, waitForCleanup()]);
      if (superseded()) return;

      const controller = mk._playbackController;
      trapRecovery(controller._changeToMediaAtIndex(
        mk.queue.position | 0,
        { userInitiated: true }
      ));
    } catch (e) {
      reportRecoveryError(e);
    } finally {
      if (ownsRecovery) window.__amtuiRecovering = false;
    }
  };
  setTimeout(watchdog, 0);
  return true;
})()`

const queueNextJS = `(() => {
  ` + trapJS + `
  trap('playNext')(MusicKit.getInstance().playNext({ %s: %s }));
  return true;
})()`
const queueLaterJS = `(() => {
  ` + trapJS + `
  trap('playLater')(MusicKit.getInstance().playLater({ %s: %s }));
  return true;
})()`

const libraryJS = `(async () => {
  const mk = MusicKit.getInstance();
  // An account without an active subscription is answered with a 400 that
  // MusicKit resolves rather than throws — the body carries errors instead of
  // data. Swallowing that into an empty list is how "no subscription" used to
  // reach the user as a blank library with nothing to explain it.
  const problems = [];
  const get = async (path, params) => {
    try {
      const r = await mk.api.music(path, params);
      const body = (r && r.data) || {};
      const bad = (body.errors || (r && r.errors) || [])[0];
      if (bad) {
        // detail names the missing privilege; messageForDisplay is just
        // "insufficient privileges", which tells the user nothing.
        problems.push(bad.detail || bad.messageForDisplay || bad.title || 'request failed');
        return [];
      }
      return body.data || [];
    } catch (e) {
      problems.push((e && e.message) || String(e));
      return [];
    }
  };
  // Songs are fetched even though the library browser does not list them: they
  // are the "liked songs" list the search panel shows next to the results, and
  // there is no cheaper endpoint for it.
  const [songs, albums, playlists, recent] = await Promise.all([
    get('/v1/me/library/songs', { limit: 100 }),
    get('/v1/me/library/albums', { limit: 100 }),
    get('/v1/me/library/playlists', { limit: 100 }),
    get('/v1/me/recent/played', { limit: 10 }), // API max is 10 for this endpoint
  ]);
  const item = (kind) => (x) => ({
    id: String(x.id), kind,
    title: (x.attributes && x.attributes.name) || '',
    artist: (x.attributes && (x.attributes.artistName || x.attributes.curatorName)) || '',
    album: '', durMs: 0,
    // Library playlists/albums report their size; zero when Apple omits it.
    count: (x.attributes && x.attributes.trackCount) || 0,
    // Template URL with {w}/{h} placeholders; the Go side picks the size.
    art: (x.attributes && x.attributes.artwork && x.attributes.artwork.url) || '',
  });
  // Library songs carry the album too, which is the only place the liked-songs
  // list can get a subtitle from.
  const song = (x) => {
    const a = x.attributes || {};
    return {
      id: String(x.id), kind: 'song',
      title: a.name || '', artist: a.artistName || '',
      album: a.albumName || '', durMs: a.durationInMillis || 0,
      art: (a.artwork && a.artwork.url) || '',
    };
  };
  const rec = recent.map((x) => {
    const t = x.type || '';
    const kind = t.includes('album') ? 'album'
      : t.includes('playlist') ? 'playlist'
      : t.includes('song') ? 'song' : '';
    return item(kind)(x);
  }).filter((x) => x.kind);
  return JSON.stringify({
    songs: songs.map(song), recent: rec,
    albums: albums.map(item('album')),
    playlists: playlists.map(item('playlist')),
    err: problems[0] || '',
  });
})()`

const searchJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  // The CDP call is not cancellable from Go. A 4s ceiling returns an empty
  // result with a clear error, releasing the engine mutex for the next search
  // and for the state poller instead of holding it for the full 12s manager
  // timeout.
  const timeout = new Promise((_, reject) =>
    setTimeout(() => reject(new Error('Apple search timed out after 4s')), 4000));
  let r;
  try {
    r = await Promise.race([
      mk.api.music('/v1/catalog/' + sf + '/search',
        { term: %s, types: 'songs,albums,playlists,artists', limit: 12 }),
      timeout,
    ]);
  } catch (e) {
    return JSON.stringify({
      recent: [], songs: [], albums: [], playlists: [], artists: [],
      err: (e && e.message) || String(e),
    });
  }
  const res = (r.data && r.data.results) || {};
  // Some catalogue entries come back with no attributes at all (region
  // fallbacks, unpublished items). Reading through a default keeps one of them
  // from throwing away an entire search.
  const at = (x) => (x && x.attributes) || {};
  const art = (a) => (a.artwork && a.artwork.url) || '';
  const song = (s) => {
    const a = at(s);
    return {
      id: String(s.id), kind: 'song',
      title: a.name || '', artist: a.artistName || '',
      album: a.albumName || '', durMs: a.durationInMillis || 0,
      art: art(a),
    };
  };
  const item = (kind) => (x) => {
    const a = at(x);
    return {
      id: String(x.id), kind, title: a.name || '',
      artist: a.artistName || a.curatorName || '',
      album: '', durMs: 0,
      // Template URL with {w}/{h} placeholders; the Go side picks the size.
      art: art(a),
    };
  };
  // Artists are not playable on their own, so they carry no album and no
  // duration. Their "artist" field holds the primary genre: it is the only
  // useful subtitle the catalogue gives for one.
  const artist = (x) => {
    const a = at(x);
    return {
      id: String(x.id), kind: 'artist', title: a.name || '',
      artist: (a.genreNames && a.genreNames[0]) || '',
      album: '', durMs: 0, art: art(a),
    };
  };
  return JSON.stringify({
    recent: [],
    songs: ((res.songs || {}).data || []).map(song),
    albums: ((res.albums || {}).data || []).map(item('album')),
    playlists: ((res.playlists || {}).data || []).map(item('playlist')),
    artists: ((res.artists || {}).data || []).map(artist),
  });
})()`

// collectionJS lists the tracks of one album or playlist. The id decides which
// endpoint owns it: a library playlist ("p.…" id) answers only under /v1/me and
// a catalogue one only under the storefront. Asking the wrong endpoint is a
// 404, not an empty list, so this cannot be left to a caller convention.
const collectionJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  const kind = %s;
  const id = %s;
  const eid = encodeURIComponent(id);
  // 100 is the page cap for track relationships and this UI has no paging.
  const params = { limit: 100 };
  let path;
  if (kind === 'album') {
    // Library albums live under /v1/me and carry an "l." id, exactly like
    // library playlists carry "p."; the catalogue path would 404 on them.
    path = id.indexOf('l.') === 0
      ? '/v1/me/library/albums/' + eid + '/tracks'
      : '/v1/catalog/' + sf + '/albums/' + eid + '/tracks';
  } else if (kind === 'playlist') {
    path = id.indexOf('p.') === 0
      ? '/v1/me/library/playlists/' + eid + '/tracks'
      : '/v1/catalog/' + sf + '/playlists/' + eid + '/tracks';
  } else {
    return JSON.stringify({ tracks: [], err: 'unknown collection kind: ' + kind });
  }
  try {
    const r = await mk.api.music(path, params);
    const body = (r && r.data) || {};
    const bad = (body.errors || (r && r.errors) || [])[0];
    if (bad) {
      return JSON.stringify({
        tracks: [],
        err: bad.detail || bad.messageForDisplay || bad.title || 'request failed',
      });
    }
    // Library tracks carry albumName on the song attributes too, so one mapper
    // covers both endpoints; the {w}/{h} artwork template goes up untouched and
    // the Go side picks the size.
    const tracks = (body.data || []).map((x) => {
      const a = x.attributes || {};
      return {
        id: String(x.id), kind: 'song',
        title: a.name || '', artist: a.artistName || '',
        album: a.albumName || '', durMs: a.durationInMillis || 0,
        art: (a.artwork && a.artwork.url) || '',
      };
    });
    return JSON.stringify({ tracks: tracks, err: '' });
  } catch (e) {
    return JSON.stringify({ tracks: [], err: (e && e.message) || String(e) });
  }
})()`

// artistPageJS loads one artist's page. The three catalogue endpoints are
// independent: a missing top-songs list must not throw away the albums (and
// vice versa). The error string is only the first part that failed, exactly
// like the other partial-result snippets in this file.
const artistPageJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  const id = %s;
  const eid = encodeURIComponent(id);
  const errs = [];
  const err = (e) => ((e && e.message) || String(e));
  let name = '', genres = [], art = '';
  try {
    const r = await mk.api.music('/v1/catalog/' + sf + '/artists/' + eid);
    const x = ((r && r.data) || [])[0] || {};
    const a = x.attributes || {};
    name = a.name || '';
    genres = a.genreNames || [];
    art = (a.artwork && a.artwork.url) || '';
  } catch (e) {
    errs.push('artist: ' + err(e));
  }
  let albums = [];
  try {
    const r = await mk.api.music('/v1/catalog/' + sf + '/artists/' + eid + '/albums', { limit: 50 });
    albums = (((r && r.data) || [])).map((x) => {
      const a = x.attributes || {};
      return {
        id: String(x.id), kind: 'album',
        title: a.name || '', artist: a.artistName || name,
        album: '', durMs: 0, count: a.trackCount || 0,
        art: (a.artwork && a.artwork.url) || '',
      };
    });
  } catch (e) {
    errs.push('albums: ' + err(e));
  }
  let songs = [];
  try {
    const r = await mk.api.music('/v1/catalog/' + sf + '/artists/' + eid + '/view/top-songs', { limit: 20 });
    songs = (((r && r.data) || [])).map((x) => {
      const a = x.attributes || {};
      return {
        id: String(x.id), kind: 'song',
        title: a.name || '', artist: a.artistName || name,
        album: a.albumName || '', durMs: a.durationInMillis || 0,
        art: (a.artwork && a.artwork.url) || '',
      };
    });
  } catch (e) {
    errs.push('songs: ' + err(e));
  }
  return JSON.stringify({ name: name, genres: genres, art: art, albums: albums, songs: songs, err: errs.join(' · ') });
})()`

// recommendationsJS is the account's "New Music" shelf. Each recommendation is
// a section (a mood, a genre, "made for you") whose
// relationships.contents.data holds the actual albums and playlists. A section
// can also carry a station or a single song; neither can be represented as a
// browse entry here, so they are skipped rather than dressed up as an album.
const recommendationsJS = `(async () => {
  const mk = MusicKit.getInstance();
  try {
    const r = await mk.api.music('/v1/me/recommendations', { limit: 10 });
    const body = (r && r.data) || {};
    const bad = (body.errors || (r && r.errors) || [])[0];
    if (bad) {
      return JSON.stringify({
        tracks: [],
        err: bad.detail || bad.messageForDisplay || bad.title || 'request failed',
      });
    }
    const out = [];
    // The same album is often pushed by two sections; showing it twice in a
    // list this short reads like a bug.
    const seen = new Set();
    for (const rec of (body.data || [])) {
      const contents = (((rec.relationships || {}).contents) || {}).data || [];
      for (const x of contents) {
        const a = x.attributes || {};
        const raw = String((a.playParams || {}).kind || x.type || '').toLowerCase();
        const kind = raw.indexOf('album') === 0 ? 'album'
          : raw.indexOf('playlist') === 0 ? 'playlist' : '';
        if (!kind || !x.id) continue;
        const key = kind + ':' + x.id;
        if (seen.has(key)) continue;
        seen.add(key);
        out.push({
          id: String(x.id), kind,
          title: a.name || '',
          // Curator name is what a playlist has instead of an artist.
          artist: a.artistName || a.curatorName || '',
          album: '', durMs: 0,
          art: (a.artwork && a.artwork.url) || '',
        });
      }
    }
    return JSON.stringify({ tracks: out, err: '' });
  } catch (e) {
    // A subscription-less account and a region without recommendations both
    // land here. There is nothing to invent, so the reason goes up as-is.
    return JSON.stringify({ tracks: [], err: (e && e.message) || String(e) });
  }
})()`
