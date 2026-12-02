<script setup>
import { computed } from "vue";

// Local tangent-plane projection centred on the port (km east / km north).
const props = defineProps({
  config: { type: Object, required: true },
  telemetry: { type: Object, default: null },
  trail: { type: Array, default: () => [] },
  label: { type: String, default: "" },
});

const W = 640;
const H = 300;
const cx = W / 2;
const cy = H / 2;

function toKm(lat, lon) {
  const { portLatitude, portLongitude } = props.config;
  return {
    x: (lon - portLongitude) * 111.32 * Math.cos((portLatitude * Math.PI) / 180),
    y: (lat - portLatitude) * 110.57,
  };
}

const vesselKm = computed(() => (props.telemetry ? toKm(props.telemetry.latitude, props.telemetry.longitude) : null));

// Auto-zoom so the arrival zone and the vessel are both visible.
const kmRange = computed(() => {
  const r = props.config.zoneRadiusKm || 5;
  const d = vesselKm.value ? Math.hypot(vesselKm.value.x, vesselKm.value.y) : 0;
  return Math.min(Math.max(r * 2.2, d * 1.25), 400);
});
const scale = computed(() => (H / 2 - 18) / kmRange.value);

function project(p) {
  return { x: cx + p.x * scale.value, y: cy - p.y * scale.value };
}

const vessel = computed(() => (vesselKm.value ? project(vesselKm.value) : null));
const zoneR = computed(() => (props.config.zoneRadiusKm || 5) * scale.value);
const trailPath = computed(() => {
  const points = props.trail.map((t) => project(toKm(t.latitude, t.longitude)));
  return points.length > 1 ? "M" + points.map((p) => `${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(" L") : "";
});
const heading = computed(() => props.telemetry?.heading ?? 90);
const gridStep = computed(() => {
  const raw = kmRange.value / 3;
  const pow = 10 ** Math.floor(Math.log10(raw));
  return [1, 2, 5, 10].map((m) => m * pow).find((s) => s >= raw) || raw;
});
const rings = computed(() => {
  const list = [];
  for (let km = gridStep.value; km <= kmRange.value * 1.6; km += gridStep.value) list.push(km);
  return list;
});
</script>

<template>
  <svg class="port-map" :viewBox="`0 0 ${W} ${H}`" role="img" aria-label="Live vessel approach map">
    <rect :width="W" :height="H" rx="10" class="map-sea" />
    <circle v-for="km in rings" :key="km" :cx="cx" :cy="cy" :r="km * scale" class="map-ring" />
    <text v-for="km in rings.slice(0, 3)" :key="'t' + km" :x="cx + km * scale + 4" :y="cy - 4" class="map-ring-label">{{ km }} km</text>
    <circle :cx="cx" :cy="cy" :r="zoneR" class="map-zone" />
    <rect :x="cx - 7" :y="cy - 7" width="14" height="14" rx="3" class="map-port" />
    <text :x="cx" :y="cy + 24" text-anchor="middle" class="map-port-label">PORT · zone {{ config.zoneRadiusKm }} km</text>
    <path v-if="trailPath" :d="trailPath" class="map-trail" />
    <g v-if="vessel" :transform="`translate(${vessel.x} ${vessel.y})`">
      <circle r="14" class="map-vessel-halo" />
      <g :transform="`rotate(${heading})`"><path d="M0 -9 L6 7 L0 4 L-6 7 Z" class="map-vessel" /></g>
      <text y="-18" text-anchor="middle" class="map-vessel-label">{{ label }}</text>
    </g>
    <text v-else :x="cx" :y="34" text-anchor="middle" class="map-empty">Waiting for AIS position of {{ label }}…</text>
    <text :x="W - 14" y="22" text-anchor="end" class="map-ring-label">N ↑</text>
  </svg>
</template>
