import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api } from "./api";
import type { Administrator, PanelStatus } from "./api";

type View="checking"|"login"|"dashboard";
const protocolLabels:Record<string,string>={xray:"Xray",openvpn:"OpenVPN",l2tp_ipsec:"L2TP / IPsec",ikev2:"IKEv2",wireguard:"WireGuard",multi_node:"Master / Node"};

export default function App(){
  const [view,setView]=useState<View>("checking");
  const [admin,setAdmin]=useState<Administrator|null>(null);
  const [csrf,setCsrf]=useState("");
  const [status,setStatus]=useState<PanelStatus|null>(null);
  const [username,setUsername]=useState("");
  const [password,setPassword]=useState("");
  const [showPassword,setShowPassword]=useState(false);
  const [error,setError]=useState("");
  const [busy,setBusy]=useState(false);
  const [language,setLanguage]=useState<"en"|"fa">("en");
  const isFA=language==="fa";

  async function loadDashboard(){
    const identity=await api.me();
    const csrfResponse=await api.csrf();
    const panelStatus=await api.status();
    setAdmin(identity.administrator);setCsrf(csrfResponse.csrf_token);setStatus(panelStatus);setView("dashboard");
  }
  useEffect(()=>{void loadDashboard().catch(()=>setView("login"));},[]);

  async function handleLogin(event:FormEvent<HTMLFormElement>){
    event.preventDefault();setError("");setBusy(true);
    try{const result=await api.login(username,password);setAdmin(result.administrator);setCsrf(result.csrf_token);setStatus(await api.status());setView("dashboard");setPassword("");}
    catch(err){setError(err instanceof Error?err.message:"Login failed");}
    finally{setBusy(false);}
  }
  async function handleLogout(){
    setBusy(true);
    try{await api.logout(csrf);}catch{/* Session may already have expired. */}
    finally{setAdmin(null);setCsrf("");setView("login");setBusy(false);}
  }

  if(view==="checking")return <main className="loading-screen"><div className="loader-orbit"/><span>LUXURY PANEL</span></main>;

  if(view==="login")return <main className="login-shell" dir={isFA?"rtl":"ltr"}>
    <div className="ambient ambient-one"/><div className="ambient ambient-two"/>
    <header className="login-topbar"><div className="brand-mark">L<span>✦</span></div><div className="brand-copy"><strong>LUXURY PANEL</strong><small>SECURE CONTROL PLANE</small></div><button className="language-toggle" onClick={()=>setLanguage(isFA?"en":"fa")}>{isFA?"EN":"FA"}</button></header>
    <section className="login-content">
      <div className="login-art" aria-hidden="true"><div className="art-ring ring-a"/><div className="art-ring ring-b"/><img className="mascot-image" src={`${import.meta.env.BASE_URL}abbas-mascot.webp`} alt={isFA?"تصویر شخصیت عباس آقا":"Abbas Agha mascot"} /><div className="art-caption"><i/>{isFA?"مرکز کنترل هوشمند":"INTELLIGENT CONTROL CENTER"}</div></div>
      <div className="login-card"><div className="eyebrow"><span/>{isFA?"خوش آمدید":"WELCOME BACK"}</div><h1>{isFA?"ورود مدیر":"Admin Sign In"}</h1><p className="muted">{isFA?"برای ورود به پنل امن خود مشخصات را وارد کنید.":"Enter your credentials to access your secure workspace."}</p>
        <form onSubmit={handleLogin}>
          <label htmlFor="username">{isFA?"نام کاربری":"USERNAME"}</label>
          <div className="field-wrap"><span className="field-icon">◎</span><input id="username" autoComplete="username" value={username} onChange={e=>setUsername(e.target.value)} placeholder={isFA?"نام کاربری مدیر":"Your administrator username"} required/></div>
          <label htmlFor="password">{isFA?"رمز عبور":"PASSWORD"}</label>
          <div className="field-wrap"><span className="field-icon">⌑</span><input id="password" type={showPassword?"text":"password"} autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} placeholder="••••••••••••" required/><button className="show-password" type="button" onClick={()=>setShowPassword(!showPassword)}>{showPassword?"Hide":"Show"}</button></div>
          {error&&<div className="error-message" role="alert">{error}</div>}
          <button className="primary-button" disabled={busy}>{busy?(isFA?"در حال ورود...":"Signing in..."):(isFA?"ورود امن به پنل":"Sign in securely")}<span>↗</span></button>
        </form>
        <div className="login-foot"><span className="lock-icon">▣</span>{isFA?"ارتباط امن و نشست محافظت‌شده":"Protected session · Secure authentication"}</div>
      </div>
    </section>
    <footer className="login-footer">LUXURY PANEL <span>•</span> PRIVATE ADMINISTRATION</footer>
  </main>;

  const capabilities:Record<string,boolean>=status?.capabilities??{};
  const enabledCount=Object.values(capabilities).filter(Boolean).length;
  return <main className="dashboard-shell" dir={isFA?"rtl":"ltr"}>
    <aside className="sidebar">
      <div className="sidebar-brand"><div className="brand-mark">L<span>✦</span></div><div><strong>LUXURY</strong><small>PANEL</small></div></div>
      <div className="nav-caption">{isFA?"مدیریت اصلی":"WORKSPACE"}</div>
      <nav><a className="nav-item active"><span>◈</span>{isFA?"داشبورد":"Dashboard"}</a><a className="nav-item disabled"><span>⌘</span>{isFA?"سرورها و نودها":"Nodes & Servers"}<i>SOON</i></a><a className="nav-item disabled"><span>◉</span>{isFA?"اکانت‌ها":"Accounts"}<i>SOON</i></a><a className="nav-item disabled"><span>⇄</span>Inbounds / Outbounds<i>SOON</i></a><a className="nav-item disabled"><span>◇</span>{isFA?"اشتراک‌ها":"Subscriptions"}<i>SOON</i></a></nav>
      <div className="sidebar-bottom"><div className="secure-indicator"><span/>{isFA?"محیط امن مدیریت":"Secure workspace"}</div><small>BUILD 0.1 · DEVELOPMENT</small></div>
    </aside>
    <section className="dashboard-main">
      <header className="dashboard-header"><div><div className="eyebrow"><span/>{isFA?"نمای کلی سیستم":"SYSTEM OVERVIEW"}</div><h1>{isFA?"داشبورد مدیریت":"Control Dashboard"}</h1></div>
        <div className="header-actions"><button className="language-toggle" onClick={()=>setLanguage(isFA?"en":"fa")}>{isFA?"EN":"FA"}</button><div className="admin-chip"><div className="admin-avatar">{admin?.username.slice(0,1).toUpperCase()??"A"}</div><div><strong>{admin?.username}</strong><small>{admin?.role}</small></div></div><button className="logout-button" onClick={handleLogout} disabled={busy}>{isFA?"خروج":"Sign out"}</button></div>
      </header>
      <div className="welcome-strip"><div><strong>{isFA?"خوش آمدی، "+(admin?.username??""):"Welcome, "+(admin?.username??"Admin")}</strong><p>{isFA?"زیرساخت مرکزی پنل آماده توسعه است. سرویس‌های VPN پس از اتصال واقعی نمایش داده می‌شوند.":"The control-plane foundation is online. VPN services will appear here after real adapters are connected."}</p></div><div className="strip-glow">✦</div></div>
      <section className="stat-grid">
        <article className="stat-card"><div className="stat-icon cyan">⌁</div><small>{isFA?"وضعیت API":"API STATUS"}</small><strong>{status?.status??"unknown"}</strong><span className="stat-note">{isFA?"سرویس مرکزی":"Control plane"}</span></article>
        <article className="stat-card"><div className="stat-icon pink">▤</div><small>{isFA?"پایگاه داده":"DATABASE"}</small><strong>{status?.database??"unknown"}</strong><span className="stat-note">{isFA?"اتصال PostgreSQL":"PostgreSQL connection"}</span></article>
        <article className="stat-card"><div className="stat-icon gold">◇</div><small>{isFA?"پروتکل‌های فعال":"ACTIVE PROTOCOLS"}</small><strong>{enabledCount} / {Object.keys(capabilities).filter(key=>key!=="multi_node").length}</strong><span className="stat-note">{isFA?"آداپتورها هنوز فعال نشده‌اند":"Adapters not yet enabled"}</span></article>
        <article className="stat-card"><div className="stat-icon violet">⌘</div><small>{isFA?"مدیر واردشده":"SIGNED-IN ADMIN"}</small><strong>{admin?.role??"—"}</strong><span className="stat-note">{admin?.username??""}</span></article>
      </section>
      <section className="content-grid">
        <article className="panel-card protocol-panel"><div className="panel-heading"><div><small>{isFA?"وضعیت سرویس‌ها":"SERVICE LAYER"}</small><h2>{isFA?"پروتکل‌ها و نودها":"Protocols & Nodes"}</h2></div><span className="status-pill pending">IN DEVELOPMENT</span></div>
          <div className="protocol-list">{Object.entries(protocolLabels).map(([key,label])=><div className="protocol-row" key={key}><div className="protocol-symbol">{label.slice(0,1)}</div><strong>{label}</strong><span className="protocol-state"><i/>{capabilities[key]?"Active":"Not connected"}</span></div>)}</div>
          <p className="honesty-note">{isFA?"هیچ پروتکلی تا زمان پیاده‌سازی و تست اتصال واقعی، فعال اعلام نمی‌شود.":"No protocol is marked active until its real adapter is implemented and integration-tested."}</p>
        </article>
        <article className="panel-card system-panel"><div className="panel-heading"><div><small>{isFA?"زیرساخت":"INFRASTRUCTURE"}</small><h2>{isFA?"سلامت پنل":"Control Plane Health"}</h2></div><span className="health-dot"/></div>
          <div className="health-visual"><div className="health-orbit"><div className="health-core">LP</div></div></div>
          <div className="health-line"><span>{isFA?"آخرین بررسی":"Last status check"}</span><strong>{status?new Date(status.timestamp).toLocaleString(isFA?"fa-IR":"en-US"):"—"}</strong></div>
          <div className="health-line"><span>{isFA?"احراز هویت":"Authentication"}</span><strong className="good-text">Argon2id · Session</strong></div>
          <div className="health-line"><span>{isFA?"امنیت API":"API security"}</span><strong className="good-text">CSRF · Hashed tokens</strong></div>
        </article>
      </section>
      <footer className="dashboard-footer">LUXURY PANEL <span>•</span> {isFA?"نسخه توسعه — قابلیت‌های ناقص فعال نمایش داده نمی‌شوند":"Development build — incomplete features are never shown as active"}</footer>
    </section>
  </main>;
}
