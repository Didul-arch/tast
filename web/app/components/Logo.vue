<template>
  <span class="logo"><span class="logo-mark"><Icon name="check" :size="14" :stroke="3" /></span><span class="logo-text">Tracker</span></span>
</template>

<style scoped>
.logo { display: inline-flex; align-items: center; gap: 11px; }
.logo-mark { width: 24px; height: 24px; border-radius: 6px; background: var(--accent); color: #fff; display: grid; place-items: center; }
.logo-text { font-size: 16px; line-height: 20px; font-weight: 700; color: var(--text); letter-spacing: -0.005em; }
</style>
