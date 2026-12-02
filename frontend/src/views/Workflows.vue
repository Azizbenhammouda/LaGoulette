<script setup>
import { computed, reactive, ref } from "vue";
import { workflow as workflowApi, formatDate } from "../api";
import { store, sortedWorkflows, loadWorkflows } from "../store";
import StatusBadge from "../components/StatusBadge.vue";
import WorkflowDrawer from "../components/WorkflowDrawer.vue";
import Icon from "../components/Icon.vue";

const search = ref("");
const filter = ref("ALL");
const selectedId = ref("");
const selected = computed(() => store.workflows.find((w) => w.id === selectedId.value) || null);

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase();
  return sortedWorkflows.value
    .filter((w) => filter.value === "ALL" || w.status === filter.value)
    .filter((w) => !q || [w.vesselName, w.assetId, w.imo, w.berthName, w.stage]
      .some((v) => v?.toLowerCase().includes(q)));
});

const showForm = ref(false);
const form = reactive({
  assetId: "", imo: "", name: "", flag: "Panama", vesselType: "Container Ship",
  cargoDescription: "General cargo", documentReference: "", containers: "",
});
const formMessage = ref({ text: "", ok: true });

async function registerProfile() {
  const containers = form.containers.split(/[\s,]+/).filter(Boolean).map((entry) => {
    const [containerNumber, cargoType = "GENERAL"] = entry.split(":");
    return { containerNumber, cargoType: cargoType.toUpperCase() };
  });
  try {
    await workflowApi.registerProfile({ ...form, containers });
    formMessage.value = { ok: true, text: `Profile for ${form.assetId} saved. Its workflow starts when the vessel enters the arrival zone.` };
  } catch (error) {
    formMessage.value = { ok: false, text: error.message };
  }
}
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Orchestrator · Kafka · gRPC · SOAP · REST · GraphQL</div>
      <h1>Arrival workflows</h1>
      <p class="subtitle">Started from <code>VESSEL_ARRIVAL_ZONE_ENTERED</code> alerts on Kafka. Each one runs customs clearance (SOAP), berth and container allocation (REST) and publishes the profile to analytics (GraphQL).</p>
    </div>
    <div class="actions">
      <button class="button" type="button" @click="loadWorkflows"><Icon name="refresh" />Refresh</button>
      <button class="button primary" type="button" @click="showForm = !showForm"><Icon name="plus" />Vessel profile</button>
    </div>
  </div>

  <article v-if="showForm" class="panel">
    <div class="panel-heading"><div><h2>Register a vessel profile</h2><p class="muted">The orchestrator needs a profile before that AIS asset reaches the arrival zone.</p></div></div>
    <form class="form-grid" @submit.prevent="registerProfile">
      <label>AIS asset ID<input v-model.trim="form.assetId" required placeholder="SHIP-009"></label>
      <label>IMO (7 digits)<input v-model.trim="form.imo" required pattern="\d{7}" placeholder="7654321"></label>
      <label>Name<input v-model.trim="form.name" required placeholder="Cargo Ship 9"></label>
      <label>Flag<input v-model.trim="form.flag" required></label>
      <label>Vessel type<input v-model.trim="form.vesselType" required></label>
      <label>Document reference<input v-model.trim="form.documentReference" required placeholder="DOC-009"></label>
      <label class="wide">Cargo description<input v-model.trim="form.cargoDescription" required></label>
      <label class="wide">Containers <span class="muted">(NUMBER or NUMBER:TYPE, separated by commas; types GENERAL, REEFER, HAZARDOUS, BULK)</span>
        <input v-model="form.containers" required placeholder="SPT765432101, SPT765432102:REEFER">
      </label>
      <div class="wide form-actions">
        <span v-if="formMessage.text" :class="formMessage.ok ? 'ok-text' : 'error-text'">{{ formMessage.text }}</span>
        <button class="button primary" type="submit">Save profile</button>
      </div>
    </form>
  </article>

  <article class="panel">
    <div class="panel-heading">
      <h2>{{ filtered.length }} workflows</h2>
      <div class="toolbar">
        <label class="search"><Icon name="search" /><input v-model="search" type="search" placeholder="Search vessels, IMO, berth"></label>
        <select v-model="filter" aria-label="Status filter">
          <option value="ALL">All statuses</option>
          <option value="RUNNING">Running</option>
          <option value="COMPLETED">Completed</option>
          <option value="FAILED">Failed</option>
        </select>
      </div>
    </div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Vessel</th><th>Status</th><th>Stage</th><th>Customs</th><th>Berth / terminal</th><th>ETA</th><th>Updated</th></tr></thead>
        <tbody>
          <tr v-for="w in filtered" :key="w.id" class="clickable" tabindex="0" @click="selectedId = w.id" @keydown.enter="selectedId = w.id">
            <td><div class="strong">{{ w.vesselName || w.assetId }}</div><div class="muted small">{{ w.imo ? "IMO " + w.imo : "AIS " + w.assetId }}</div></td>
            <td><StatusBadge :value="w.status" /></td>
            <td>{{ w.stage || "—" }}</td>
            <td>{{ w.clearanceStatus || w.customsStatus || "—" }}</td>
            <td>{{ w.berthName ? w.berthName + " / " + (w.terminal || "—") : "Pending" }}</td>
            <td>{{ formatDate(w.eta) }}</td>
            <td>{{ formatDate(w.updatedAt) }}</td>
          </tr>
          <tr v-if="!filtered.length"><td colspan="7" class="empty">{{ store.loading ? "Loading…" : "No workflows. Run the simulator (docker compose --profile demo up) to trigger one." }}</td></tr>
        </tbody>
      </table>
    </div>
  </article>

  <WorkflowDrawer :item="selected" @close="selectedId = ''" />
</template>
