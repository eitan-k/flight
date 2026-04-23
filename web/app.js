(function () {
  const recenterThresholdMeters = 1000;
  const breadcrumbLimit = 300;

  const map = L.map("map");
  L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
    maxZoom: 19,
    attribution: "&copy; OpenStreetMap contributors",
  }).addTo(map);

  const aircraftIcon = L.divIcon({
    className: "aircraft-icon",
    html: '<svg class="aircraft-glyph" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2l2.4 7h4.6l-5.1 3.7 1.9 8.3-3.8-3.3-3.8 3.3 1.9-8.3L5 9h4.6L12 2z"></path></svg>',
    iconSize: [24, 24],
    iconAnchor: [12, 12],
  });

  const aircraftMarker = L.marker([32.0853, 34.7818], { icon: aircraftIcon }).addTo(map);
  const trail = L.polyline([], { color: "#38bdf8", weight: 2 }).addTo(map);
  const trajectoryPreview = L.polyline([], { color: "#f59e0b", weight: 2, dashArray: "4 6" }).addTo(map);
  const activeTrajectory = L.polyline([], { color: "#10b981", weight: 2 }).addTo(map);
  const activeWaypointMarkers = L.layerGroup().addTo(map);
  const draftWaypointMarkers = L.layerGroup().addTo(map);
  map.setView([32.0853, 34.7818], 12);

  const connStatus = document.getElementById("conn-status");
  const telemetryEl = document.getElementById("telemetry");
  const activeKindEl = document.getElementById("active-kind");
  const activeCommandIdEl = document.getElementById("active-command-id");
  const apiResultEl = document.getElementById("api-result");
  const warningLogEl = document.getElementById("warning-log");

  const gotoLat = document.getElementById("goto-lat");
  const gotoLon = document.getElementById("goto-lon");
  const gotoAlt = document.getElementById("goto-alt");
  const gotoSpeed = document.getElementById("goto-speed");

  const trajLoop = document.getElementById("trajectory-loop");
  const trajAlt = document.getElementById("trajectory-alt");
  const trajSpeed = document.getElementById("trajectory-speed");
  const waypointCount = document.getElementById("waypoint-count");

  const tabs = Array.from(document.querySelectorAll(".tab"));
  const panels = Array.from(document.querySelectorAll(".tab-content"));

  let selectedTab = "goto";
  let lastCenter = null;
  let breadcrumbs = [];
  let draftWaypoints = [];
  let warningLines = [];
  let activeRoute = [];
  let lastRouteCommandId = "";

  tabs.forEach((tab) => {
    tab.addEventListener("click", function () {
      selectedTab = tab.dataset.tab;
      tabs.forEach((t) => t.classList.toggle("active", t === tab));
      panels.forEach((p) => p.classList.toggle("active", p.dataset.panel === selectedTab));
    });
  });

  map.on("click", function (e) {
    const lat = Number(e.latlng.lat.toFixed(6));
    const lon = Number(e.latlng.lng.toFixed(6));

    if (selectedTab === "goto") {
      gotoLat.value = lat;
      gotoLon.value = lon;
      return;
    }
    if (selectedTab === "trajectory") {
      const alt = parseNumber(trajAlt.value, 1200);
      const speed = parseOptionalNumber(trajSpeed.value);
      draftWaypoints.push({ lat: lat, lon: lon, alt: alt, speed: speed });
      redrawDraftWaypoints();
    }
  });

  document.getElementById("clear-waypoints").addEventListener("click", function () {
    draftWaypoints = [];
    redrawDraftWaypoints();
  });

  document.getElementById("send-goto").addEventListener("click", function () {
    const body = {
      lat: parseNumber(gotoLat.value, 0),
      lon: parseNumber(gotoLon.value, 0),
      alt: parseNumber(gotoAlt.value, 1200),
    };
    const speed = parseOptionalNumber(gotoSpeed.value);
    if (speed !== null) {
      body.speed = speed;
    }
    postCommand("/command/goto", body);
  });

  document.getElementById("send-trajectory").addEventListener("click", function () {
    if (draftWaypoints.length === 0) {
      apiResultEl.textContent = "Add at least one waypoint.";
      return;
    }
    const waypoints = draftWaypoints.map(function (wp) {
      const item = { lat: wp.lat, lon: wp.lon, alt: wp.alt };
      if (wp.speed !== null && wp.speed !== undefined) {
        item.speed = wp.speed;
      }
      return item;
    });
    const body = {
      waypoints: waypoints,
      loop: Math.trunc(parseNumber(trajLoop.value, 0)),
    };
    postCommand("/command/trajectory", body);
  });

  document.getElementById("send-stop").addEventListener("click", function () {
    postCommand("/command/stop", {});
  });

  document.getElementById("send-hold").addEventListener("click", function () {
    postCommand("/command/hold", {});
  });

  function redrawDraftWaypoints() {
    draftWaypointMarkers.clearLayers();
    const points = [];
    draftWaypoints.forEach(function (wp, idx) {
      points.push([wp.lat, wp.lon]);
      L.marker([wp.lat, wp.lon]).bindTooltip(String(idx + 1), { permanent: true, direction: "top" }).addTo(draftWaypointMarkers);
    });
    trajectoryPreview.setLatLngs(points);
    waypointCount.textContent = draftWaypoints.length + " points";
  }

  function updateFromSnapshot(s) {
    const latLng = [s.lat, s.lon];
    aircraftMarker.setLatLng(latLng);
    const visualHeadingDeg = s.ground_speed > 0.01 ? s.course_deg : s.heading_deg;
    setAircraftHeading(visualHeadingDeg);

    breadcrumbs.push(latLng);
    if (breadcrumbs.length > breadcrumbLimit) {
      breadcrumbs = breadcrumbs.slice(breadcrumbs.length - breadcrumbLimit);
    }
    trail.setLatLngs(breadcrumbs);

    const active = s.active_command || {};
    activeKindEl.textContent = active.kind || "idle";
    activeCommandIdEl.textContent = active.command_id || "-";
    const activeCommandId = active.command_id || "";
    if (!activeCommandId && lastRouteCommandId !== "") {
      activeRoute = [];
      lastRouteCommandId = "";
      redrawActiveRoute();
    } else if (activeCommandId && activeCommandId !== lastRouteCommandId) {
      refreshActiveRoute(activeCommandId);
    }

    telemetryEl.textContent =
      "Lat " + s.lat.toFixed(6) +
      " | Lon " + s.lon.toFixed(6) +
      " | Alt " + s.alt.toFixed(1) +
      "m | GS " + s.ground_speed.toFixed(2) +
      "m/s | Hdg " + s.heading_deg.toFixed(1) +
      "\u00b0 | Crs " + s.course_deg.toFixed(1) + "\u00b0";

    maybeRecenter(latLng);
  }

  function redrawActiveRoute() {
    activeTrajectory.setLatLngs(activeRoute.map(function (wp) {
      return [wp.lat, wp.lon];
    }));
    activeWaypointMarkers.clearLayers();
    activeRoute.forEach(function (wp, idx) {
      const marker = L.circleMarker([wp.lat, wp.lon], {
        radius: 5,
        color: "#10b981",
        weight: 2,
        fillOpacity: 0.6,
      });
      marker.bindTooltip(String(idx), { permanent: true, direction: "right" });
      marker.addTo(activeWaypointMarkers);
    });
  }

  function refreshActiveRoute(expectedCommandId) {
    fetch("/state")
      .then(function (res) {
        return res.json();
      })
      .then(function (state) {
        const active = state.active_command || {};
        const cmdID = active.command_id || "";
        if (expectedCommandId && cmdID !== expectedCommandId) {
          return;
        }
        const activeWps = Array.isArray(active.waypoints) ? active.waypoints : [];
        activeRoute = activeWps.map(function (wp) {
          return { lat: wp.lat, lon: wp.lon };
        });
        lastRouteCommandId = cmdID;
        redrawActiveRoute();
      })
      .catch(function () {
        // Route refresh is best-effort; live telemetry still updates via SSE.
      });
  }

  function maybeRecenter(latLng) {
    if (!lastCenter) {
      map.panTo(latLng);
      lastCenter = latLng;
      return;
    }
    const dist = metersBetween(lastCenter, latLng);
    if (dist > recenterThresholdMeters) {
      map.panTo(latLng, { animate: true, duration: 0.5 });
      lastCenter = latLng;
    }
  }

  function setAircraftHeading(headingDeg) {
    const el = aircraftMarker.getElement();
    if (!el) {
      return;
    }
    const glyph = el.querySelector(".aircraft-glyph");
    if (!glyph) {
      return;
    }
    glyph.style.transform = "rotate(" + headingDeg.toFixed(1) + "deg)";
  }

  function postCommand(path, body) {
    fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    })
      .then(function (res) {
        return res.json().then(function (payload) {
          return { status: res.status, payload: payload };
        });
      })
      .then(function (result) {
        apiResultEl.textContent = JSON.stringify(result, null, 2);
        if (result.status === 202) {
          if (path === "/command/trajectory") {
            draftWaypoints = [];
            redrawDraftWaypoints();
          }
          refreshActiveRoute();
        }
      })
      .catch(function (err) {
        apiResultEl.textContent = "request failed: " + err.message;
      });
  }

  function connectStream() {
    const source = new EventSource("/stream");
    source.addEventListener("open", function () {
      connStatus.textContent = "connected";
      refreshActiveRoute();
    });
    source.addEventListener("error", function () {
      connStatus.textContent = "reconnecting";
    });
    source.addEventListener("state", function (ev) {
      const snapshot = JSON.parse(ev.data);
      updateFromSnapshot(snapshot);
    });
    source.addEventListener("warning", function (ev) {
      const warning = JSON.parse(ev.data);
      warningLines.push(new Date().toISOString() + " " + warning.code + ": " + warning.message);
      if (warningLines.length > 15) {
        warningLines = warningLines.slice(warningLines.length - 15);
      }
      warningLogEl.textContent = warningLines.join("\n");
    });
  }

  function parseNumber(raw, fallback) {
    const v = Number(raw);
    if (Number.isFinite(v)) {
      return v;
    }
    return fallback;
  }

  function parseOptionalNumber(raw) {
    if (raw === "" || raw === null || raw === undefined) {
      return null;
    }
    const v = Number(raw);
    if (!Number.isFinite(v)) {
      return null;
    }
    return v;
  }

  function metersBetween(a, b) {
    const lat1 = (a[0] * Math.PI) / 180;
    const lat2 = (b[0] * Math.PI) / 180;
    const dLat = lat2 - lat1;
    const dLon = ((b[1] - a[1]) * Math.PI) / 180;
    const meanLat = (lat1 + lat2) / 2;
    const north = dLat * 6371000;
    const east = dLon * Math.cos(meanLat) * 6371000;
    return Math.hypot(north, east);
  }

  connectStream();
})();
