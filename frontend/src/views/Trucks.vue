<script setup>
import { computed, onMounted, reactive, ref } from "vue";
import { rest, formatDate } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const NEXT = { SCHEDULED: ["ARRIVED", "CANCELLED"], ARRIVED: ["COMPLETED", "CANCELLED"] };
const appointments = ref([]);
const containers = ref([]);
const loading = ref(true);
const message = ref({ text: "", ok: true });

function defaultSlot() {
  const d = new Date(Date.now() + 2 * 3600 * 1000);
  d.setMinutes(0, 0, 0);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:00`;
}
const form = reactive({ container_id: "", truck_plate: "", driver_name: "", scheduled_at: defaultSlot() });

const stored = computed(() => containers.value.filter((c) => c.status === "STORED"));
const containerNumber = computed(() => Object.fromEntries(containers.value.map((c) => [c.id, c.container_number])));

async function load() {
  loading.value = true;
  try {
    const [list, cs] = await Promise.all([rest.trucks(), rest.containers()]);
    appointments.value = (list || []).sort((a, b) => new Date(a.scheduled_at) - new Date(b.scheduled_at));
    containers.value = cs || [];
    if (!stored.value.some((c) => c.id === form.container_id)) form.container_id = stored.value[0]?.id || "";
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
  await rest.createTruck({ ...form, scheduled_at: new Date(form.scheduled_at).toISOString() });
  Object.assign(form, { truck_plate: "", driver_name: "" });
}, "Pickup scheduled.");
const setStatus = (a, s) => act(() => rest.changeTruckStatus(a.id, s), `Appointment ${s.toLowerCase()}.`);
const remove = (a) => act(() => rest.deleteTruck(a.id), "Appointment deleted.");

onMounted(load);
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port-Management · REST</div>
      <h1>Truck appointments</h1>
      <p class="subtitle">Pickup slots for stored containers (max 10 trucks per hour). Completing a pickup marks the container collected.</p>
    </div>
    <button class="button" type="button" @click="load"><Icon name="refresh" />Refresh</button>
  </div>

  <article class="panel">
    <div class="panel-heading"><h2>Schedule a pickup</h2></div>
    <form class="form-inline" @submit.prevent="create">
      <label>Container
        <select v-model="form.container_id" required>
          <option v-if="!stored.length" value="" disabled>No STORED containers</option>
          <option v-for="c in stored" :key="c.id" :value="c.id">{{ c.container_number }}</option>
        </select>
      </label>
      <label>Truck plate<input v-model.trim="form.truck_plate" required placeholder="TN-1234"></label>
      <label>Driver<input v-model.trim="form.driver_name" placeholder="Name"></label>
      <label>Slot<input v-model="form.scheduled_at" type="datetime-local" required></label>
      <button class="button primary" type="submit" :disabled="!stored.length"><Icon name="plus" />Schedule</button>
    </form>
    <p v-if="message.text" :class="message.ok ? 'ok-text' : 'error-text'">{{ message.text }}</p>
  </article>

  <article class="panel">
    <div class="panel-heading"><h2>{{ appointments.length }} appointments</h2></div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Slot</th><th>Container</th><th>Truck</th><th>Driver</th><th>Status</th><th></th></tr></thead>
        <tbody>
          <tr v-for="a in appointments" :key="a.id">
            <td>{{ formatDate(a.scheduled_at) }}</td>
            <td class="mono">{{ containerNumber[a.container_id] || a.container_id.slice(0, 8) }}</td>
            <td class="strong">{{ a.truck_plate }}</td>
            <td>{{ a.driver_name || "—" }}</td>
            <td><StatusBadge :value="a.status" /></td>
            <td class="row-actions">
              <button v-for="s in NEXT[a.status] || []" :key="s" class="button small" type="button" @click="setStatus(a, s)">{{ s.toLowerCase() }}</button>
              <button v-if="['SCHEDULED','CANCELLED'].includes(a.status)" class="icon-button danger" type="button" aria-label="Delete" @click="remove(a)"><Icon name="trash" /></button>
            </td>
          </tr>
          <tr v-if="!appointments.length"><td colspan="6" class="empty">{{ loading ? "Loading…" : "No truck appointments." }}</td></tr>
        </tbody>
      </table>
    </div>
  </article>
</template>
