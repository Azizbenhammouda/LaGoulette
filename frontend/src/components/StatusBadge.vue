<script setup>
import { computed } from "vue";

const props = defineProps({ value: { type: [String, Boolean], default: "" } });

const tone = computed(() => {
  const v = String(props.value).toUpperCase();
  if (["COMPLETED", "CLEARED", "VERIFIED", "AVAILABLE", "TRUE", "COLLECTED", "IN PORT", "DOCKED", "LIVE"].includes(v)) return "success";
  if (["FAILED", "REJECTED", "CANCELLED", "HIGH", "CRITICAL", "UNAVAILABLE"].includes(v)) return "danger";
  if (["RUNNING", "OCCUPIED", "SUBMITTED", "PENDING", "EXPECTED", "SCHEDULED", "ARRIVING", "WARNING", "MEDIUM", "ACTIVE"].includes(v)) return "warning";
  if (["UNLOADED", "STORED", "ARRIVED", "INFO", "LOW"].includes(v)) return "info";
  return "neutral";
});
</script>

<template>
  <span class="badge" :class="tone">{{ value === true ? "yes" : value === false ? "no" : value || "—" }}</span>
</template>
