import { reactive, computed } from "vue";
import { workflow as workflowApi } from "./api";

// Shared live state: workflow snapshots (REST load + Server-Sent Events) and port config.
export const store = reactive({
  config: { portLatitude: 51.95, portLongitude: 3.2, zoneRadiusKm: 5, defaultAssetId: "MSC-042" },
  workflows: [],
  loading: true,
  error: "",
  stream: "connecting", // connecting | live | reconnecting
});

let source = null;

function merge(item) {
  const index = store.workflows.findIndex((w) => w.id === item.id);
  if (index === -1) store.workflows.unshift(item);
  else store.workflows.splice(index, 1, item);
}

export async function loadWorkflows() {
  store.loading = true;
  try {
    const list = await workflowApi.list();
    store.workflows = Array.isArray(list) ? list : [];
    store.error = "";
  } catch (error) {
    store.error = `Orchestrator unavailable: ${error.message}`;
  } finally {
    store.loading = false;
  }
}

export async function startLiveState() {
  try {
    store.config = { ...store.config, ...(await workflowApi.config()) };
  } catch {
    /* keep defaults */
  }
  await loadWorkflows();
  if (source) return;
  source = workflowApi.events();
  source.onopen = () => {
    store.stream = "live";
    loadWorkflows(); // catch anything missed while disconnected
  };
  source.onerror = () => { store.stream = "reconnecting"; };
  source.addEventListener("workflow", (event) => {
    try {
      merge(JSON.parse(event.data));
    } catch {
      /* ignore malformed event */
    }
  });
}

export const sortedWorkflows = computed(() =>
  [...store.workflows].sort((a, b) => new Date(b.updatedAt) - new Date(a.updatedAt)),
);
