<script setup lang="ts">
useHead({ titleTemplate: (t) => (t && t !== 'Tast' ? `${t} · Tast` : 'Tast') })
</script>

<template>
  <NuxtLayout><NuxtPage /></NuxtLayout>
</template>
