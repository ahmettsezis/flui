<script>
  import { api, bytes, rate, num, pct, stateLabel } from '../lib/api.svelte.js';
  let nodes = $state(null), error = $state(''), lastRefresh = $state(null), page = $state(1);

  const perPage = 9;

  async function load() {
    try { nodes = await api('/api/v1/nodes'); error = ''; lastRefresh = new Date(); }
    catch (e) { if (e.status !== 401) error = e.message; }
  }

  $effect(() => {
    load();
    const id = setInterval(load, 10000);
    return () => clearInterval(id);
  });

  const maxPage = $derived(Math.max(1, Math.ceil((nodes?.length ?? 0) / perPage)));
  const currentPage = $derived(Math.min(page, maxPage));
  const pageNodes = $derived((nodes ?? []).slice((currentPage - 1) * perPage, currentPage * perPage));

  function freeRatio(n) {
    const v = n.status.summary?.min_available_ratio;
    return v == null ? null : Math.max(0, Math.min(100, v));
  }
</script>

<div class="head">
  <h1>Nodes</h1>
  <div class="row">
    {#if lastRefresh}<span class="muted">Updated {lastRefresh.toLocaleTimeString()}</span>{/if}
    <button class="secondary" onclick={load}>Refresh</button>
    <a class="btn" href="#/nodes/new">+ Add node</a>
  </div>
</div>

{#if error}<p class="error">{error}</p>{/if}
{#if nodes === null}
  <p class="muted">Loading…</p>
{:else if nodes.length === 0}
  <div class="card empty">
    <h2>No nodes yet</h2>
    <p>Add a Fluentd instance to start monitoring its buffers, retries and throughput.</p>
    <a class="btn" href="#/nodes/new">Add your first node</a>
  </div>
{:else}
  <div class="grid">
    {#each pageNodes as n, i (n.id)}
      {@const ratio = freeRatio(n)}
      <article class="node-card" style="--i:{i}" onclick={() => location.hash = `#/nodes/${n.id}`}>
        <header>
          <h2>{n.name}</h2>
          <span class="pill {n.status.state}">
            <span class="dot {n.status.state}"></span>{stateLabel[n.status.state] ?? n.status.state}
          </span>
        </header>
        <p class="url mono">{n.monitor_url}{#if n.status.summary?.plugins != null}<span class="plugins"> · {n.status.summary.plugins} plugins</span>{/if}</p>
        <div class="stats">
          <div class="stat">
            <span class="label">Buffered</span>
            <span class="value">{bytes(n.status.summary?.buffer_bytes)}</span>
          </div>
          <div class="stat">
            <span class="label">Records/s</span>
            <span class="value">{rate(n.status.summary?.emit_records_rate)}</span>
          </div>
          <div class="stat">
            <span class="label">Queue</span>
            <span class="value">{num(n.status.summary?.queue_length)}</span>
          </div>
          <div class="stat">
            <span class="label">Retries</span>
            <span class="value" class:warn={n.status.summary?.retry_count > 0}>{num(n.status.summary?.retry_count)}</span>
          </div>
        </div>
        <footer>
          <div class="meter-label">
            <span class="label">Free space</span>
            <span class="value-sm">{pct(n.status.summary?.min_available_ratio)}</span>
          </div>
          <div class="meter"><span style="width:{ratio ?? 0}%" class:low={ratio != null && ratio < 20}></span></div>
        </footer>
      </article>
    {/each}
  </div>

  {#if maxPage > 1}
    <nav class="pager">
      <button class="secondary" disabled={currentPage <= 1} onclick={() => page = currentPage - 1}>‹ Prev</button>
      <span class="muted">{currentPage} / {maxPage}</span>
      <button class="secondary" disabled={currentPage >= maxPage} onclick={() => page = currentPage + 1}>Next ›</button>
    </nav>
  {/if}
{/if}

<style>
  .head { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem 0.8rem; margin-bottom: 1rem; }
  .row { display: flex; gap: 0.6rem; align-items: center; flex-wrap: wrap; }
  .muted { font-size: 0.85rem; }
  h1 { margin: 0; font-size: 1.3rem; }
  .empty { text-align: center; padding: 2.5rem; }
  .empty h2 { margin-top: 0; font-size: 1.1rem; }
  .empty p { color: var(--muted); }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
    gap: 1rem;
  }

  .node-card {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 1.05rem 1.15rem;
    cursor: pointer;
    box-shadow: 0 1px 2px rgb(15 23 42 / 0.05);
    transition: transform 0.15s ease, box-shadow 0.15s ease, border-color 0.15s ease;
    animation: rise 0.3s ease both;
    animation-delay: calc(var(--i) * 35ms);
  }
  .node-card:hover {
    transform: translateY(-2px);
    border-color: var(--accent);
    box-shadow: 0 10px 26px rgb(15 23 42 / 0.12);
  }
  @keyframes rise {
    from { opacity: 0; transform: translateY(6px); }
    to { opacity: 1; transform: translateY(0); }
  }

  header { display: flex; justify-content: space-between; align-items: center; gap: 0.6rem; }
  h2 { margin: 0; font-size: 1.02rem; font-weight: 650; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .pill {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.72rem;
    font-weight: 600;
    padding: 0.2rem 0.6rem;
    border-radius: 999px;
    flex-shrink: 0;
  }
  .pill.up { color: var(--ok); background: rgb(22 163 74 / 0.13); }
  .pill.down { color: var(--bad); background: rgb(220 38 38 / 0.13); }
  .pill.stale { color: var(--warn); background: rgb(217 119 6 / 0.15); }

  .dot { width: 0.45rem; height: 0.45rem; border-radius: 50%; background: var(--muted); }
  .dot.up { background: var(--ok); }
  .dot.down { background: var(--bad); }
  .dot.stale { background: var(--warn); }

  .url {
    margin: -0.45rem 0 0;
    font-size: 0.78rem;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mono { font-family: ui-monospace, monospace; }
  .plugins { font-family: inherit; margin-left: 0.15rem; }

  .stats {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 0.65rem 0.5rem;
    padding: 0.75rem 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .stat { display: flex; flex-direction: column; gap: 0.1rem; }
  .label { font-size: 0.66rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.05em; color: var(--muted); }
  .value { font-size: 1.05rem; font-weight: 650; font-variant-numeric: tabular-nums; }
  .value-sm { font-size: 0.8rem; font-weight: 600; font-variant-numeric: tabular-nums; }
  .warn { color: var(--bad); }

  footer { display: flex; flex-direction: column; gap: 0.35rem; }
  .meter-label { display: flex; justify-content: space-between; align-items: baseline; }
  .meter { height: 6px; border-radius: 999px; background: rgb(128 128 128 / 0.18); overflow: hidden; }
  .meter span {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: linear-gradient(90deg, #22c55e, var(--ok));
    transition: width 0.4s ease;
  }
  .meter span.low { background: linear-gradient(90deg, #f59e0b, var(--bad)); }

  .pager { display: flex; justify-content: center; align-items: center; gap: 0.8rem; margin-top: 1.2rem; }
  .pager button { padding: 0.35rem 0.8rem; }

  @media (prefers-color-scheme: dark) {
    .node-card { box-shadow: 0 1px 2px rgb(0 0 0 / 0.3); }
    .node-card:hover { box-shadow: 0 10px 26px rgb(0 0 0 / 0.45); }
  }
</style>
