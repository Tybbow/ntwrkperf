<script setup lang="ts">
// Connecteurs d'alerte (webhook, Slack, Discord, Teams, Telegram, ntfy). L'adresse et les jetons ne sont jamais renvoyés par
// le serveur : à la modification, un champ laissé vide conserve la valeur enregistrée, un secret seulement si la destination et le
// compte ne changent pas. « Tester » envoie un vrai message.
import type { Channel, ChannelKind, DomainSummary, Group } from '~/utils/types'

const L = adminLabels.channels
const { api } = useAdmin()
const { data: list, error, refresh } = useAdminData<Channel[]>('channels')
const { data: domains } = useAdminData<DomainSummary[]>('domains')
const { data: groups } = useAdminData<Group[]>('groups')

type Draft = {
  id: string | null; name: string; kind: ChannelKind; enabled: boolean; all_domains: boolean; domain_ids: string[]; group_ids: string[]
  url: string; token: string; secret: string; chat_id: string
  user: string; project: string; issue_type: string; priority: string; transition: string; table: string; impact: string; assign_group: string; resolve_state: string
}
const blank = (): Draft => ({ id: null, name: '', kind: 'slack', enabled: true, all_domains: true, domain_ids: [], group_ids: [], url: '', token: '', secret: '', chat_id: '',
  user: '', project: '', issue_type: '', priority: '', transition: '', table: '', impact: '', assign_group: '', resolve_state: '' })
const draft = ref<Draft | null>(null)
const { message, failed } = useFeedback(m => /SECRETS_KEY/.test(m)) // notification ; le cas SECRETS_KEY a son encadré
const busy = ref(false)
const testing = ref<string | null>(null) // 'form' ou l'identifiant d'un connecteur de la liste

const hasUrl = computed(() => draft.value?.kind !== 'telegram')
const isTelegram = computed(() => draft.value?.kind === 'telegram')
const tokenLabel = computed(() => (isTelegram.value ? L.tokenTelegram : isJira.value ? L.tokenJira : L.tokenNtfy))
const tokenHelp = computed(() => (isTelegram.value ? L.tokenTelegramHelp : isJira.value ? L.tokenJiraHelp : L.tokenNtfyHelp))
const isJira = computed(() => draft.value?.kind === 'jira')
const isSnow = computed(() => draft.value?.kind === 'servicenow')
const isTicket = computed(() => isJira.value || isSnow.value)
const hasToken = computed(() => draft.value?.kind === 'telegram' || draft.value?.kind === 'ntfy' || isJira.value)
// Le secret enregistré ne vaut que pour sa destination et son compte : ailleurs, il est à saisir, avant un essai aussi.
const moved = computed(() => !!draft.value?.id && connectorMoved(draft.value.kind, draft.value))
const otherServer = computed(() => !!draft.value?.id && !!draft.value.url.trim())
const secretNeeded = computed(() => (isTelegram.value || isJira.value || isSnow.value) && (!draft.value?.id || moved.value))
const secretKeep = computed(() => (draft.value?.id && !moved.value ? L.keep : ''))
const secretAgain = computed(() => (isTelegram.value || isTicket.value ? L.secretAgain : L.secretAgainOptional))
const userKeep = computed(() => (draft.value?.id && !otherServer.value ? L.keep : ''))
const formEl = ref<HTMLFormElement | null>(null)

function open(c?: Channel) {
  message.value = ''
  draft.value = c
    ? { ...blank(), id: c.id, name: c.name, kind: c.kind, enabled: c.enabled, all_domains: c.all_domains, domain_ids: c.domains.map(d => d.id), group_ids: (c.groups ?? []).map(g => g.id) }
    : blank()
}

// Seuls les champs remplis partent : à la modification, un champ vide garde la valeur enregistrée.
function configOf(d: Draft) {
  const all = {
    url: d.url, token: d.token, secret: d.secret, chat_id: d.chat_id, user: d.user, project: d.project, issue_type: d.issue_type,
    priority: d.priority, transition: d.transition, table: d.table, impact: d.impact, assign_group: d.assign_group, resolve_state: d.resolve_state,
  }
  return Object.fromEntries(Object.entries(all).filter(([, v]) => v.trim() !== ''))
}

async function run(job: () => Promise<unknown>, done: string) {
  busy.value = true
  message.value = ''
  failed.value = false
  try {
    await job()
    await refresh()
    message.value = done
    return true
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
    return false
  } finally {
    busy.value = false
  }
}

async function save() {
  const d = draft.value!
  // Les domaines non affichés restent suivis : le service les garde.
  const hidden = list.value?.find(c => c.id === d.id)?.hidden_domains
  if (!d.all_domains && !d.domain_ids.length && !d.group_ids.length && !hidden) {
    failed.value = true
    message.value = L.pickDomains
    return
  }
  const body = { name: d.name, kind: d.kind, enabled: d.enabled, all_domains: d.all_domains, domain_ids: d.all_domains ? [] : d.domain_ids, group_ids: d.all_domains ? [] : d.group_ids, config: configOf(d) }
  const ok = await run(() => (d.id ? api(`channels/${d.id}`, { method: 'PATCH', body }) : api('channels', { method: 'POST', body })), L.saved)
  if (ok) draft.value = null
}

async function remove(c: Channel) {
  await run(() => api(`channels/${c.id}`, { method: 'DELETE' }), L.removed)
}

// Test : avec ce qui est saisi dans le formulaire, ou le connecteur enregistré (depuis la liste).
async function test(c?: Channel) {
  const d = draft.value
  const secret = c ? null : formEl.value?.querySelector<HTMLInputElement>('input[type=password]')
  if (secret && !secret.reportValidity()) return
  testing.value = c ? c.id : 'form'
  message.value = ''
  failed.value = false
  try {
    const body = c ? { id: c.id, kind: c.kind, config: {} } : { id: d!.id ?? undefined, kind: d!.kind, config: configOf(d!) }
    const r = await api<{ ok: boolean; error?: string }>('channels/test', { method: 'POST', body })
    failed.value = !r.ok
    message.value = r.ok ? L.testOk : L.testFail + r.error
    if (c) await refresh()
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    testing.value = null
  }
}

const hasKeyProblem = computed(() => failed.value && /SECRETS_KEY/.test(message.value))
const scope = (c: Channel) => {
  if (c.all_domains) return L.allShort
  const parts = []
  if (c.domains.length) parts.push(L.domainsShort(c.domains.length))
  if (c.groups?.length) parts.push(L.groupsShort(c.groups.length))
  if (c.hidden_domains) parts.push(tr('adx.hiddenDomains', { n: c.hidden_domains }, c.hidden_domains))
  return parts.join(', ')
}
</script>

<template>
  <section class="chans">
    <p class="muted lead">{{ L.intro }}</p>
    <p v-if="hasKeyProblem" class="msg down-t" role="alert">{{ L.noKey }}</p>

    <p v-if="error" class="msg down-t" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!list" />
    <template v-else>
      <p v-if="!list.length && !draft" class="muted">{{ L.empty }}</p>
      <ul v-if="list.length" class="list">
        <li v-for="c in list" :key="c.id" class="item">
          <div class="who">
            <strong>{{ c.name }}<span v-if="!c.enabled" class="tag">{{ L.paused }}</span></strong>
            <span class="muted">{{ L.kinds[c.kind] }}<template v-if="c.hint"> · {{ c.hint }}</template> · {{ scope(c) }}</span>
            <span v-if="c.last_error" class="down-t note">{{ c.last_error }}</span>
            <span v-else class="muted note">{{ L.lastSent }} : <LocalTime v-if="c.last_sent_at" :iso="c.last_sent_at" /><template v-else>{{ L.never }}</template></span>
          </div>
          <div class="acts">
            <button type="button" class="btn" :disabled="testing !== null" @click="test(c)">{{ testing === c.id ? L.testing : L.test }}</button>
            <button type="button" class="btn" @click="open(c)">{{ L.edit }}</button>
            <ConfirmAction :ask="L.removeAsk(c.name)" :confirm="L.removeConfirm" :disabled="busy" @confirm="remove(c)">{{ L.remove }}</ConfirmAction>
          </div>
        </li>
      </ul>

      <form v-if="draft" ref="formEl" class="form" @submit.prevent="save">
        <label class="field">
          <span>{{ L.name }}</span>
          <input v-model="draft.name" type="text" class="input" :placeholder="L.namePlaceholder" required maxlength="80" autocomplete="off">
        </label>
        <label class="field">
          <span>{{ L.kind }}</span>
          <select v-model="draft.kind" class="input" :disabled="!!draft.id">
            <option v-for="(label, k) in L.kinds" :key="k" :value="k">{{ label }}</option>
          </select>
        </label>
        <label v-if="hasUrl" class="field">
          <span>{{ L.url[draft.kind] }}</span>
          <input v-model="draft.url" type="text" class="input mono" :placeholder="draft.id ? L.keep : L.urlPlaceholder[draft.kind]"
                 :required="!draft.id" autocomplete="off" spellcheck="false">
          <span class="help">{{ L.urlHelp[draft.kind] }}</span>
        </label>
        <label v-if="hasToken" class="field">
          <span>{{ tokenLabel }}</span>
          <input v-model="draft.token" type="password" class="input mono" :required="secretNeeded" autocomplete="new-password" spellcheck="false" :placeholder="secretKeep">
          <span v-if="moved" class="help warn-t">{{ secretAgain }}</span>
          <span class="help">{{ tokenHelp }}</span>
        </label>
        <label v-if="isTelegram" class="field">
          <span>{{ L.chatId }}</span>
          <input v-model="draft.chat_id" type="text" class="input mono" :required="!draft.id" autocomplete="off" spellcheck="false"
                 :placeholder="draft.id ? L.keep : '-1001234567890'">
          <span class="help">{{ L.chatIdHelp }}</span>
        </label>
        <template v-if="isTicket">
          <label class="field">
            <span>{{ isJira ? L.userJira : L.user }}</span>
            <input v-model="draft.user" type="text" class="input" :required="isSnow && (!draft.id || otherServer)" autocomplete="off" spellcheck="false" :placeholder="userKeep">
            <span class="help">{{ isJira ? L.userHelpJira : L.userHelpServicenow }}</span>
          </label>
          <label v-if="isSnow" class="field">
            <span>{{ L.password }}</span>
            <input v-model="draft.secret" type="password" class="input mono" :required="secretNeeded" autocomplete="new-password" spellcheck="false" :placeholder="secretKeep">
            <span v-if="moved" class="help warn-t">{{ secretAgain }}</span>
          </label>
          <template v-if="isJira">
            <label class="field">
              <span>{{ L.project }}</span>
              <input v-model="draft.project" type="text" class="input mono" :required="!draft.id" autocomplete="off" spellcheck="false" placeholder="OPS" :aria-describedby="draft.id ? undefined : 'tk-project'">
              <span id="tk-project" class="help">{{ L.projectHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.issueType }}</span>
              <input v-model="draft.issue_type" type="text" class="input" autocomplete="off" placeholder="Bug">
              <span class="help">{{ L.issueTypeHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.priorityJira }}</span>
              <input v-model="draft.priority" type="text" class="input" autocomplete="off" placeholder="High">
              <span class="help">{{ L.priorityJiraHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.transition }}</span>
              <input v-model="draft.transition" type="text" inputmode="numeric" class="input mono" autocomplete="off" placeholder="31">
              <span class="help">{{ L.transitionHelp }}</span>
            </label>
          </template>
          <template v-else>
            <label class="field">
              <span>{{ L.table }}</span>
              <input v-model="draft.table" type="text" class="input mono" autocomplete="off" spellcheck="false" placeholder="incident">
              <span class="help">{{ L.tableHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.urgency }}</span>
              <input v-model="draft.priority" type="text" inputmode="numeric" class="input" autocomplete="off" placeholder="2">
              <span class="help">{{ L.levelHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.impact }}</span>
              <input v-model="draft.impact" type="text" inputmode="numeric" class="input" autocomplete="off" placeholder="2">
            </label>
            <label class="field">
              <span>{{ L.assignGroup }}</span>
              <input v-model="draft.assign_group" type="text" class="input mono" autocomplete="off" spellcheck="false">
              <span class="help">{{ L.assignGroupHelp }}</span>
            </label>
            <label class="field">
              <span>{{ L.resolveState }}</span>
              <input v-model="draft.resolve_state" type="text" inputmode="numeric" class="input" autocomplete="off" placeholder="6">
              <span class="help">{{ L.resolveStateHelp }}</span>
            </label>
          </template>
          <p class="help">{{ L.ticketsHelp }}</p>
        </template>
        <label v-if="draft.kind === 'webhook'" class="field">
          <span>{{ L.secret }}</span>
          <input v-model="draft.secret" type="password" class="input mono" autocomplete="new-password" spellcheck="false" :placeholder="secretKeep">
          <span v-if="moved" class="help warn-t">{{ secretAgain }}</span>
          <span class="help">{{ L.secretHelp }}</span>
        </label>

        <fieldset class="field scope">
          <legend>{{ L.domains }}</legend>
          <label class="check"><input v-model="draft.all_domains" type="radio" :value="true" name="scope"> {{ L.allDomains }}</label>
          <label class="check"><input v-model="draft.all_domains" type="radio" :value="false" name="scope"> {{ L.someDomains }}</label>
          <template v-if="!draft.all_domains">
            <p v-if="groups?.length" class="sub-legend">{{ L.groupsTitle }}</p>
            <ul v-if="groups?.length" class="doms">
              <li v-for="g in groups" :key="g.id">
                <label class="check"><input v-model="draft.group_ids" type="checkbox" :value="g.id"> {{ g.name }}</label>
              </li>
            </ul>
            <p v-if="groups?.length" class="sub-legend">{{ L.domainsTitle }}</p>
            <ul class="doms">
              <li v-for="d in domains ?? []" :key="d.id">
                <label class="check"><input v-model="draft.domain_ids" type="checkbox" :value="d.id"> {{ d.name }}</label>
              </li>
            </ul>
          </template>
        </fieldset>
        <label class="check"><input v-model="draft.enabled" type="checkbox"> {{ L.enabled }}</label>

        <div class="acts">
          <button type="submit" class="btn primary" :disabled="busy">{{ busy ? L.saving : L.save }}</button>
          <button type="button" class="btn" :disabled="testing !== null || (!draft.id && !(draft.url.trim() || draft.token.trim()))" @click="test()">{{ testing === 'form' ? L.testing : L.test }}</button>
          <button type="button" class="btn" @click="draft = null">{{ L.cancel }}</button>
        </div>
      </form>
      <div v-else class="acts"><button type="button" class="btn primary" @click="open()">{{ L.add }}</button></div>

    </template>
  </section>
</template>

<style scoped>
.chans { display: grid; gap: 14px; }
.lead { margin: 0; max-width: 66ch; }
.list { list-style: none; margin: 0; padding: 0; display: grid; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.item { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; padding: 12px 16px; }
.item + .item { border-top: 1px solid var(--line-soft); }
.who { display: grid; gap: 2px; min-width: 0; }
.who .muted, .note { font-size: var(--step--1); overflow-wrap: anywhere; }
.tag { margin-left: 10px; padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); font-weight: 400; color: var(--ink-2); }
.acts, .ask { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.form { display: grid; gap: 14px; max-width: 520px; padding: 16px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.help { color: var(--ink-2); max-width: 62ch; }
.scope { margin: 0; padding: 0; border: 0; min-width: 0; }
.scope legend { padding: 0; margin-bottom: 4px; }
.check { display: flex; align-items: center; gap: 8px; color: var(--ink); font-size: var(--step-0); }
.doms { list-style: none; margin: 6px 0 0; padding: 8px 12px; max-height: 14rem; overflow: auto; display: grid; gap: 4px; border: 1px solid var(--line); border-radius: var(--radius); }
.sub-legend { margin: 10px 0 0; font-size: var(--step--1); color: var(--ink-2); }
.mono { font-family: var(--font-mono); font-size: var(--step--1); }
.up-t { color: var(--up); }
.warn-t { color: var(--degraded); }
.down-t { color: var(--down); }
.msg { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
</style>
