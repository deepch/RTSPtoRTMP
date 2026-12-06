// Status page: renders GET /api/streams and refreshes it every 2 s.
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

  const fmtBytes = (n) => {
    if (!n) return "0 B";
    const u = ["B", "KB", "MB", "GB", "TB"];
    const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1000)));
    return (n / 1000 ** i).toFixed(i ? 1 : 0) + " " + u[i];
  };
  const fmtRate = (bps) => {
    if (!bps) return "—";
    if (bps >= 1e6) return (bps / 1e6).toFixed(1) + " Mbit/s";
    return Math.round(bps / 1e3) + " kbit/s";
  };
  const fmtDuration = (s) => {
    s = Math.max(0, Math.floor(s));
    const d = Math.floor(s / 86400), h = Math.floor(s / 3600) % 24, m = Math.floor(s / 60) % 60;
    if (d) return `${d}d ${h}h`;
    if (h) return `${h}h ${m}m`;
    if (m) return `${m}m ${s % 60}s`;
    return `${s}s`;
  };
  const ago = (iso) => (Date.now() - Date.parse(iso)) / 1000;

  // Known services get a name; anything else shows its host.
  const service = (url) => {
    let host = "";
    try { host = new URL(url).hostname; } catch { return "RTMP"; }
    const known = [
      [/youtube\.com$/, "YouTube"], [/twitch\.tv$|contribute\.live-video\.net$/, "Twitch"],
      [/facebook\.com$|fbcdn\.net$/, "Facebook"], [/kick\.com$|live-video\.net$/, "Kick"],
      [/vk\.com$|vkuser\.net$/, "VK"], [/restream\.io$/, "Restream"],
    ];
    for (const [re, name] of known) if (re.test(host)) return name;
    return host;
  };

  const STATE = {
    live: { dot: "bg-emerald-500", ring: "ring-emerald-500/25", text: "text-emerald-700", label: "Live" },
    connecting: { dot: "bg-amber-400", ring: "ring-amber-400/30", text: "text-amber-700", label: "Connecting" },
    error: { dot: "bg-red-500", ring: "ring-red-500/25", text: "text-red-700", label: "Retrying" },
  };

  const chip = (text, cls = "bg-slate-100 text-slate-600") =>
    `<span class="inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ${cls}">${esc(text)}</span>`;

  const stat = (label, value, hint = "") => `
    <div class="rounded-xl bg-white px-4 py-3 shadow-sm ring-1 ring-slate-200">
      <p class="text-xs font-medium text-slate-500">${esc(label)}</p>
      <p class="mt-1 text-xl font-semibold tabular-nums tracking-tight">${esc(value)}${hint ? `<span class="ml-1 text-sm font-normal text-slate-400">${esc(hint)}</span>` : ""}</p>
    </div>`;

  function target(t) {
    const st = STATE[t.state] || STATE.connecting;
    const live = t.state === "live";
    const since = live ? `for ${fmtDuration(t.uptime)}` : t.since ? `${fmtDuration(ago(t.since))}` : "";
    const sent = [t.video, t.audio].filter(Boolean);
    return `
      <li class="grid gap-3 px-4 py-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center sm:px-5">
        <div class="flex min-w-0 items-start gap-3">
          <span class="relative mt-1.5 flex size-2.5 shrink-0">
            ${live ? `<span class="absolute inset-0 animate-ping rounded-full ${st.dot} opacity-60 motion-reduce:animate-none"></span>` : ""}
            <span class="relative size-2.5 rounded-full ${st.dot} ring-4 ${st.ring}"></span>
          </span>
          <div class="min-w-0">
            <p class="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span class="font-medium">${esc(service(t.url))}</span>
              <span class="text-sm font-medium ${st.text}">${st.label}${since ? `<span class="font-normal text-slate-400"> · ${esc(since)}</span>` : ""}</span>
            </p>
            <p class="mt-0.5 truncate font-mono text-xs text-slate-500" title="${esc(t.url)}">${esc(t.url)}</p>
            ${t.error && !live ? `<p class="mt-2 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700 ring-1 ring-red-100">${esc(t.error)}</p>` : ""}
            ${sent.length ? `<p class="mt-2 flex flex-wrap gap-1.5">${sent.map((s) => chip(s)).join("")}</p>` : ""}
          </div>
        </div>
        <dl class="grid grid-cols-3 gap-4 pl-[22px] text-right text-sm tabular-nums sm:w-80 sm:pl-0">
          <div><dt class="text-xs text-slate-400">Bitrate</dt><dd class="font-medium">${fmtRate(live ? t.bitrate : 0)}</dd></div>
          <div><dt class="text-xs text-slate-400">Sent</dt><dd class="font-medium">${fmtBytes(t.bytes)}</dd></div>
          <div><dt class="text-xs text-slate-400">Connects</dt><dd class="font-medium">${t.sessions}</dd></div>
        </dl>
      </li>`;
  }

  function stream(s) {
    const up = s.camera === "connected";
    return `
      <article class="overflow-hidden rounded-2xl bg-white shadow-sm ring-1 ring-slate-200">
        <header class="flex flex-col gap-2 border-b border-slate-100 px-4 py-4 sm:flex-row sm:items-center sm:gap-4 sm:px-5">
          <div class="min-w-0 flex-1">
            <h2 class="truncate text-base font-semibold tracking-tight">${esc(s.name)}</h2>
            <p class="mt-0.5 truncate font-mono text-xs text-slate-500" title="${esc(s.source)}">${esc(s.source)}</p>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            ${up ? s.tracks.map((t) => chip(t)).join("") : ""}
            ${s.audio && s.audio !== "auto" ? chip("audio: " + s.audio, "bg-blue-50 text-blue-700") : ""}
            ${chip(up ? "Camera online" : "Camera connecting…", up ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-700")}
          </div>
        </header>
        ${s.targets.length
          ? `<ul class="divide-y divide-slate-100">${s.targets.map(target).join("")}</ul>`
          : `<p class="px-5 py-6 text-sm text-slate-500">No push targets. Add RTMP URLs to <code class="rounded bg-slate-100 px-1 font-mono text-xs">"push"</code> in config.json.</p>`}
      </article>`;
  }

  function render(streams) {
    const targets = streams.flatMap((s) => s.targets);
    const live = targets.filter((t) => t.state === "live");
    const failing = targets.filter((t) => t.state === "error").length;
    const rate = live.reduce((a, t) => a + (t.bitrate || 0), 0);
    const cams = streams.filter((s) => s.camera === "connected").length;
    $("summary").innerHTML =
      stat("Cameras online", `${cams}`, `/ ${streams.length}`) +
      stat("Pushes live", `${live.length}`, `/ ${targets.length}`) +
      stat("Retrying", `${failing}`) +
      stat("Upload", fmtRate(rate));
    $("streams").innerHTML = streams.length
      ? streams.map(stream).join("")
      : `<p class="rounded-2xl border border-dashed border-slate-300 px-6 py-10 text-center text-sm text-slate-500">No streams in config.json yet.</p>`;
  }

  let failures = 0;
  async function refresh() {
    try {
      const r = await fetch("/api/streams", { cache: "no-store" });
      if (!r.ok) throw new Error(r.status);
      render(await r.json());
      failures = 0;
      $("pulse").className = "size-1.5 rounded-full bg-emerald-500";
      $("updated-text").textContent = "Live status";
    } catch {
      failures++;
      $("pulse").className = "size-1.5 rounded-full bg-red-500";
      $("updated-text").textContent = "Server unreachable";
    }
    setTimeout(refresh, failures ? 5000 : 2000);
  }

  try { render(JSON.parse($("initial").textContent) || []); } catch {}
  setTimeout(refresh, 2000);
})();
