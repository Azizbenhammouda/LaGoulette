<script setup>
import { ref, watch } from "vue";
import { workflow as workflowApi, formatDate } from "../api";
import StatusBadge from "./StatusBadge.vue";
import Icon from "./Icon.vue";

const props = defineProps({ item: { type: Object, default: null } });
const emit = defineEmits(["close"]);

const graph = ref(null);
const graphError = ref("");
const graphLoading = ref(false);

watch(
  () => [props.item?.id, props.item?.vesselId],
  async ([, vesselId]) => {
    graph.value = null;
    graphError.value = "";
    if (!vesselId) return;
    graphLoading.value = true;
    try {
      graph.value = await workflowApi.graphVessel(vesselId);
    } catch (error) {
      graphError.value = error.message;
    } finally {
      graphLoading.value = false;
    }
  },
  { immediate: true },
);
</script>

<template>
  <Transition name="fade">
    <div v-if="item" class="drawer-backdrop" @click.self="emit('close')" @keydown.esc="emit('close')">
      <aside class="drawer" role="dialog" aria-modal="true">
        <header class="drawer-header">
          <div>
            <div class="eyebrow">Arrival workflow</div>
            <h2>{{ item.vesselName || item.assetId }}</h2>
            <div class="muted">{{ item.imo ? "IMO " + item.imo + " · " : "" }}AIS {{ item.assetId }}</div>
          </div>
          <button class="icon-button" type="button" aria-label="Close" @click="emit('close')"><Icon name="close" /></button>
        </header>
        <div class="drawer-body">
          <StatusBadge :value="item.status" />
          <div class="detail-grid">
            <div class="detail"><div class="label">Current stage</div><div class="value">{{ item.stage || "—" }}</div></div>
            <div class="detail"><div class="label">ETA</div><div class="value">{{ formatDate(item.eta) }}</div></div>
            <div class="detail"><div class="label">Customs</div><div class="value">{{ item.clearanceStatus || item.customsStatus || "Pending" }}</div></div>
            <div class="detail"><div class="label">Berth / terminal</div><div class="value">{{ item.berthName ? item.berthName + " / " + (item.terminal || "—") : "Pending" }}</div></div>
            <div class="detail"><div class="label">Speed</div><div class="value">{{ Number(item.speedKnots || 0).toFixed(1) }} kn</div></div>
            <div class="detail"><div class="label">Containers</div><div class="value">{{ item.containerCount || 0 }}</div></div>
          </div>

          <div v-if="item.error" class="banner error">{{ item.error }}</div>

          <template v-if="item.containers?.length">
            <h3 class="section-title">Containers</h3>
            <div v-for="c in item.containers" :key="c.containerNumber" class="list-row">
              <div><div class="strong mono">{{ c.containerNumber }}</div><div class="muted small">{{ c.cargoType }} · customs {{ c.customsStatus || "pending" }}</div></div>
              <StatusBadge :value="c.status" />
            </div>
          </template>

          <h3 class="section-title">Timeline</h3>
          <ol v-if="item.events?.length" class="timeline">
            <li v-for="(event, i) in [...item.events].reverse()" :key="event.at + event.stage + i" :class="event.status">
              <div class="strong">{{ event.stage }} <span class="muted">· {{ event.status }}</span></div>
              <div class="muted small">{{ formatDate(event.at) }}</div>
              <div class="small">{{ event.message }}</div>
            </li>
          </ol>
          <div v-else class="empty">Events appear as processing advances.</div>

          <template v-if="item.vesselId">
            <h3 class="section-title">Consolidated profile <span class="proto">GraphQL</span></h3>
            <div class="graph-card">
              <div v-if="graphLoading" class="muted">Loading…</div>
              <div v-else-if="graphError" class="banner error">{{ graphError }}</div>
              <div v-else-if="graph">
                <strong>{{ graph.name }}</strong> · {{ graph.customsClearance }} · {{ graph.containerCount }} containers ·
                berth {{ graph.berth ? graph.berth.name : "pending" }}
              </div>
            </div>
          </template>
        </div>
      </aside>
    </div>
  </Transition>
</template>
