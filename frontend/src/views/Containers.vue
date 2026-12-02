<script setup>
import { computed, onMounted, reactive, ref, watch } from "vue";
import { rest } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const NEXT = { EXPECTED: "UNLOADED", UNLOADED: "STORED", STORED: "COLLECTED" };
const containers = ref([]);
const vessels = ref([]);
const loading = ref(true);
const message = ref({ text: "", ok: true });
const filters = reactive({ status: "", cargo_type: "", vessel_id: "" });
const form = reactive({ container_number: "", cargo_type: "GENERAL", vessel_id: "" });

const vesselName = computed(() => Object.fromEntries(vessels.value.map((v) => [v.id, v.name])));

async function load() {
  loading.value = true;
  try {
    const [list, vs] = await Promise.all([rest.containers(filters), rest.vessels()]);
    containers.value = (list || []).sort((a, b) => a.container_number.localeCompare(b.container_number));
    vessels.value = vs || [];
    if (!form.vessel_id && vessels.value.length) form.vessel_id = vessels.value[0].id;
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

const create = () => act(async () => { await rest.createContainer({ ...form }); form.container_number = ""; }, "Container registered.");
const advance = (c) => act(() => rest.changeContainerStatus(c.id, NEXT[c.status]), `${c.container_number} → ${NEXT[c.status]}`);
const remove = (c) => act(() => rest.deleteContainer(c.id), `${c.container_number} deleted.`);

watch(filters, load);
onMounted(load);
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port-Management · REST · Redis read cache</div>
      <h1>Containers</h1>
      <p class="subtitle">Lifecycle EXPECTED → UNLOADED → STORED → COLLECTED. Stored containers can be booked for truck pickup.</p>
    </div>
    <button class="button" type="button" @click="load"><Icon name="refresh" />Refresh</button>
  </div>

  <article class="panel">
    <div class="panel-heading"><h2>Register container</h2></div>
    <form class="form-inline" @submit.prevent="create">
      <label>Number<input v-model.trim="form.container_number" required placeholder="MSCU1234567"></label>
      <label>Cargo type
        <select v-model="form.cargo_type"><option>GENERAL</option><option>REEFER</option><option>HAZARDOUS</option><option>BULK</option></select>
      </label>
      <label>Vessel
        <select v-model="form.vessel_id" required>
          <option v-if="!vessels.length" value="" disabled>Register a vessel first</option>
          <option v-for="v in vessels" :key="v.id" :value="v.id">{{ v.name }} ({{ v.imo }})</option>
        </select>
      </label>
      <button class="button primary" type="submit" :disabled="!vessels.length"><Icon name="plus" />Register</button>
    </form>
    <p v-if="message.text" :class="message.ok ? 'ok-text' : 'error-text'">{{ message.text }}</p>
  </article>

  <article class="panel">
    <div class="panel-heading">
      <h2>{{ containers.length }} containers</h2>
      <div class="toolbar">
        <select v-model="filters.status" aria-label="Status"><option value="">All statuses</option><option v-for="s in ['EXPECTED','UNLOADED','STORED','COLLECTED']" :key="s">{{ s }}</option></select>
        <select v-model="filters.cargo_type" aria-label="Cargo"><option value="">All cargo</option><option v-for="s in ['GENERAL','REEFER','HAZARDOUS','BULK']" :key="s">{{ s }}</option></select>
        <select v-model="filters.vessel_id" aria-label="Vessel"><option value="">All vessels</option><option v-for="v in vessels" :key="v.id" :value="v.id">{{ v.name }}</option></select>
      </div>
    </div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Container</th><th>Cargo</th><th>Vessel</th><th>Status</th><th></th></tr></thead>
        <tbody>
          <tr v-for="c in containers" :key="c.id">
            <td class="strong mono">{{ c.container_number }}</td>
            <td>{{ c.cargo_type }}</td>
            <td>{{ vesselName[c.vessel_id] || "—" }}</td>
            <td><StatusBadge :value="c.status" /></td>
            <td class="row-actions">
              <button v-if="NEXT[c.status]" class="button small" type="button" @click="advance(c)">Mark {{ NEXT[c.status].toLowerCase() }}</button>
              <button v-if="c.status === 'EXPECTED'" class="icon-button danger" type="button" aria-label="Delete" @click="remove(c)"><Icon name="trash" /></button>
            </td>
          </tr>
          <tr v-if="!containers.length"><td colspan="5" class="empty">{{ loading ? "Loading…" : "No containers match." }}</td></tr>
        </tbody>
      </table>
    </div>
  </article>
</template>
