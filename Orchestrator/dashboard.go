package main

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Smart Port | Vessel Arrival</title>
  <style>
    :root { color-scheme: light; font-family: Segoe UI, Arial, sans-serif; color: #14243a; background: #f3f6fa; }
    body { margin: 0; }
    header { background: #12355b; color: white; padding: 22px max(24px, calc((100% - 1120px) / 2)); }
    header h1 { margin: 0; font-size: 24px; }
    header p { margin: 7px 0 0; color: #d7e5f5; }
    main { max-width: 1120px; margin: 24px auto; padding: 0 20px; }
    .hint, .empty, .card { background: white; border: 1px solid #dce4ee; border-radius: 12px; }
    .hint { padding: 14px 18px; margin-bottom: 18px; color: #42566f; }
    .empty { padding: 36px 20px; text-align: center; color: #64748b; }
    .card { padding: 20px; margin-bottom: 16px; box-shadow: 0 3px 12px #14243a0a; }
    .heading { display: flex; justify-content: space-between; gap: 12px; align-items: flex-start; }
    h2 { margin: 0 0 5px; font-size: 20px; }
    .muted { color: #64748b; font-size: 14px; }
    .badge { border-radius: 999px; padding: 5px 10px; font-weight: 650; font-size: 12px; white-space: nowrap; background: #e8eef6; }
    .badge.COMPLETED { color: #116149; background: #d9f4e8; }
    .badge.FAILED { color: #9c2525; background: #fde4e4; }
    .badge.RUNNING { color: #85520b; background: #fff0cb; }
    .facts { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 12px; margin: 18px 0; }
    .fact { background: #f7f9fc; border-radius: 8px; padding: 11px 13px; }
    .fact strong { display: block; font-size: 12px; text-transform: uppercase; color: #65768d; margin-bottom: 5px; }
    .fact span { font-size: 15px; }
    h3 { font-size: 15px; margin: 20px 0 9px; }
    ul { padding-left: 20px; margin: 8px 0; }
    li { margin: 5px 0; }
    .event { border-left: 3px solid #cbd6e3; padding: 3px 0 7px 12px; margin: 8px 0; }
    .event strong { display: block; font-size: 14px; }
    .event span { color: #64748b; font-size: 13px; }
    .failure { color: #9c2525; background: #fff0f0; border-radius: 8px; padding: 10px; }
    .graphql { font-size: 14px; color: #25528a; }
    .map { display: block; width: 100%; height: auto; margin: 14px 0; border-radius: 10px; }
    @media (max-width: 600px) { header { padding: 18px 20px; } .heading { flex-direction: column; } }
  </style>
</head>
<body>
  <header>
    <h1>Smart Port Operations</h1>
    <p>Vessel arrival, customs clearance, berth allocation and cargo handling</p>
  </header>
  <main>
    <div class="hint">Live AIS workflow · Port geofence events start the process automatically · Updates arrive over Server-Sent Events</div>
    <section class="card">
      <div class="heading">
        <div><h2>Vessel approach</h2><div class="muted">Live AIS position · port arrival zone {{zone_radius_km}} km</div></div>
        <span id="ais-status" class="badge RUNNING">Waiting for AIS</span>
      </div>
      <svg class="map" viewBox="0 0 760 250" role="img" aria-label="Schematic live vessel approach map">
        <rect x="0" y="0" width="760" height="250" rx="10" fill="#e8f4fb"/>
        <path d="M555 0 H760 V250 H555 Q580 215 560 185 Q540 150 570 120 Q600 90 560 55 Z" fill="#d8e9d1"/>
        <path d="M555 0 Q580 35 560 55 Q600 90 570 120 Q540 150 560 185 Q580 215 555 250" fill="none" stroke="#90b5a0" stroke-width="3"/>
        <path d="M105 125 C250 75 390 175 650 125" fill="none" stroke="#6b9db4" stroke-width="3" stroke-dasharray="9 8"/>
        <circle cx="650" cy="125" r="100" fill="#36a87522" stroke="#16845b" stroke-width="2" stroke-dasharray="6 5"/>
        <rect x="648" y="76" width="44" height="25" rx="3" fill="#35516a"/>
        <rect x="700" y="87" width="30" height="18" rx="3" fill="#55738d"/>
        <text x="654" y="65" font-size="13" fill="#17344d">PORT TERMINAL</text>
        <text x="594" y="192" font-size="12" fill="#16845b">ARRIVAL ZONE</text>
        <g id="vessel-marker" transform="translate(110 125)">
          <path d="M-17 0 H17 L10 10 H-10 Z" fill="#e56a2f" stroke="#9e3d19" stroke-width="2"/>
          <rect x="-7" y="-8" width="14" height="8" rx="2" fill="#fff" stroke="#9e3d19" stroke-width="1.5"/>
          <circle cx="0" cy="0" r="25" fill="none" stroke="#e56a2f" stroke-opacity=".35" stroke-width="2"/>
        </g>
        <text id="vessel-map-label" x="85" y="165" font-size="13" font-weight="600" fill="#17344d">{{demo_asset_id}}</text>
      </svg>
      <div class="facts">
        <div class="fact"><strong>Latitude / longitude</strong><span id="ais-coordinates">Waiting for telemetry</span></div>
        <div class="fact"><strong>Speed / activity</strong><span id="ais-motion">—</span></div>
        <div class="fact"><strong>Estimated arrival</strong><span id="ais-eta">—</span></div>
      </div>
    </section>
    <div id="workflows"><div class="empty">Waiting for a vessel to enter the port arrival zone…</div></div>
  </main>
  <script>
    const prefix = location.pathname.startsWith("/workflow") ? "/workflow" : "";
    const root = document.getElementById("workflows");
    const seen = new Map();
    const portLatitude = Number("{{port_lat}}");
    const portLongitude = Number("{{port_lon}}");
    const zoneRadiusKm = Number("{{zone_radius_km}}");
    let activeAssetId = "{{demo_asset_id}}";
    let telemetryPolling = false;
    const formatDate = value => value ? new Date(value).toLocaleString() : "—";
    function element(tag, text, className) {
      const node = document.createElement(tag);
      if (text !== undefined) node.textContent = text;
      if (className) node.className = className;
      return node;
    }
    function fact(label, value) {
      const box = element("div", undefined, "fact");
      box.append(element("strong", label), element("span", value || "—"));
      return box;
    }
    function render(workflow) {
      seen.set(workflow.id, workflow);
      if (workflow.assetId) {
        activeAssetId = workflow.assetId;
        document.getElementById("vessel-map-label").textContent = activeAssetId;
      }
      const entries = Array.from(seen.values()).sort((a, b) => new Date(b.updatedAt) - new Date(a.updatedAt));
      root.replaceChildren();
      for (const item of entries) root.append(makeCard(item));
    }
    function makeCard(workflow) {
      const card = element("article", undefined, "card");
      const heading = element("div", undefined, "heading");
      const title = element("div");
      title.append(element("h2", workflow.vesselName || workflow.assetId));
      title.append(element("div", (workflow.imo || "IMO pending") + " · AIS " + workflow.assetId, "muted"));
      heading.append(title, element("span", workflow.status, "badge " + workflow.status));
      card.append(heading);

      const facts = element("div", undefined, "facts");
      facts.append(
        fact("Current stage", workflow.stage),
        fact("Estimated arrival", formatDate(workflow.eta)),
        fact("Speed", Number(workflow.speedKnots || 0).toFixed(1) + " knots"),
        fact("Berth / terminal", workflow.berthName ? workflow.berthName + " / " + workflow.terminal : "Pending"),
        fact("Customs", workflow.clearanceStatus || workflow.customsStatus),
        fact("Containers", String(workflow.containerCount || 0))
      );
      card.append(facts);

      if (workflow.error) card.append(element("div", workflow.error, "failure"));
      if (workflow.containers && workflow.containers.length) {
        card.append(element("h3", "Container handling"));
        const list = element("ul");
        for (const container of workflow.containers) {
          list.append(element("li", container.containerNumber + " · " + container.cargoType + " · " + container.status + " · customs " + container.customsStatus));
        }
        card.append(list);
      }

      card.append(element("h3", "Workflow timeline"));
      for (const event of workflow.events || []) {
        const row = element("div", undefined, "event");
        row.append(element("strong", event.stage + " · " + event.status));
        row.append(element("span", formatDate(event.at) + " — " + event.message));
        card.append(row);
      }

      if (workflow.vesselId) {
        const graph = element("div", "Loading consolidated GraphQL vessel profile…", "graphql");
        card.append(element("h3", "GraphQL consolidated view"), graph);
        fetch(prefix + "/api/graphql/vessels/" + encodeURIComponent(workflow.vesselId))
          .then(response => {
            if (!response.ok) throw new Error("GraphQL query returned HTTP " + response.status);
            return response.json();
          })
          .then(vessel => {
            graph.textContent = vessel.name + " · " + vessel.customsClearance + " · " + vessel.containerCount + " containers · berth " + (vessel.berth ? vessel.berth.name : "pending");
          })
          .catch(error => { graph.textContent = error.message; });
      }
      return card;
    }
    function distanceKm(lat1, lon1, lat2, lon2) {
      const radians = value => value * Math.PI / 180;
      const dLat = radians(lat2 - lat1);
      const dLon = radians(lon2 - lon1);
      const a = Math.sin(dLat / 2) ** 2 + Math.cos(radians(lat1)) * Math.cos(radians(lat2)) * Math.sin(dLon / 2) ** 2;
      return 6371 * 2 * Math.asin(Math.sqrt(a));
    }
    async function updatePosition() {
      if (!activeAssetId || telemetryPolling) return;
      telemetryPolling = true;
      try {
        const response = await fetch(prefix + "/api/vessels/" + encodeURIComponent(activeAssetId) + "/telemetry");
        if (response.status === 404) return;
        if (!response.ok) throw new Error("AIS telemetry returned HTTP " + response.status);
        const data = await response.json();
        const distance = distanceKm(data.latitude, data.longitude, portLatitude, portLongitude);
        const x = Math.max(100, Math.min(650, 650 - Math.min(distance, 20) * 20));
        const y = Math.max(65, Math.min(185, 125 + (data.longitude - portLongitude) * 600));
        document.getElementById("vessel-marker").setAttribute("transform", "translate(" + x + " " + y + ")");
        document.getElementById("vessel-map-label").setAttribute("x", x - 25);
        document.getElementById("vessel-map-label").setAttribute("y", y + 40);
        document.getElementById("ais-coordinates").textContent = Number(data.latitude).toFixed(5) + ", " + Number(data.longitude).toFixed(5);
        document.getElementById("ais-motion").textContent = Number(data.speedKnots).toFixed(1) + " knots · " + (data.activity || "underway");
        document.getElementById("ais-eta").textContent = formatDate(data.estimatedETA);
        const status = document.getElementById("ais-status");
        status.textContent = distance <= zoneRadiusKm ? "Arrival zone entered" : "Vessel approaching";
        status.className = "badge " + (distance <= zoneRadiusKm ? "COMPLETED" : "RUNNING");
      } catch (error) {
        document.getElementById("ais-status").textContent = error.message;
      } finally {
        telemetryPolling = false;
      }
    }
    fetch(prefix + "/api/workflows")
      .then(response => response.json())
      .then(items => items.forEach(render))
      .catch(error => { root.replaceChildren(element("div", error.message, "failure")); });
    updatePosition();
    setInterval(updatePosition, 1000);
    const events = new EventSource(prefix + "/api/events");
    events.addEventListener("workflow", event => render(JSON.parse(event.data)));
  </script>
</body>
</html>`
