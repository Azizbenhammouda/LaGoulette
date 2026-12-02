import { createRouter, createWebHistory } from "vue-router";
import Overview from "./views/Overview.vue";

export const navigation = [
  { path: "/", name: "overview", label: "Overview", protocol: "", component: Overview },
  { path: "/workflows", name: "workflows", label: "Arrival workflows", protocol: "Kafka · gRPC", component: () => import("./views/Workflows.vue") },
  { path: "/vessels", name: "vessels", label: "Vessels", protocol: "REST", component: () => import("./views/Vessels.vue") },
  { path: "/berths", name: "berths", label: "Berths", protocol: "REST", component: () => import("./views/Berths.vue") },
  { path: "/containers", name: "containers", label: "Containers", protocol: "REST", component: () => import("./views/Containers.vue") },
  { path: "/trucks", name: "trucks", label: "Truck appointments", protocol: "REST", component: () => import("./views/Trucks.vue") },
  { path: "/customs", name: "customs", label: "Customs (Douane)", protocol: "SOAP", component: () => import("./views/Customs.vue") },
  { path: "/analytics", name: "analytics", label: "Analytics", protocol: "GraphQL", component: () => import("./views/Analytics.vue") },
];

export default createRouter({
  history: createWebHistory(),
  routes: [
    ...navigation.map(({ path, name, component }) => ({ path, name, component })),
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});
