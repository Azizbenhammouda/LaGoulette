<script setup>
import { reactive, ref } from "vue";
import { soap, formatDate } from "../api";
import StatusBadge from "../components/StatusBadge.vue";
import Icon from "../components/Icon.vue";

const lookupIMO = ref("1234567");
const history = ref(null);
const historyError = ref("");
const last = ref(null);
const lastError = ref("");
const showRaw = ref(false);

const vesselForm = reactive({ imo: "", name: "", flag: "", vesselType: "Container Ship" });
const declarationForm = reactive({ declarationNumber: "", vesselIMO: "", cargoDescription: "General cargo", documentReference: "" });
const stepForm = reactive({ declarationNumber: "" });

async function lookup() {
  historyError.value = "";
  try {
    history.value = await soap("GetVesselHistory", { imo: lookupIMO.value });
    if (history.value.found !== "true") historyError.value = history.value.message;
  } catch (error) {
    history.value = null;
    historyError.value = error.message;
  }
}

async function call(operation, fields) {
  lastError.value = "";
  try {
    last.value = { operation, ...(await soap(operation, fields)) };
    if (fields.vesselIMO || fields.imo) {
      lookupIMO.value = fields.vesselIMO || fields.imo;
      await lookup();
    }
  } catch (error) {
    last.value = null;
    lastError.value = error.message;
  }
}

function useDeclaration(d) {
  stepForm.declarationNumber = d.declarationNumber;
}
</script>

<template>
  <div class="page-heading">
    <div>
      <div class="eyebrow">Douane · SOAP 1.1 · Spring-WS</div>
      <h1>Customs clearance</h1>
      <p class="subtitle">XML envelopes are sent to <code>/soap/ws</code> on the gateway and validated against <code>douane.xsd</code>. WSDL: <a class="link" href="/soap/ws/douane.wsdl" target="_blank" rel="noopener">/soap/ws/douane.wsdl</a></p>
    </div>
  </div>

  <section class="grid-2">
    <article class="panel">
      <div class="panel-heading"><h2>Vessel customs history</h2><span class="proto">GetVesselHistory</span></div>
      <form class="form-inline" @submit.prevent="lookup">
        <label>IMO<input v-model.trim="lookupIMO" required pattern="\d{7}"></label>
        <button class="button primary" type="submit"><Icon name="search" />Look up</button>
      </form>
      <p v-if="historyError" class="error-text">{{ historyError }}</p>
      <template v-if="history?.vessel">
        <div class="detail-grid">
          <div class="detail"><div class="label">Vessel</div><div class="value">{{ history.vessel.name }}</div></div>
          <div class="detail"><div class="label">Flag / type</div><div class="value">{{ history.vessel.flag }} · {{ history.vessel.vesselType }}</div></div>
        </div>
        <h3 class="section-title">Declarations</h3>
        <div v-if="!history.declarations.length" class="empty">No declarations.</div>
        <button v-for="d in history.declarations" :key="d.declarationNumber" type="button" class="list-row clickable" @click="useDeclaration(d)">
          <div>
            <div class="strong mono">{{ d.declarationNumber }}</div>
            <div class="muted small">{{ d.cargoDescription }} · doc {{ d.documentReference }} · {{ formatDate(d.submittedAt) }}</div>
          </div>
          <span class="badges"><StatusBadge :value="d.customsStatus" /><StatusBadge :value="d.clearanceStatus" /></span>
        </button>
      </template>
    </article>

    <article class="panel">
      <div class="panel-heading"><h2>Clearance steps</h2></div>
      <h3 class="section-title">1 · Register vessel <span class="proto">RegisterVessel</span></h3>
      <form class="form-inline" @submit.prevent="call('RegisterVessel', vesselForm)">
        <label>IMO<input v-model.trim="vesselForm.imo" required pattern="\d{7}"></label>
        <label>Name<input v-model.trim="vesselForm.name" required></label>
        <label>Flag<input v-model.trim="vesselForm.flag" required></label>
        <label>Type<input v-model.trim="vesselForm.vesselType" required></label>
        <button class="button" type="submit">Send</button>
      </form>
      <h3 class="section-title">2 · Submit declaration <span class="proto">SubmitCustomsDeclaration</span></h3>
      <form class="form-inline" @submit.prevent="call('SubmitCustomsDeclaration', declarationForm)">
        <label>Declaration no.<input v-model.trim="declarationForm.declarationNumber" required placeholder="DEC-0001"></label>
        <label>Vessel IMO<input v-model.trim="declarationForm.vesselIMO" required pattern="\d{7}"></label>
        <label>Cargo<input v-model.trim="declarationForm.cargoDescription" required></label>
        <label>Document ref.<input v-model.trim="declarationForm.documentReference" required></label>
        <button class="button" type="submit">Send</button>
      </form>
      <h3 class="section-title">3 · Verify, then 4 · clear cargo</h3>
      <form class="form-inline" @submit.prevent>
        <label>Declaration no.<input v-model.trim="stepForm.declarationNumber" required></label>
        <button class="button" type="button" :disabled="!stepForm.declarationNumber" @click="call('VerifyCustomsDeclaration', stepForm)">Verify</button>
        <button class="button primary" type="button" :disabled="!stepForm.declarationNumber" @click="call('ValidateCargoClearance', stepForm)">Validate clearance</button>
      </form>

      <div v-if="lastError" class="banner error">{{ lastError }}</div>
      <div v-if="last" class="soap-result">
        <div class="list-row">
          <div><div class="strong">{{ last.operation }}Response</div><div class="muted small">{{ last.code ? last.code + " · " : "" }}{{ last.message }}</div></div>
          <button class="button small" type="button" @click="showRaw = !showRaw">{{ showRaw ? "Hide" : "Show" }} XML</button>
        </div>
        <pre v-if="showRaw" class="code">{{ last.raw }}</pre>
      </div>
    </article>
  </section>
</template>
