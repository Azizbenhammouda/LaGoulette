<script setup>
import { onMounted, reactive, ref } from "vue";
import { rest, formatDate } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const vessels = ref([]);
const loading = ref(true);
const message = ref({ text: "", ok: true });
const form = reactive({ name: "", imo: "", flag: "", vessel_type: "Container Ship" });

async function load() {
  loading.value = true;
  try {
    vessels.value = (await rest.vessels()) || [];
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

const create = () => act(async () => {
  await rest.createVessel({ ...form });
  Object.assign(form, { name: "", imo: "", flag: "" });
}, "Vessel registered.");
const toggle = (v) => act(
  () => rest.updateVessel(v.id, v.status
    ? { status: false, departure: new Date().toISOString() }
    : { status: true, arrival: new Date().toISOString() }),
  v.status ? `${v.name} marked as departed.` : `${v.name} marked as in port.`,
);
const remove = (v) => act(() => rest.deleteVessel(v.id), `${v.name} deleted.`);

onMounted(load);
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port-Management · REST · Redis read cache</div>
      <h1>Vessels</h1>
      <p class="subtitle">Vessel registry stored in PostgreSQL. Reads are cached in Redis and invalidated on every write.</p>
    </div>
    <button class="button" type="button" @click="load"><Icon name="refresh" />Refresh</button>
  </div>

  <article class="panel">
    <div class="panel-heading"><h2>Register vessel</h2></div>
    <form class="form-inline" @submit.prevent="create">
      <label>Name<input v-model.trim="form.name" required></label>
      <label>IMO<input v-model.trim="form.imo" required pattern="\d{7}" placeholder="7 digits"></label>
      <label>Flag<input v-model.trim="form.flag" required></label>
      <label>Type<input v-model.trim="form.vessel_type" required></label>
      <button class="button primary" type="submit"><Icon name="plus" />Register</button>
    </form>
    <p v-if="message.text" :class="message.ok ? 'ok-text' : 'error-text'">{{ message.text }}</p>
  </article>

  <article class="panel">
    <div class="panel-heading"><h2>{{ vessels.length }} vessels</h2></div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Name</th><th>IMO</th><th>Flag</th><th>Type</th><th>In port</th><th>Arrival</th><th>Departure</th><th></th></tr></thead>
        <tbody>
          <tr v-for="v in vessels" :key="v.id">
            <td class="strong">{{ v.name }}</td>
            <td class="mono">{{ v.imo }}</td>
            <td>{{ v.flag || "—" }}</td>
            <td>{{ v.vessel_type || "—" }}</td>
            <td><StatusBadge :value="v.status ? 'In port' : 'Away'" /></td>
            <td>{{ formatDate(v.arrival) }}</td>
            <td>{{ formatDate(v.departure) }}</td>
            <td class="row-actions">
              <button class="button small" type="button" @click="toggle(v)">{{ v.status ? "Depart" : "Arrive" }}</button>
              <button class="icon-button danger" type="button" aria-label="Delete" @click="remove(v)"><Icon name="trash" /></button>
            </td>
          </tr>
          <tr v-if="!vessels.length"><td colspan="8" class="empty">{{ loading ? "Loading…" : "No vessels registered yet." }}</td></tr>
        </tbody>
      </table>
    </div>
  </article>
</template>
