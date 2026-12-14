<script setup lang="ts">
import type { Note } from '~/utils/types'
const props = defineProps<{ note: Note; titles: string[] }>()
const parsed = computed(() => parseFrontmatter(props.note.body))
const segs = computed(() => excerpt(parsed.value.content))
const tags = computed(() => tagsOf(parsed.value.props))
const boxes = computed(() => checkboxStats(parsed.value.content))
</script>

<template>
  <NuxtLink :to="`/notes/${note.id}`" class="card ncard">
    <h3 class="ntitle truncate">{{ note.title }}</h3>
    <p v-if="segs.length" class="nbody">
      <template v-for="(s, i) in segs" :key="i"><span v-if="s.link" class="nlink">{{ s.text }}</span><template v-else>{{ s.text }}</template></template>
    </p>
    <div v-if="tags.length || boxes.total" class="nmeta">
      <span v-if="tags.length" class="chip tag">#{{ tags[0] }}</span>
      <span v-if="boxes.total">{{ boxes.done }} of {{ boxes.total }} checked</span>
    </div>
  </NuxtLink>
</template>

<style scoped>
.ncard { display: block; padding: 15px 17px 16px; }
.ncard:hover { border-color: #d4d4d8; }
.ntitle { font-size: 15px; line-height: 20px; font-weight: 600; color: var(--text); }
.nbody { margin-top: 3px; font-size: 14px; line-height: 21px; color: var(--muted); display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.nlink { color: var(--link); }
.nmeta { margin-top: 6px; display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--muted); }
.nmeta .chip { height: 20px; font-size: 12px; }
</style>
