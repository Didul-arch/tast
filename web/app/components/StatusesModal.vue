<script setup lang="ts">
import type { ID, Status } from '~/utils/types'

// Rename, reorder (= board column order), add, and tick which statuses count as done.
// Saved as one list; the server refuses to delete a status that still has tasks.
const props = defineProps<{ rootId: ID }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { get } = useStatuses()

const COLORS = ['#71717a', '#4f46e5', '#9333ea', '#15803d', '#b45309', '#0369a1', '#be185d', '#0f766e']
type Row = { id: string; name: string; color: string; is_done: boolean }
const rows = ref<Row[]>((await get(props.rootId, true)).map((s: Status) => ({ id: s.id, name: s.name, color: s.color, is_done: s.is_done })))
const error = ref('')
const saving = ref(false)

function move(i: number, by: number) {
  const j = i + by
  if (j < 0 || j >= rows.value.length) return
  const list = rows.value
  ;[list[i], list[j]] = [list[j]!, list[i]!]
}
function add() {
  rows.value.push({ id: '', name: 'New status', color: COLORS[rows.value.length % COLORS.length]!, is_done: false })
}
function nextColor(r: Row) { r.color = COLORS[(COLORS.indexOf(r.color) + 1) % COLORS.length]! }

async function save() {
  error.value = ''
  saving.value = true
  try {
    await api(`/api/projects/${props.rootId}/statuses`, { method: 'PUT', body: rows.value })
    await get(props.rootId, true)
    emit('saved'); emit('close')
  } catch (e) { error.value = (e as Error).message } finally { saving.value = false }
}
</script>

<template>
  <Modal title="Statuses" :width="560" @close="emit('close')">
    <div class="sm">
      <div class="row head">
        <div>
          <h2 class="mtitle">Statuses</h2>
          <p class="hint">For this project and its sub-projects. The order here is the board's column order.</p>
        </div>
        <button class="x" type="button" aria-label="Close" @click="emit('close')"><Icon name="x" :size="20" /></button>
      </div>
      <div class="rows">
        <div v-for="(r, i) in rows" :key="r.id || `new-${i}`" class="srow">
          <button type="button" class="swatch" :style="{ background: r.color }" title="Change colour" :aria-label="`Colour of ${r.name}`" @click="nextColor(r)" />
          <input v-model="r.name" class="input name" :aria-label="`Status ${i + 1} name`" maxlength="40">
          <label class="done"><input v-model="r.is_done" class="check" type="checkbox"> Counts as done</label>
          <button type="button" class="ib" :disabled="i === 0" aria-label="Move up" @click="move(i, -1)"><Icon name="chevronUp" :size="16" /></button>
          <button type="button" class="ib" :disabled="i === rows.length - 1" aria-label="Move down" @click="move(i, 1)"><Icon name="chevronDown" :size="16" /></button>
          <button type="button" class="ib" :disabled="rows.length === 1" aria-label="Delete status" @click="rows.splice(i, 1)"><Icon name="trash" :size="15" /></button>
        </div>
        <button type="button" class="btn btn-soft addst" @click="add">+ Add status</button>
        <p class="note">Progress counts tasks in statuses marked "Counts as done". A status that still has tasks can't be deleted until they are moved.</p>
        <p v-if="error" class="error">{{ error }}</p>
      </div>
      <div class="row foot">
        <button class="btn btn-primary btn-lg" type="button" :disabled="saving" @click="save">Done</button>
      </div>
    </div>
  </Modal>
</template>

<style scoped>
.sm { margin: -28px -29px -29px; }
.head { justify-content: space-between; align-items: flex-start; padding: 18px 20px 14px; border-bottom: 1px solid var(--divider); }
.mtitle { font-size: 17px; line-height: 22px; font-weight: 600; }
.hint { margin-top: 2px; font-size: 13px; color: var(--muted); }
.x { color: var(--text-2); padding: 4px; margin: -2px -4px; }
.rows { padding: 8px 20px 16px; }
.srow { display: flex; align-items: center; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--divider); }
.swatch { width: 12px; height: 12px; border-radius: 50%; flex: none; margin: 0 2px; }
.name { height: 40px; flex: 1; min-width: 0; font-size: 14px; border-radius: 8px; }
.done { display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--text-2); white-space: nowrap; }
.ib { width: 28px; height: 28px; display: grid; place-items: center; border-radius: 6px; color: var(--muted); flex: none; }
.ib:hover:not(:disabled) { background: var(--chip); color: var(--text); }
.ib:disabled { opacity: 0.35; cursor: default; }
.addst { margin-top: 14px; height: 34px; padding: 0 12px; font-size: 13px; }
.note { margin-top: 14px; font-size: 13px; line-height: 19px; color: var(--muted); }
.error { margin-top: 10px; color: var(--warn-text); font-size: 13px; }
.foot { justify-content: flex-end; padding: 14px 20px; border-top: 1px solid var(--divider); }
</style>
