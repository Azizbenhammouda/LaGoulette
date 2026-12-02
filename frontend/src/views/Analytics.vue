<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { graphql, formatDate } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const QUERY = `{
  analytics {
    vesselCount arrivingVessels dockedVessels departedVessels containerCount
    terminalCongestion { terminal occupiedBerths totalBerths occupancyRate }
    containerProcessing { status count }
  }
  vessels {
    id name imoNumber flag status eta customsClearance containerCount
    berth { name terminal }
  }
  alerts { id vesselId message severity status createdAt }
}`;

const data = ref(null);
const error = ref("");
const showQuery = ref(false);

const maxProcessing = computed(() => Math.max(1, ...(data.value?.analytics.containerProcessing.map((c) => c.count) || [])));

async function load() {
  try {
    data.value = await graphql(QUERY);
    error.value = "";
  } catch (e) {
    error.value = e.message;
  }
}

let timer;
onMounted(() => { load(); timer = setInterval(load, 5000); });
onBeforeUnmount(() => clearInterval(timer));
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port-Analytics · GraphQL aggregation over REST · SOAP · gRPC</div>
      <h1>Analytics</h1>
      <p class="subtitle">One GraphQL request; the service resolves it live from Port-Management (REST), Douane customs (SOAP), workflow berth links (orchestrator) and the Port-Monitoring alert stream (gRPC). Playground: <a class="link" href="/graphql/" target="_blank" rel="noopener">/graphql/</a></p>
    </div>
    <div class="actions">
      <button class="button" type="button" @click="showQuery = !showQuery">{{ showQuery ? "Hide" : "Show" }} query</button>
      <button class="button" type="button" @click="load"><Icon name="refresh" />Refresh</button>
    </div>
  </div>

  <pre v-if="showQuery" class="code panel">{{ QUERY }}</pre>
  <div v-if="error" class="banner error">{{ error }}</div>

  <template v-if="data">
    <section class="stats-grid">
      <article class="stat"><div class="stat-label">Vessels tracked</div><div class="stat-value">{{ data.analytics.vesselCount }}</div></article>
      <article class="stat"><div class="stat-label">Arriving</div><div class="stat-value">{{ data.analytics.arrivingVessels }}</div></article>
      <article class="stat"><div class="stat-label">Docked</div><div class="stat-value">{{ data.analytics.dockedVessels }}</div></article>
      <article class="stat"><div class="stat-label">Departed</div><div class="stat-value">{{ data.analytics.departedVessels }}</div></article>
      <article class="stat"><div class="stat-label">Containers</div><div class="stat-value">{{ data.analytics.containerCount }}</div></article>
    </section>

    <section class="grid-2">
      <article class="panel">
        <div class="panel-heading"><h2>Terminal congestion</h2></div>
        <div v-if="!data.analytics.terminalCongestion.length" class="empty">No terminal data yet.</div>
        <div v-for="t in data.analytics.terminalCongestion" :key="t.terminal" class="bar-row">
          <div class="bar-label"><span class="strong">{{ t.terminal }}</span><span class="muted">{{ t.occupiedBerths }}/{{ t.totalBerths }} berths · {{ Math.round(t.occupancyRate) }}%</span></div>
          <div class="meter"><span :style="{ width: Math.min(100, t.occupancyRate) + '%' }"></span></div>
        </div>
      </article>
      <article class="panel">
        <div class="panel-heading"><h2>Container processing</h2></div>
        <div v-if="!data.analytics.containerProcessing.length" class="empty">No containers processed yet.</div>
        <div v-for="c in data.analytics.containerProcessing" :key="c.status" class="bar-row">
          <div class="bar-label"><span class="strong">{{ c.status }}</span><span class="muted">{{ c.count }}</span></div>
          <div class="meter"><span :style="{ width: (c.count / maxProcessing) * 100 + '%' }"></span></div>
        </div>
      </article>
    </section>

    <article class="panel">
      <div class="panel-heading"><h2>Vessel profiles</h2><span class="muted small">customs from SOAP · berth from workflows</span></div>
      <div class="table-wrap">
        <table>
          <thead><tr><th>Vessel</th><th>IMO</th><th>Status</th><th>Customs</th><th>Berth</th><th>Containers</th><th>ETA</th></tr></thead>
          <tbody>
            <tr v-for="v in data.vessels" :key="v.id">
              <td class="strong">{{ v.name }}</td>
              <td class="mono">{{ v.imoNumber }}</td>
              <td><StatusBadge :value="v.status" /></td>
              <td><StatusBadge :value="v.customsClearance" /></td>
              <td>{{ v.berth ? v.berth.name + " · " + v.berth.terminal : "—" }}</td>
              <td>{{ v.containerCount }}</td>
              <td>{{ formatDate(v.eta) }}</td>
            </tr>
            <tr v-if="!data.vessels.length"><td colspan="7" class="empty">No vessels registered in Port-Management yet.</td></tr>
          </tbody>
        </table>
      </div>
    </article>

    <article class="panel">
      <div class="panel-heading"><h2>Active operational alerts <span class="proto">gRPC</span></h2></div>
      <div v-if="!data.alerts.length" class="empty">No active alerts.</div>
      <div v-for="a in data.alerts" :key="a.id" class="list-row">
        <div><div class="strong">{{ a.message }}</div><div class="muted small">{{ formatDate(a.createdAt) }}</div></div>
        <StatusBadge :value="a.severity" />
      </div>
    </article>
  </template>
  <div v-else-if="!error" class="empty">Loading analytics…</div>
</template>
