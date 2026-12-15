<script setup lang="ts">
import type { Task } from '~/utils/types'

// A task on its own page: room for a long Markdown description with images.
const route = useRoute()
const id = computed(() => route.params.id as string)
const { data: task, error } = await useAsyncData(`task-${id.value}`, () => api<Task>(`/api/tasks/${id.value}`), { watch: [id] })
useHead(() => ({ title: task.value?.title }))
// Deleted: back to its project.
function gone() { navigateTo(task.value?.project_id ? `/projects/${task.value.project_id}` : '/') }
</script>

<template>
  <div v-if="error" class="card empty">This task doesn't exist, or it's in a project you're not part of.</div>
  <TaskModal v-else-if="task" :key="task.id" page :task="task" @close="gone" />
</template>
