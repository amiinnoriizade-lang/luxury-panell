(() => {
  const cfg = window.LUXURY_CONFIG || {API_MODE:"demo"};
  const $ = (id) => document.getElementById(id);
  let trafficChart, statusChart;
  let currentRange = "7d";

  const demo = {
    summary: { totalUsers:1248, onlineUsers:326, expiredUsers:87, activeUsers:871 },
    traffic: {
      "7d": { labels:["شنبه","یکشنبه","دوشنبه","سه‌شنبه","چهارشنبه","پنجشنبه","جمعه"], download:[98,145,121,158,139,177,151], upload:[42,76,58,91,72,112,83] },
      "30d": { labels:["هفته ۱","هفته ۲","هفته ۳","هفته ۴"], download:[520,610,575,730], upload:[210,280,245,330] }
    },
    servers: [
      {name:"آلمان",flag:"🇩🇪",ping:12,status:"online"},
      {name:"فرانسه",flag:"🇫🇷",ping:15,status:"online"},
      {name:"آمریکا",flag:"🇺🇸",ping:28,status:"online"},
      {name:"کانادا",flag:"🇨🇦",ping:32,status:"online"},
      {name:"ایران",flag:"🇮🇷",ping:18,status:"online"}
    ],
    protocols: [{name:"L2TP",enabled:true},{name:"VLESS",enabled:true},{name:"OpenVPN",enabled:true}]
  };

  const number = (v) => Number(v || 0).toLocaleString("en-US");
  const percent = (part,total) => total ? Math.round(part/total*100) : 0;

  async function apiGet(path) {
    const base = (cfg.API_BASE_URL || "").replace(/\/$/,"");
    const response = await fetch(base + path, {headers:cfg.REQUEST_HEADERS || {}});
    if (!response.ok) throw new Error(`API ${response.status}: ${path}`);
    return response.json();
  }

  // نگاشت پاسخ API به ساختار مورد انتظار داشبورد
  function normalizeSummary(raw) {
    return {
      totalUsers: raw.totalUsers ?? raw.total_users ?? raw.total ?? 0,
      onlineUsers: raw.onlineUsers ?? raw.online_users ?? raw.online ?? 0,
      expiredUsers: raw.expiredUsers ?? raw.expired_users ?? raw.expired ?? 0,
      activeUsers: raw.activeUsers ?? raw.active_users ?? raw.active ?? 0
    };
  }
  function normalizeTraffic(raw, range) {
    const source = raw[range] || raw;
    return {
      labels: source.labels || source.labels_fa || [],
      download: source.download || source.download_gb || [],
      upload: source.upload || source.upload_gb || []
    };
  }
  function normalizeServers(raw) {
    const list = Array.isArray(raw) ? raw : (raw.servers || []);
    return list.map(s => ({
      name:s.name || s.country || "سرور",
      flag:s.flag || "🌐",
      ping:s.ping ?? s.latency ?? "—",
      status:s.status || (s.online ? "online" : "offline")
    }));
  }
  function normalizeProtocols(raw) {
    const list = Array.isArray(raw) ? raw : (raw.protocols || []);
    return list.map(p => ({name:p.name || p.protocol || "Protocol",enabled:p.enabled ?? p.active ?? true}));
  }

  function renderSummary(s) {
    $("totalUsers").textContent = number(s.totalUsers);
    $("onlineUsers").textContent = number(s.onlineUsers);
    $("expiredUsers").textContent = number(s.expiredUsers);
    $("activeUsers").textContent = number(s.activeUsers);
    $("statusTotal").textContent = number(s.totalUsers);
    const other = Math.max(0, s.totalUsers - s.activeUsers - s.expiredUsers);
    $("activePercent").textContent = percent(s.activeUsers,s.totalUsers) + "%";
    $("expiredPercent").textContent = percent(s.expiredUsers,s.totalUsers) + "%";
    $("otherPercent").textContent = percent(other,s.totalUsers) + "%";
    renderStatusChart([s.activeUsers,s.expiredUsers,other]);
  }

  function renderTrafficChart(data) {
    const ctx = $("trafficChart");
    if (trafficChart) trafficChart.destroy();
    trafficChart = new Chart(ctx, {
      type:"line",
      data:{labels:data.labels,datasets:[
        {label:"دانلود",data:data.download,borderColor:"#438fe9",backgroundColor:"rgba(67,143,233,.12)",fill:true,tension:.38,pointRadius:3,pointBackgroundColor:"#438fe9"},
        {label:"آپلود",data:data.upload,borderColor:"#a36be9",backgroundColor:"rgba(163,107,233,.10)",fill:true,tension:.38,pointRadius:3,pointBackgroundColor:"#a36be9"}
      ]},
      options:{responsive:true,maintainAspectRatio:false,plugins:{legend:{display:false}},scales:{x:{grid:{display:false},ticks:{color:"#8994ad",font:{family:"Vazirmatn"}}},y:{beginAtZero:true,grid:{color:"#edf0f8"},ticks:{color:"#8994ad"}}}}
    });
  }
  function renderStatusChart(values) {
    if (statusChart) statusChart.destroy();
    statusChart = new Chart($("statusChart"), {
      type:"doughnut",
      data:{labels:["فعال","منقضی","سایر"],datasets:[{data:values,backgroundColor:["#20c58a","#f1ad4e","#9867e8"],borderWidth:0,hoverOffset:4}]},
      options:{responsive:true,maintainAspectRatio:false,cutout:"73%",plugins:{legend:{display:false}}}
    });
  }
  function renderServers(servers) {
    $("serverCount").textContent = `${servers.length.toLocaleString("fa-IR")} سرور`;
    $("countryList").innerHTML = servers.map(s => `<div class="country"><span>${escapeHtml(s.flag)}</span><b>${escapeHtml(s.name)}</b><small>${escapeHtml(String(s.ping))}${typeof s.ping === "number" ? " ms" : ""}</small><i style="background:${s.status==="online"?"#20c58a":"#ed7180"}"></i></div>`).join("");
  }
  function renderProtocols(protocols) {
    const classes = ["p-l2tp","p-vless","p-openvpn"];
    const symbols = ["⌑","ϟ","⬡"];
    $("protocolList").innerHTML = protocols.map((p,i) => `<div class="protocol-card ${classes[i%3]}"><span class="protocol-symbol">${symbols[i%3]}</span><b>${escapeHtml(p.name)}</b><small>${p.enabled ? "پشتیبانی‌شده" : "غیرفعال"}</small></div>`).join("");
  }
  function escapeHtml(value) {
    return String(value).replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
  }

  async function loadDashboard() {
    try {
      let summary, traffic, servers, protocols;
      if (cfg.API_MODE === "live") {
        if (!cfg.API_BASE_URL) throw new Error("API_BASE_URL در config.js تنظیم نشده است.");
        const [s,t,sv,p] = await Promise.all([
          apiGet(cfg.ENDPOINTS.summary),
          apiGet(cfg.ENDPOINTS.traffic + "?range=" + currentRange),
          apiGet(cfg.ENDPOINTS.servers),
          apiGet(cfg.ENDPOINTS.protocols)
        ]);
        summary = normalizeSummary(s);
        traffic = normalizeTraffic(t,currentRange);
        servers = normalizeServers(sv);
        protocols = normalizeProtocols(p);
        $("connectionText").textContent = "متصل به API";
      } else {
        summary = demo.summary;
        traffic = demo.traffic[currentRange];
        servers = demo.servers;
        protocols = demo.protocols;
        $("connectionText").textContent = "حالت نمایشی";
      }
      renderSummary(summary);
      renderTrafficChart(traffic);
      renderServers(servers);
      renderProtocols(protocols);
      $("lastUpdated").textContent = "آخرین بروزرسانی: " + new Date().toLocaleTimeString("fa-IR");
    } catch (error) {
      $("connectionText").textContent = "خطا در دریافت اطلاعات";
      console.error("Luxury Panel API error:", error);
      if (cfg.API_MODE === "live") {
        $("lastUpdated").textContent = "خطا: اتصال API برقرار نشد؛ کنسول مرورگر را بررسی کنید.";
      }
    }
  }

  document.querySelectorAll("[data-range]").forEach(button => {
    button.addEventListener("click", () => {
      currentRange = button.dataset.range;
      document.querySelectorAll("[data-range]").forEach(b => b.classList.toggle("selected",b===button));
      loadDashboard();
    });
  });

  loadDashboard();
  if (cfg.API_MODE === "live" && cfg.REFRESH_INTERVAL_MS > 0) {
    setInterval(loadDashboard, cfg.REFRESH_INTERVAL_MS);
  }
})();
