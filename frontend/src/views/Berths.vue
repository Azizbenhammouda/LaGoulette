<script setup>
import { computed, onMounted, reactive, ref } from "vue";
import { rest } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const berths = ref([]);
const loading = ref(true);
const message = ref({ text: "", ok: true });
const form = reactive({ name: "", terminal: "Container Terminal" });

const terminals = computed(() => {
  const groups = {};
  for (const b of berths.value) {
    groups[b.terminal] ??= { terminal: b.terminal, total: 0, occupied: 0 };
    groups[b.terminal].total++;
    if (b.status === "occupied") groups[b.terminal].occupied++;
  }
  return Object.values(groups).sort((a, b) => a.terminal.localeCompare(b.terminal));
});

async function load() {
  loading.value = true;
  try {
    berths.value = ((await rest.berths()) || []).sort((a, b) => a.name.localeCompare(b.name));
  } catch (error) {
    message.value = { ok: false, text: error.message };
  } finally {
    loading.value = false;
  }
}

async function act(fn, success) {
  try {
    await fn();
    message.value = { ok: true, text: success };
    await load();
  } catch (error) {
    message.value = { ok: false, text: error.message };
  }
}

const create = () => act(async () => { await rest.createBerth({ ...form }); form.name = ""; }, "Berth created.");
const reserve = (b) => act(() => rest.reserveBerth(b.name), `${b.name} reserved.`);
const release = (b) => act(() => rest.releaseBerth(b.id), `${b.name} released.`);
const remove = (b) => act(() => rest.deleteBerth(b.id), `${b.name} deleted.`);

onMounted(load);
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port-Management · REST</div>
      <h1>Berths</h1>
      <p class="subtitle">Berth inventory and reservations. The orchestrator reserves the first available berth for each arriving vessel.</p>
    </div>
    <button class="button" type="button" @click="load"><Icon name="refresh" />Refresh</button>
  </div>

  <section v-if="terminals.length" class="stats-grid">
    <article v-for="t in terminals" :key="t.terminal" class="stat">
      <div class="stat-label">{{ t.terminal }}</div>
      <div class="stat-value">{{ t.total - t.occupied }}<small>/{{ t.total }}</small></div>
      <div class="meter"><span :style="{ width: (t.occupied / t.total) * 100 + '%' }"></span></div>
      <div class="stat-caption">{{ t.occupied }} occupied</div>
    </article>
  </section>

  <article class="panel">
    <div class="panel-heading"><h2>Add berth</h2></div>
    <form class="form-inline" @submit.prevent="create">
      <label>Name<input v-model.trim="form.name" required placeholder="Berth-B2"></label>
      <label>Terminal<input v-model.trim="form.terminal" required></label>
      <button class="button primary" type="submit"><Icon name="plus" />Add berth</button>
    </form>
    <p v-if="message.text" :class="message.ok ? 'ok-text' : 'error-text'">{{ message.text }}</p>
  </article>

  <article class="panel">
    <div class="panel-heading"><h2>{{ berths.length }} berths</h2></div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Berth</th><th>Terminal</th><th>Status</th><th></th></tr></thead>
        <tbody>
          <tr v-for="b in berths" :key="b.id">
            <td class="strong">{{ b.name }}</td>
            <td>{{ b.terminal }}</td>
            <td><StatusBadge :value="b.status" /></td>
            <td class="row-actions">
              <button v-if="b.status === 'available'" class="button small" type="button" @click="reserve(b)">Reserve</button>
              <button v-else class="button small" type="button" @click="release(b)">Release</button>
              <button class="icon-button danger" type="button" aria-label="Delete" :disabled="b.status !== 'available'" @click="remove(b)"><Icon name="trash" /></button>
            </td>
          </tr>
          <tr v-if="!berths.length"><td colspan="4" class="empty">{{ loading ? "Loading…" : "No berths yet. Add one above." }}</td></tr>
        </tbody>
      </table>
    </div>
  </article>
</template>
