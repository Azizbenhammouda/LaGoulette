<script setup>
import { computed, onMounted, onBeforeUnmount, ref } from "vue";
import { RouterLink } from "vue-router";
import { rest, graphql, formatDate, formatTime } from "../api";
import { store, sortedWorkflows } from "../store";
import { useTelemetry } from "../components/useTelemetry";
import PortMap from "../components/PortMap.vue";
import StatusBadge from "../components/StatusBadge.vue";
import WorkflowDrawer from "../components/WorkflowDrawer.vue";
import Icon from "../components/Icon.vue";

const counts = ref({ vessels: null, inPort: null, berths: null, freeBerths: null, containers: null });
const analytics = ref(null);
const health = ref([
  { key: "gateway", name: "API gateway", proto: "HTTP / h2c", url: "/healthz", ok: null },
  { key: "rest", name: "Port-Management", proto: "REST", url: "/api/berths", ok: null },
  { key: "graphql", name: "Port-Analytics", proto: "GraphQL", url: "/graphql/healthz", ok: null },
  { key: "soap", name: "Douane", proto: "SOAP", url: "/soap/ws/douane.wsdl", ok: null },
  { key: "grpc", name: "Port-Monitoring", proto: "gRPC", url: null, ok: null },
  { key: "workflow", name: "Orchestrator", proto: "Kafka · Redis · PG", url: "/workflow/healthz", ok: null },
]);
const selectedId = ref("");
const selected = computed(() => store.workflows.find((w) => w.id === selectedId.value) || null);

const activeAsset = computed(() => sortedWorkflows.value.find((w) => w.status === "RUNNING")?.assetId
  || store.config.defaultAssetId);
const { telemetry, error: telemetryError, trail, distance, inZone } = useTelemetry(activeAsset);

const running = computed(() => store.workflows.filter((w) => w.status === "RUNNING").length);
const completed = computed(() => store.workflows.filter((w) => w.status === "COMPLETED").length);
const failed = computed(() => store.workflows.filter((w) => w.status === "FAILED").length);

async function probe(item) {
  if (item.key === "grpc") {
    item.ok = telemetry.value ? true : telemetryError.value.includes("No AIS") ? true : telemetryError.value ? false : null;
    return;
  }
  try {
    const response = await fetch(item.url, { method: "GET" });
    item.ok = response.ok;
  } catch {
    item.ok = false;
  }
}

async function refresh() {
  const [vessels, inPort, berths, containers] = await Promise.allSettled([
    rest.vessels(), rest.vesselsInPort(), rest.berths(), rest.containers(),
  ]);
  const len = (r) => (r.status === "fulfilled" && Array.isArray(r.value) ? r.value.length : null);
  counts.value = {
    vessels: len(vessels),
    inPort: len(inPort),
    berths: len(berths),
    freeBerths: berths.status === "fulfilled" && Array.isArray(berths.value)
      ? berths.value.filter((b) => b.status === "available").length : null,
    containers: len(containers),
  };
  try {
    analytics.value = (await graphql(`{ analytics { vesselCount arrivingVessels dockedVessels containerCount } }`)).analytics;
  } catch {
    analytics.value = null;
  }
  health.value.forEach(probe);
}

let timer;
onMounted(() => { refresh(); timer = setInterval(refresh, 10000); });
onBeforeUnmount(() => clearInterval(timer));
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Port operations</div>
      <h1>Operations overview</h1>
      <p class="subtitle">Live vessel approach, arrival workflows and the state of every backend service.</p>
    </div>
    <button class="button" type="button" @click="refresh"><Icon name="refresh" />Refresh</button>
  </div>

  <section class="stats-grid">
    <article class="stat"><div class="stat-label">Arrival workflows</div><div class="stat-value">{{ store.workflows.length }}</div><div class="stat-caption">{{ running }} running · {{ completed }} completed</div></article>
    <article class="stat"><div class="stat-label">Failed workflows</div><div class="stat-value" :class="{ danger: failed }">{{ failed }}</div><div class="stat-caption">need attention</div></article>
    <article class="stat"><div class="stat-label">Registered vessels</div><div class="stat-value">{{ counts.vessels ?? "—" }}</div><div class="stat-caption">{{ counts.inPort ?? "—" }} in port</div></article>
    <article class="stat"><div class="stat-label">Berths</div><div class="stat-value">{{ counts.freeBerths ?? "—" }}<small>/{{ counts.berths ?? "—" }}</small></div><div class="stat-caption">available</div></article>
    <article class="stat"><div class="stat-label">Containers</div><div class="stat-value">{{ counts.containers ?? "—" }}</div><div class="stat-caption">{{ analytics ? analytics.containerCount + " tracked by analytics" : "tracked" }}</div></article>
  </section>

  <section class="grid-2-1">
    <article class="panel">
      <div class="panel-heading">
        <div><h2>Live vessel approach <span class="proto">gRPC</span></h2><p class="muted">Latest AIS fix of {{ activeAsset }} relative to the arrival zone</p></div>
        <StatusBadge :value="!telemetry ? 'Awaiting AIS' : inZone ? 'In arrival zone' : 'Approaching'" />
      </div>
      <PortMap :config="store.config" :telemetry="telemetry" :trail="trail" :label="activeAsset" />
      <div class="map-facts">
        <div><div class="label">Position</div><div class="value mono">{{ telemetry ? telemetry.latitude.toFixed(4) + ", " + telemetry.longitude.toFixed(4) : telemetryError || "—" }}</div></div>
        <div><div class="label">Distance to port</div><div class="value">{{ distance !== null ? distance.toFixed(2) + " km" : "—" }}</div></div>
        <div><div class="label">Speed / heading</div><div class="value">{{ telemetry ? telemetry.speedKnots.toFixed(1) + " kn · " + Math.round(telemetry.heading) + "°" : "—" }}</div></div>
        <div><div class="label">Estimated arrival</div><div class="value">{{ telemetry ? formatDate(telemetry.estimatedETA) : "—" }}</div></div>
      </div>
    </article>

    <div class="stack">
      <article class="panel">
        <div class="panel-heading"><h2>Service health</h2></div>
        <ul class="health-list">
          <li v-for="s in health" :key="s.key">
            <span class="dot" :class="s.ok === null ? 'connecting' : s.ok ? 'live' : 'down'"></span>
            <span class="strong">{{ s.name }}</span>
            <span class="proto">{{ s.proto }}</span>
          </li>
        </ul>
      </article>
      <article class="panel">
        <div class="panel-heading"><h2>Recent activity</h2><RouterLink to="/workflows" class="link">All <Icon name="arrow" /></RouterLink></div>
        <div v-if="!sortedWorkflows.length" class="empty">
          {{ store.loading ? "Loading…" : "No arrivals yet. Start the simulator to send a vessel towards the port." }}
        </div>
        <button v-for="w in sortedWorkflows.slice(0, 5)" :key="w.id" type="button" class="activity" @click="selectedId = w.id">
          <span class="dot" :class="w.status === 'COMPLETED' ? 'live' : w.status === 'FAILED' ? 'down' : 'connecting'"></span>
          <span class="activity-text">
            <span class="strong">{{ w.vesselName || w.assetId }}</span>
            <span class="muted small">{{ w.stage }} · {{ formatTime(w.updatedAt) }}</span>
          </span>
          <StatusBadge :value="w.status" />
        </button>
      </article>
    </div>
  </section>

  <WorkflowDrawer :item="selected" @close="selectedId = ''" />
</template>
