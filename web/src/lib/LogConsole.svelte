<script>
  import { tick, untrack } from 'svelte';
  import { api } from './api.svelte.js';
  import { LOG_LEVELS, mergeLogs, filterLogs, countLevels, logTime } from './logs.js';

  let { node, canEdit = false, onchange = null } = $props();
  let logs = $state([]), error = $state(''), loaded = $state(false);
  let levels = $state([...LOG_LEVELS]), query = $state(''), follow = $state(true);
  let snippet = $state(''), confirmRotate = $state(false), busy = $state(false), copied = $state(false);
  let screen = $state(null);

  async function poll(id, signal) {
    try {
      const after = logs.at(-1)?.id ?? 0;
      const r = await api(`/api/v1/nodes/${id}/logs${after ? `?after=${after}` : ''}`, { signal });
      if (signal.aborted) return;
      logs = mergeLogs(logs, r.logs);
      error = ''; loaded = true;
    } catch (e) { if (!signal.aborted && e.status !== 401) error = e.message; }
  }

  const nodeID = $derived(node.id);

  $effect(() => {
    const id = nodeID, controller = new AbortController();
    untrack(() => {
      logs = []; loaded = false; error = ''; snippet = ''; confirmRotate = false; follow = true;
      poll(id, controller.signal);
    });
    const t = setInterval(() => poll(id, controller.signal), 5000);
    return () => { controller.abort(); clearInterval(t); };
  });

  const visible = $derived(filterLogs(logs, levels, query));
  const counts = $derived(countLevels(logs));

  $effect(() => {
    if (visible.length >= 0 && follow && screen) tick().then(() => { screen.scrollTop = screen.scrollHeight; });
  });

  function onScroll() {
    follow = screen.scrollHeight - screen.scrollTop - screen.clientHeight < 24;
  }

  function toggle(level) {
    levels = levels.includes(level) ? levels.filter(l => l !== level) : [...levels, level];
  }

  async function rotate() {
    if (node.logs_enabled && !confirmRotate) { confirmRotate = true; return; }
    busy = true; error = '';
    try {
      const r = await api(`/api/v1/nodes/${node.id}/log-token`, { method: 'POST' });
      snippet = r.snippet; confirmRotate = false; copied = false;
      onchange?.();
    } catch (e) { error = e.message; }
    finally { busy = false; }
  }

  async function copy() {
    await navigator.clipboard.writeText(snippet);
    copied = true;
  }
</script>

<div class="card console-card">
  <div class="head">
    <div>
      <h2>Fluentd log</h2>
      <p class="muted help">Fluentd's own warn, error and fatal lines, forwarded by the node. Newest at the bottom.</p>
    </div>
    {#if canEdit}
      <div class="row">
        {#if confirmRotate}<span class="muted small">The current token stops working.</span>{/if}
        <button class="secondary" onclick={rotate} disabled={busy}>
          {node.logs_enabled ? (confirmRotate ? 'Confirm new token' : 'New token') : 'Set up log forwarding'}
        </button>
        {#if confirmRotate}<button class="link" onclick={() => confirmRotate = false}>Cancel</button>{/if}
      </div>
    {/if}
  </div>

  {#if snippet}
    <div class="setup">
      <p>Add this block to the Fluentd configuration of <strong>{node.name}</strong> and reload Fluentd.
        The token is shown only once; flui stores only its hash.</p>
      <pre class="snippet">{snippet}</pre>
      <div class="row">
        <button class="secondary" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button>
        <button class="link" onclick={() => snippet = ''}>Hide</button>
      </div>
    </div>
  {/if}

  <div class="toolbar">
    <div class="levels" role="group" aria-label="Log levels">
      {#each LOG_LEVELS as level (level)}
        <button class="chip lvl-{level}" class:off={!levels.includes(level)} aria-pressed={levels.includes(level)}
          onclick={() => toggle(level)}>{level} <span>{counts[level]}</span></button>
      {/each}
    </div>
    <input type="search" placeholder="Filter messages" bind:value={query} aria-label="Filter log messages" />
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollable log must be reachable by keyboard) -->
  <div class="screen" bind:this={screen} onscroll={onScroll} role="log" aria-label="Fluentd log lines" tabindex="0">
    {#if !loaded}
      <p class="note">{error ? `Could not load logs: ${error}` : 'Loading…'}</p>
    {:else if !logs.length}
      <p class="note">{node.logs_enabled
        ? 'No warnings or errors received yet. New lines arrive within about 5 s after Fluentd logs them.'
        : 'Log forwarding is not set up for this node.' + (canEdit ? ' Select “Set up log forwarding”.' : ' Ask an operator to set it up.')}</p>
    {:else if !visible.length}
      <p class="note">No lines match the filter.</p>
    {:else}
      {#each visible as l (l.id)}
        <div class="line lvl-{l.level}"><time datetime={l.ts}>{logTime(l.ts)}</time><span class="lvl">{l.level}</span><span class="msg">{l.message}</span></div>
      {/each}
    {/if}
  </div>
  <div class="foot muted small">
    <span>{visible.length} / {logs.length} lines{error && loaded ? ` · refresh failed: ${error}` : ''}</span>
    {#if !follow}<button class="link" onclick={() => { follow = true; screen.scrollTop = screen.scrollHeight; }}>Jump to newest</button>{/if}
  </div>
</div>

<style>
  .console-card { margin-bottom: 1rem; }
  .head { display: flex; justify-content: space-between; align-items: flex-start; gap: 0.5rem; flex-wrap: wrap; }
  h2 { margin: 0; font-size: 1rem; }
  .help { font-size: 0.85rem; margin: 0.3rem 0 0.8rem; }
  .small { font-size: 0.8rem; }
  .row { display: flex; gap: 0.6rem; align-items: center; }
  .setup { border: 1px solid var(--border); border-radius: 6px; padding: 0.8rem 1rem; margin-bottom: 0.8rem; font-size: 0.85rem; }
  .setup p { margin: 0 0 0.6rem; }
  .snippet { background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 0.8rem; overflow: auto; max-height: 260px; font-size: 0.78rem; margin: 0 0 0.6rem; }
  .toolbar { display: flex; justify-content: space-between; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 0.6rem; }
  .levels { display: flex; gap: 0.4rem; }
  .chip { padding: 0.25rem 0.65rem; border-radius: 999px; font-size: 0.8rem; font-weight: 600; text-transform: uppercase; border: 1px solid transparent; color: #fff; }
  .chip span { font-weight: 400; opacity: 0.85; margin-left: 0.2rem; }
  .chip.lvl-warn { background: #b45309; }
  .chip.lvl-error { background: #b91c1c; }
  .chip.lvl-fatal { background: #7e22ce; }
  .chip.off { background: transparent; color: var(--muted); border-color: var(--border); }
  .toolbar input { min-width: 14rem; }
  .screen {
    background: #0b1020; color: #cbd5e1; border-radius: 6px; border: 1px solid #1e293b;
    height: 18rem; overflow: auto; padding: 0.5rem 0;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.78rem; line-height: 1.5;
  }
  .screen:focus-visible { outline: 2px solid var(--accent); }
  .note { color: #94a3b8; margin: 0; padding: 0.5rem 0.9rem; font-family: system-ui, sans-serif; font-size: 0.85rem; }
  .line { display: grid; grid-template-columns: max-content 3.6rem minmax(0, 1fr); gap: 0.75rem; padding: 0.05rem 0.9rem; }
  .line:hover { background: #111a2e; }
  .line time { color: #64748b; }
  .lvl { text-transform: uppercase; font-weight: 700; }
  .line.lvl-warn .lvl { color: #fbbf24; }
  .line.lvl-error .lvl { color: #f87171; }
  .line.lvl-fatal .lvl { color: #e879f9; }
  .line.lvl-fatal { background: #2a0f2e; }
  .msg { white-space: pre-wrap; overflow-wrap: anywhere; }
  .foot { display: flex; justify-content: space-between; margin-top: 0.4rem; }
  @media (max-width: 700px) {
    .line { grid-template-columns: minmax(0, 1fr); gap: 0; padding: 0.25rem 0.9rem; }
    .toolbar input { min-width: 0; width: 100%; }
  }
</style>
