<script lang="ts">
  // Server settings > Welcome: questions new members see when they first open the server.
  // Answers can give roles, and roles open channels. Only roles without moderation rights can be used.
  import type { ServerState } from '../lib/state/server.svelte'
  import { emptyQuestion, obId, obProblem, safeRoles, type Onboarding } from '../lib/onboarding'
  import Icon from '../lib/icons/Icon.svelte'
  import JoinQuestions from './JoinQuestions.svelte'
  let { server }: { server: ServerState } = $props()
  let ob = $state<Onboarding | null>(null)
  let msg = $state(''); let err = $state('')
  let preview = $state(false)
  let roles = $derived(safeRoles(server.roles))
  server.conn.request<{ onboarding: Onboarding }>('onboarding.get').then((r) => (ob = r.onboarding)).catch((e) => (err = e?.msg ?? String(e)))
  async function save() {
    if (!ob) return
    msg = ''; err = obProblem(ob)
    if (err) return
    try { ob = (await server.conn.request<{ onboarding: Onboarding }>('onboarding.set', ob)).onboarding; msg = 'Saved' ; setTimeout(() => (msg = ''), 2000) }
    catch (e: any) { err = e?.msg ?? String(e) }
  }
</script>

{#if ob}
  <h2>Welcome questions</h2>
  <p class="muted">New members get a few questions when they first open the server. Each answer can give a role, and roles can open channels (Channels > Permissions). Members can skip and change their answers later. Only roles without moderation rights show up here.</p>
  <label class="row"><input type="checkbox" bind:checked={ob.enabled} /> Ask new members these questions</label>
  <label class="field"><span>Welcome text <small class="faint">optional</small></span><textarea class="input" rows="2" maxlength="500" placeholder="Hi! Tell us what you play, so you see the right channels." bind:value={ob.welcome}></textarea></label>
  {#each ob.questions as q, qi (q.id)}
    <div class="q">
      <div class="qhead">
        <input class="input grow" maxlength="100" placeholder="Question, e.g. Which games do you play?" aria-label="Question {qi + 1}" bind:value={q.title} />
        <label class="small"><input type="checkbox" bind:checked={q.multi} /> Several answers</label>
        <button class="icon-btn" title="Remove question" onclick={() => ob && (ob.questions = ob.questions.filter((x) => x !== q))}><Icon name="trash" size={16} /></button>
      </div>
      {#each q.options as o, oi (o.id)}
        <div class="opt">
          <input class="input grow" maxlength="60" placeholder="Answer" aria-label="Answer {oi + 1}" bind:value={o.label} />
          <select class="input" aria-label="Role for this answer" bind:value={o.role_id}>
            <option value="0">No role</option>
            {#each roles as r (r.id)}<option value={String(r.id)}>Gives {r.name}</option>{/each}
          </select>
          <button class="icon-btn" title="Remove answer" disabled={q.options.length < 2} onclick={() => (q.options = q.options.filter((x) => x !== o))}><Icon name="x" size={16} /></button>
        </div>
      {/each}
      {#if q.options.length < 10}<button class="btn small ghost" onclick={() => q.options.push({ id: obId(), label: '', role_id: '0' })}><Icon name="plus" size={14} /> Add answer</button>{/if}
    </div>
  {/each}
  {#if ob.questions.length < 5}<button class="btn small" onclick={() => ob?.questions.push(emptyQuestion())}><Icon name="plus" size={14} /> Add question</button>{/if}
  {#if !roles.length}<p class="faint small">No roles to give yet: create one in Roles (without moderation rights) to connect answers to channels.</p>{/if}
  <div class="actions">
    <button class="btn ghost" disabled={!ob.questions.length} onclick={() => (preview = true)}>Preview</button>
    <button class="btn primary" onclick={save}>Save</button>
    {#if msg}<span class="ok-text">{msg}</span>{/if}
    {#if err}<span class="error-text">{err}</span>{/if}
  </div>
  {#if preview}<JoinQuestions {server} ob={ob} onclose={() => (preview = false)} preview />{/if}
{:else if err}<p class="error-text">{err}</p>{:else}<p class="faint">Loading…</p>{/if}

<style>
  .row { display: flex; align-items: center; gap: 8px; margin: 10px 0; }
  .q { border: 1px solid var(--db-border); border-radius: var(--db-radius); padding: 10px; margin: 10px 0; display: grid; gap: 6px; }
  .qhead, .opt { display: flex; gap: 8px; align-items: center; }
  .opt { padding-left: 16px; }
  .grow { flex: 1 1 auto; min-width: 0; width: auto; }
  .opt select { flex: 0 0 210px; width: 210px; }
  .small { font-size: 0.8125rem; white-space: nowrap; display: flex; align-items: center; gap: 4px; }
  .actions { display: flex; gap: 10px; align-items: center; margin-top: 14px; }
</style>
