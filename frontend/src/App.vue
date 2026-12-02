<script setup>
import { onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { navigation } from "./router";
import { store, startLiveState } from "./store";
import Icon from "./components/Icon.vue";

const route = useRoute();
const menuOpen = ref(false);
watch(() => route.fullPath, () => { menuOpen.value = false; });
onMounted(startLiveState);
</script>

<template>
  <div class="app-shell" :class="{ 'menu-open': menuOpen }">
    <aside class="sidebar">
      <div class="brand">
        <span class="brand-mark"><Icon name="ship" /></span>
        <span><span class="brand-name">SmartPort</span><span class="brand-subtitle">Operations center</span></span>
      </div>
      <nav>
        <RouterLink
          v-for="item in navigation"
          :key="item.name"
          :to="item.path"
          class="nav-item"
          active-class=""
          exact-active-class="active"
        >
          <Icon :name="item.name" />
          <span class="nav-label">{{ item.label }}</span>
          <span v-if="item.name === 'workflows'" class="nav-count">{{ store.workflows.length }}</span>
          <span v-else-if="item.protocol" class="nav-proto">{{ item.protocol }}</span>
        </RouterLink>
      </nav>
      <div class="sidebar-bottom">
        <div class="connection-line">
          <span class="dot" :class="store.stream"></span>Workflow stream {{ store.stream }}
        </div>
        <div class="sidebar-note">All traffic via API gateway :8080</div>
      </div>
    </aside>
    <div class="scrim" @click="menuOpen = false"></div>

    <div class="workspace">
      <header class="topbar">
        <button class="icon-button menu-button" type="button" aria-label="Open menu" @click="menuOpen = !menuOpen">
          <Icon name="menu" />
        </button>
        <div class="breadcrumb">SmartPort <span aria-hidden="true">/</span>
          <strong>{{ navigation.find((n) => n.name === route.name)?.label || "Overview" }}</strong>
        </div>
        <div class="topbar-live"><span class="dot" :class="store.stream"></span>{{ store.stream === "live" ? "Live" : "Connecting…" }}</div>
      </header>
      <main class="content">
        <div v-if="store.error" class="banner error">{{ store.error }}</div>
        <RouterView />
      </main>
    </div>
  </div>
</template>
