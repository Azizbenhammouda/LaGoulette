<script setup>
defineProps({ name: { type: String, required: true } });
</script>

<template>
  <svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"
       stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <template v-if="name === 'ship'">
      <path d="M3 16.5 5 12h14l2 4.5M7 12V8h10v4M10 8V5h4v3" />
      <path d="M3 19c1.5 1.2 3 1.2 4.5 0 1.5 1.2 3 1.2 4.5 0 1.5 1.2 3 1.2 4.5 0 1.5 1.2 3 1.2 4.5 0" />
    </template>
    <template v-else-if="name === 'overview'">
      <rect x="3" y="3" width="7" height="8" rx="1" /><rect x="14" y="3" width="7" height="5" rx="1" />
      <rect x="14" y="12" width="7" height="9" rx="1" /><rect x="3" y="15" width="7" height="6" rx="1" />
    </template>
    <template v-else-if="name === 'workflows'">
      <circle cx="6" cy="5" r="2" /><circle cx="18" cy="12" r="2" /><circle cx="6" cy="19" r="2" />
      <path d="M8 5h4a4 4 0 0 1 4 4v1M8 19h4a4 4 0 0 0 4-4v-1" />
    </template>
    <template v-else-if="name === 'vessels'">
      <path d="M3 16.5 5 12h14l2 4.5M7 12V8h10v4" /><path d="M3 19.5c3 1.5 6 1.5 9 0 3 1.5 6 1.5 9 0" />
    </template>
    <template v-else-if="name === 'berths'">
      <path d="M4 20V9l8-5 8 5v11" /><path d="M9 20v-6h6v6" />
    </template>
    <template v-else-if="name === 'containers'">
      <rect x="3" y="7" width="18" height="12" rx="1" /><path d="M7 7v12M11 7v12M15 7v12M19 7v12M3 4h18" />
    </template>
    <template v-else-if="name === 'trucks'">
      <path d="M2 6h11v10H2zM13 10h4l4 3v3h-8z" /><circle cx="6" cy="18" r="2" /><circle cx="17" cy="18" r="2" />
    </template>
    <template v-else-if="name === 'customs'">
      <path d="M12 3 4 6v6c0 4.5 3.4 8.2 8 9 4.6-.8 8-4.5 8-9V6l-8-3Z" /><path d="m9 12 2 2 4-4" />
    </template>
    <template v-else-if="name === 'analytics'">
      <path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />
    </template>
    <template v-else-if="name === 'refresh'">
      <path d="M20 7v5h-5M4 17v-5h5" /><path d="M5.5 9a7 7 0 0 1 11.6-2L20 12M4 12l2.9 5a7 7 0 0 0 11.6-2" />
    </template>
    <template v-else-if="name === 'plus'"><path d="M12 5v14M5 12h14" /></template>
    <template v-else-if="name === 'close'"><path d="m6 6 12 12M18 6 6 18" /></template>
    <template v-else-if="name === 'trash'"><path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13" /></template>
    <template v-else-if="name === 'menu'"><path d="M4 6h16M4 12h16M4 18h16" /></template>
    <template v-else-if="name === 'search'"><circle cx="11" cy="11" r="7" /><path d="m16 16 5 5" /></template>
    <template v-else-if="name === 'arrow'"><path d="M5 12h14M13 6l6 6-6 6" /></template>
    <template v-else><circle cx="12" cy="12" r="8" /></template>
  </svg>
</template>
