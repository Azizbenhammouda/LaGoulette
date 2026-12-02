import { ref, computed, onMounted, onBeforeUnmount, watch } from "vue";
import { workflow as workflowApi, distanceKm } from "../api";
import { store } from "../store";

// Polls the orchestrator, which reads the latest AIS fix from Port-Monitoring over gRPC.
export function useTelemetry(assetIdRef, intervalMs = 2000) {
  const telemetry = ref(null);
  const error = ref("");
  const trail = ref([]);
  let timer = null;

  async function tick() {
    const id = assetIdRef.value;
    if (!id) return;
    try {
      const t = await workflowApi.telemetry(id);
      telemetry.value = t;
      error.value = "";
      const last = trail.value[trail.value.length - 1];
      if (!last || last.latitude !== t.latitude || last.longitude !== t.longitude) {
        trail.value = [...trail.value.slice(-59), { latitude: t.latitude, longitude: t.longitude }];
      }
    } catch (e) {
      telemetry.value = null;
      error.value = e.message.includes("404") ? "No AIS position received yet" : e.message;
    }
  }

  watch(assetIdRef, () => { trail.value = []; telemetry.value = null; tick(); });
  onMounted(() => { tick(); timer = setInterval(tick, intervalMs); });
  onBeforeUnmount(() => clearInterval(timer));

  const distance = computed(() =>
    telemetry.value
      ? distanceKm(telemetry.value.latitude, telemetry.value.longitude, store.config.portLatitude, store.config.portLongitude)
      : null,
  );
  const inZone = computed(() => distance.value !== null && distance.value <= store.config.zoneRadiusKm);

  return { telemetry, error, trail, distance, inZone };
}
