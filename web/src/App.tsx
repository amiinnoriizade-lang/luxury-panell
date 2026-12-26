import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api } from "./api";
import type { Administrator, DashboardData, PanelStatus, ServiceAccount, XrayInbound, XrayInboundCreate } from "./api";

type View = "checking" | "login" | "dashboard" | "xray" | "accounts";
type XrayForm = {tag:string;port:string;security:"tls"|"reality";transport:"raw"|"ws"|"grpc";path:string;host:string;serviceName:string;certificate:string;privateKey:string;realityDest:string;serverNames:string;realityKey:string;shortIDs:string;clientID:string;clientEmail:string};

const protocolLabels: Record<string, string> = {
  xray: "Xray",
  openvpn: "OpenVPN",
  l2tp_ipsec: "L2TP / IPsec",
  ikev2: "IKEv2",
  wireguard: "WireGuard",
  multi_node: "Master / Node",
};

function friendlyError(error: unknown, isFA: boolean, context: "login" | "status" = "login") {
  const code = error instanceof Error ? error.message : "";
  const messages: Record<string, [string, string]> = {
    invalid_credentials: ["نام کاربری یا رمز عبور صحیح نیست.", "The username or password is incorrect."],
    login_locked: ["به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است.", "Login is temporarily locked after repeated failed attempts."],
    login_temporarily_locked: ["به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است.", "Login is temporarily locked after repeated failed attempts."],
    authentication_temporarily_unavailable: ["سرویس احراز هویت موقتاً در دسترس نیست.", "Authentication is temporarily unavailable."],
    authentication_required: ["نشست شما منقضی شده است؛ دوباره وارد شوید.", "Your session has expired. Please sign in again."],
    invalid_session: ["نشست شما دیگر معتبر نیست؛ دوباره وارد شوید.", "Your session is no longer valid. Please sign in again."],
    logout_failed: ["خروج از پنل انجام نشد؛ ارتباط با سرور را بررسی و دوباره تلاش کنید.", "Sign-out could not be completed. Check the server connection and retry."],
    csrf_validation_failed: ["درخواست امنیتی منقضی شده است؛ صفحه را تازه‌سازی کنید.", "The security token expired. Refresh the page and try again."],
    network_error: ["ارتباط با سرور برقرار نشد. اتصال شبکه را بررسی کنید.", "Could not reach the server. Check your network connection."],
    request_timeout: ["پاسخ سرور بیش از حد طول کشید. دوباره تلاش کنید.", "The server took too long to respond. Please try again."],
    server_error: ["سرور با خطا روبه‌رو شد. کمی بعد دوباره تلاش کنید.", "The server encountered an error. Please try again shortly."],
    invalid_server_response: ["پاسخ سرور معتبر نیست. با مدیر سامانه تماس بگیرید.", "The server returned an invalid response. Contact your system administrator."],
  };
  if (messages[code]) return messages[code][isFA ? 0 : 1];
  if (context === "status") {
    return isFA ? "دریافت وضعیت سامانه ناموفق بود. دوباره تلاش کنید." : "Could not refresh system status. Please try again.";
  }
  return isFA ? "ورود انجام نشد. اطلاعات را بررسی و دوباره تلاش کنید." : "Sign-in failed. Check your credentials and try again.";
}

function formatRole(value: string | undefined, isFA: boolean) {
  if (!value) return "—";
  if (!isFA) return value.replaceAll("_", " ");
  const labels: Record<string, string> = {
    owner: "مالک سامانه",
    admin: "مدیر",
    support: "پشتیبانی",
    read_only: "فقط مشاهده",
    reseller: "نماینده فروش",
  };
  return labels[value] ?? value.replaceAll("_", " ");
}

function formatUptime(seconds:number,isFA:boolean) {
  if(!Number.isFinite(seconds)||seconds<0)return "—";
  const total=Math.floor(seconds),days=Math.floor(total/86400),hours=Math.floor((total%86400)/3600),minutes=Math.floor((total%3600)/60);
  return isFA ? `${days} روز ${hours} ساعت` : `${days}d ${hours}h ${minutes}m`;
}

function formatBytes(value: number | undefined) {
  if (value === undefined || !Number.isFinite(value) || value < 0) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; }
  return `${size.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function formatRate(value: number | null | undefined) {
  if (value === undefined || value === null || !Number.isFinite(value) || value < 0) return "—";
  const units = ["B/s", "KB/s", "MB/s", "GB/s"];
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; }
  return `${size.toFixed(unit === 0 ? 0 : 2)} ${units[unit]}`;
}

function countryFlag(code: string | undefined) {
  if (!code || !/^[A-Z]{2}$/.test(code)) return "🌐";
  return String.fromCodePoint(...[...code].map(char => 127397 + char.charCodeAt(0)));
}

export default function App() {
  const [view, setView] = useState<View>("checking");
  const [admin, setAdmin] = useState<Administrator | null>(null);
  const [csrf, setCsrf] = useState("");
  const [status, setStatus] = useState<PanelStatus | null>(null);
  const [dashboardData, setDashboardData] = useState<DashboardData | null>(null);
  const [trafficHistory, setTrafficHistory] = useState<Array<{at:number;rx:number;tx:number}>>([]);
  const [dashboardError, setDashboardError] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [credentialsRejected, setCredentialsRejected] = useState(false);
  const [sessionNotice, setSessionNotice] = useState("");
  const [statusError, setStatusError] = useState("");
  const [logoutError, setLogoutError] = useState("");
  const [xrayInbounds, setXrayInbounds] = useState<XrayInbound[]>([]);
  const [accounts, setAccounts] = useState<ServiceAccount[]>([]);
  const [accountError, setAccountError] = useState("");
  const [accountBusy, setAccountBusy] = useState(false);
  const [accountUsername, setAccountUsername] = useState("");
  const [accountDays, setAccountDays] = useState("30");
  const [accountQuotaGB, setAccountQuotaGB] = useState("0");
  const [bindingAccountID, setBindingAccountID] = useState("");
  const [bindingInboundID, setBindingInboundID] = useState("");
  const [issuedClientID, setIssuedClientID] = useState("");
  const [xrayError, setXrayError] = useState("");
  const [xrayBusy, setXrayBusy] = useState(false);
  const [xrayClientTarget, setXrayClientTarget] = useState("");
  const [xrayClientID, setXrayClientID] = useState("");
  const [xrayClientEmail, setXrayClientEmail] = useState("");
  const [xrayForm, setXrayForm] = useState<XrayForm>({tag:"vless-main",port:"443",security:"tls",transport:"raw",path:"/vless",host:"",serviceName:"",certificate:"/etc/letsencrypt/live/DOMAIN/fullchain.pem",privateKey:"/etc/letsencrypt/live/DOMAIN/privkey.pem",realityDest:"www.example.com:443",serverNames:"www.example.com",realityKey:"",shortIDs:"",clientID:"123e4567-e89b-12d3-a456-426614174000",clientEmail:"client-1"});
  const sessionCheckStartedRef = useRef(false);
  const [busy, setBusy] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const mobileMenuButtonRef = useRef<HTMLButtonElement>(null);
  const sidebarRef = useRef<HTMLElement>(null);
  const primaryNavigationRef = useRef<HTMLElement>(null);
  const loginHeadingRef = useRef<HTMLHeadingElement>(null);
  const dashboardHeadingRef = useRef<HTMLHeadingElement>(null);
  const [language, setLanguage] = useState<"en" | "fa">(() => {
    try {
      return window.localStorage.getItem("luxury-panel-language") === "fa" ? "fa" : "en";
    } catch {
      return "en";
    }
  });
  const [dashboardTheme, setDashboardTheme] = useState<"neon" | "aurora">(() => {
    try { return window.localStorage.getItem("luxury-panel-theme") === "aurora" ? "aurora" : "neon"; }
    catch { return "neon"; }
  });
  const isFA = language === "fa";

  useEffect(() => {
    try { window.localStorage.setItem("luxury-panel-theme", dashboardTheme); }
    catch { /* Theme remains usable when browser storage is disabled. */ }
  }, [dashboardTheme]);

  useEffect(() => {
    if (view === "login") loginHeadingRef.current?.focus();
    if (view === "dashboard") dashboardHeadingRef.current?.focus();
  }, [view]);

  useEffect(() => {
    // Language selection controls page direction; credential inputs stay explicitly LTR.
    document.documentElement.lang = language;
    document.documentElement.dir = "ltr";
    document.title = isFA ? "لوکسری پنل | مدیریت امن" : "LUXURY PANEL | Secure Control Plane";
    try {
      window.localStorage.setItem("luxury-panel-language", language);
    } catch {
      // Language switching remains available when browser storage is disabled.
    }
  }, [language, isFA]);

  function closeMobileNavigation() {
    setMobileNavOpen(false);
    mobileMenuButtonRef.current?.focus();
  }

  useEffect(() => {
    if (!mobileNavOpen) return;
    function handleNavigationKeydown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        closeMobileNavigation();
        return;
      }
      if (event.key === "Tab") {
        const focusable = sidebarRef.current?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [];
        if (focusable.length === 0) return;
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        const active = document.activeElement;
        if (event.shiftKey && (active === first || !sidebarRef.current?.contains(active))) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && (active === last || !sidebarRef.current?.contains(active))) {
          event.preventDefault();
          first.focus();
        }
      }
    }
    document.addEventListener("keydown", handleNavigationKeydown);
    return () => document.removeEventListener("keydown", handleNavigationKeydown);
  }, [mobileNavOpen]);

  useEffect(() => {
    if (mobileNavOpen) {
      primaryNavigationRef.current?.querySelector<HTMLButtonElement>(".nav-item:not(:disabled)")?.focus();
    }
  }, [mobileNavOpen]);

  async function refreshStatus() {
    setRefreshing(true);
    setStatusError("");
    setDashboardError("");
    const [statusResult, dashboardResult] = await Promise.allSettled([api.status(), api.dashboard()]);
    if (statusResult.status === "fulfilled") setStatus(statusResult.value);
    else {
      setStatus(null);
      setStatusError(friendlyError(statusResult.reason, isFA, "status"));
    }
    if (dashboardResult.status === "fulfilled") {
      const snapshot = dashboardResult.value;
      setDashboardData(snapshot);
      setTrafficHistory(previous => {
        const sample = {at:Date.now(),rx:snapshot.telemetry.network_rx_bytes,tx:snapshot.telemetry.network_tx_bytes};
        const last = previous[previous.length - 1];
        if (last && (sample.rx < last.rx || sample.tx < last.tx)) return [sample];
        return [...previous, sample].slice(-24);
      });
    }
    else {
      setDashboardData(null);
      setDashboardError(friendlyError(dashboardResult.reason, isFA, "status"));
    }
    setRefreshing(false);
  }

  async function loadAccounts() {
    setAccountError("");
    try {
      const result = await api.accounts();
      setAccounts(result.accounts);
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : "account_list_failed");
    }
  }

  useEffect(() => {
    if (view !== "dashboard" && view !== "accounts") return;
    let running = false;
    const poll = async () => {
      if (running) return;
      running = true;
      try {
        await refreshStatus();
        if (view === "dashboard" || view === "accounts") await loadAccounts();
        if (view === "dashboard") await loadXrayInbounds();
      } finally {
        running = false;
      }
    };
    const timer = window.setInterval(() => { void poll(); }, 5000);
    return () => window.clearInterval(timer);
  }, [view]);

  async function handleCreateAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (accountBusy) return;
    setAccountBusy(true);
    setAccountError("");
    try {
      const days = Number(accountDays);
      const quotaGB = Number(accountQuotaGB);
      if (!Number.isInteger(days) || days < 1 || days > 36500) throw new Error("invalid_expiry_days");
      if (!Number.isFinite(quotaGB) || quotaGB < 0 || quotaGB > Number.MAX_SAFE_INTEGER / (1024 ** 3)) throw new Error("invalid_quota");
      await api.createAccount(csrf, {
        username: accountUsername.trim(),
        expires_at: new Date(Date.now() + days * 86400000).toISOString(),
        quota_bytes: quotaGB === 0 ? null : Math.floor(quotaGB * 1024 ** 3),
      });
      setAccountUsername("");
      await loadAccounts();
      await refreshStatus();
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : "account_creation_failed");
    } finally {
      setAccountBusy(false);
    }
  }

  async function handleBindAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (accountBusy || !bindingAccountID || !bindingInboundID) return;
    setAccountBusy(true);
    setAccountError("");
    setIssuedClientID("");
    try {
      const result = await api.bindXrayAccount(bindingAccountID, csrf, bindingInboundID);
      setIssuedClientID(result.client_id);
      await loadAccounts();
      await loadXrayInbounds();
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : "xray_binding_failed");
    } finally {
      setAccountBusy(false);
    }
  }

  async function handleToggleAccount(item: ServiceAccount) {
    if (accountBusy) return;
    setAccountBusy(true);
    setAccountError("");
    try {
      await api.updateAccount(item.id, csrf, { enabled: !item.enabled });
      await loadAccounts();
      await refreshStatus();
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : "account_update_failed");
    } finally {
      setAccountBusy(false);
    }
  }

  async function handleRenewAccount(item: ServiceAccount) {
    if (accountBusy) return;
    setAccountBusy(true);
    setAccountError("");
    try {
      const base = item.expires_at && new Date(item.expires_at).getTime() > Date.now()
        ? new Date(item.expires_at).getTime() : Date.now();
      await api.renewAccount(item.id, csrf, new Date(base + 30 * 86400000).toISOString());
      await loadAccounts();
      await refreshStatus();
    } catch (err) {
      setAccountError(err instanceof Error ? err.message : "account_renewal_failed");
    } finally {
      setAccountBusy(false);
    }
  }

  async function loadXrayInbounds() {
    setXrayError("");
    try {
      const result = await api.xrayInbounds();
      setXrayInbounds(result.inbounds);
    } catch (err) {
      setXrayError(err instanceof Error ? err.message : "xray_inbound_list_failed");
    }
  }

  function updateXrayForm<K extends keyof XrayForm>(field: K, value: XrayForm[K]) {
    setXrayForm(current => ({ ...current, [field]: value }));
  }

  async function handleCreateXrayInbound(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (xrayBusy) return;
    setXrayBusy(true);
    setXrayError("");
    const body: XrayInboundCreate = {
      tag: xrayForm.tag.trim(),
      port: Number(xrayForm.port),
      security: xrayForm.security,
      transport: xrayForm.transport,
      path: xrayForm.transport === "ws" ? xrayForm.path : "",
      host: xrayForm.transport === "ws" ? xrayForm.host : "",
      service_name: xrayForm.transport === "grpc" ? xrayForm.serviceName : "",
      clients: [{ id: xrayForm.clientID.trim(), email: xrayForm.clientEmail.trim() }],
      certificate: xrayForm.security === "tls" ? xrayForm.certificate.trim() : "",
      private_key: xrayForm.security === "tls" ? xrayForm.privateKey.trim() : "",
      reality_dest: xrayForm.security === "reality" ? xrayForm.realityDest.trim() : "",
      server_names: xrayForm.security === "reality" ? xrayForm.serverNames.split(",").map(value => value.trim()).filter(Boolean) : [],
      reality_key: xrayForm.security === "reality" ? xrayForm.realityKey.trim() : "",
      short_ids: xrayForm.security === "reality" ? xrayForm.shortIDs.split(",").map(value => value.trim()).filter(Boolean) : [],
    };
    try {
      await api.createXrayInbound(csrf, body);
      await loadXrayInbounds();
    } catch (err) {
      setXrayError(err instanceof Error ? err.message : "xray_inbound_create_failed");
    } finally {
      setXrayBusy(false);
    }
  }

  async function handleAddXrayClient(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (xrayBusy || !xrayClientTarget) return;
    setXrayBusy(true);
    setXrayError("");
    try {
      await api.addXrayClient(xrayClientTarget, csrf, {id:xrayClientID.trim(),email:xrayClientEmail.trim()});
      setXrayClientID("");
      setXrayClientEmail("");
      await loadXrayInbounds();
    } catch (err) {
      setXrayError(err instanceof Error ? err.message : "xray_client_create_failed");
    } finally {
      setXrayBusy(false);
    }
  }

  async function handleDeleteXrayClient(inboundID: string, clientID: string) {
    if (xrayBusy) return;
    setXrayBusy(true);
    setXrayError("");
    try {
      await api.deleteXrayClient(inboundID, clientID, csrf);
      await loadXrayInbounds();
    } catch (err) {
      setXrayError(err instanceof Error ? err.message : "xray_client_delete_failed");
    } finally {
      setXrayBusy(false);
    }
  }

  async function handleDeleteXrayInbound(id: string) {
    if (xrayBusy) return;
    setXrayBusy(true);
    setXrayError("");
    try {
      await api.deleteXrayInbound(id, csrf);
      await loadXrayInbounds();
    } catch (err) {
      setXrayError(err instanceof Error ? err.message : "xray_inbound_delete_failed");
    } finally {
      setXrayBusy(false);
    }
  }

  useEffect(() => {
    if (view !== "dashboard") return;
    const interval = window.setInterval(() => void refreshStatus(), 15000);
    return () => window.clearInterval(interval);
  }, [view]);

  async function loadDashboard() {
    const identity = await api.me();
    const csrfResponse = await api.csrf();
    setAdmin(identity.administrator);
    setCsrf(csrfResponse.csrf_token);
    setView("dashboard");
    await refreshStatus();
  }

  useEffect(() => {
    // React StrictMode replays mount effects in development. Session bootstrap
    // rotates the CSRF verifier, so it must never run twice concurrently.
    if (sessionCheckStartedRef.current) return;
    sessionCheckStartedRef.current = true;
    void loadDashboard().catch(err => {
      setView("login");
      const code = err instanceof Error ? err.message : "network_error";
      // A missing/expired session is the normal signed-out state, not an error.
      if (code !== "authentication_required" && code !== "invalid_session") setSessionNotice(code);
    });
  }, []);

  async function retrySession() {
    setBusy(true);
    setSessionNotice("");
    try {
      await loadDashboard();
    } catch (err) {
      const code = err instanceof Error ? err.message : "network_error";
      setSessionNotice(code);
    } finally {
      setBusy(false);
    }
  }

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSessionNotice("");
    setCredentialsRejected(false);
    setBusy(true);
    try {
      const result = await api.login(username, password);
      setAdmin(result.administrator);
      setCsrf(result.csrf_token);
      setView("dashboard");
      setPassword("");
      await refreshStatus();
    } catch (err) {
      setCredentialsRejected(err instanceof Error && err.message === "invalid_credentials");
      setError(friendlyError(err, isFA));
    } finally {
      setBusy(false);
    }
  }

  function finishLogout() {
    setAdmin(null);
    setCsrf("");
    setStatus(null);
    setDashboardData(null);
    setDashboardError("");
    setStatusError("");
    setLogoutError("");
    setPassword("");
    setView("login");
    setMobileNavOpen(false);
  }

  async function handleLogout() {
    if (busy) return;
    setBusy(true);
    setLogoutError("");
    try {
      await api.logout(csrf);
      finishLogout();
    } catch (err) {
      let code = err instanceof Error ? err.message : "network_error";
      if (code === "authentication_required" || code === "invalid_session") {
        finishLogout();
      } else if (code === "csrf_validation_failed") {
        // Refresh the one-time CSRF verifier and retry logout exactly once.
        try {
          const refreshed = await api.csrf();
          setCsrf(refreshed.csrf_token);
          await api.logout(refreshed.csrf_token);
          finishLogout();
        } catch (retryError) {
          code = retryError instanceof Error ? retryError.message : "network_error";
          if (code === "authentication_required" || code === "invalid_session") finishLogout();
          else setLogoutError(friendlyError(retryError, isFA));
        }
      } else {
        setLogoutError(friendlyError(err, isFA));
      }
    } finally {
      setBusy(false);
    }
  }

  if (view === "checking") {
    return <main className="loading-screen" aria-live="polite" aria-busy="true">
      <div className="loader-orbit" />
      <span>LUXURY PANEL</span>
      <small>{isFA ? "در حال بررسی نشست امن" : "Checking secure session"}</small>
    </main>;
  }

  if (view === "login") {
    return <main className="login-shell" dir="ltr">
      <div className="ambient ambient-one" />
      <div className="ambient ambient-two" />
      <header className="login-topbar">
        <div className="brand-mark">L<span>✦</span></div>
        <div className="brand-copy"><strong>LUXURY PANEL</strong><small>SECURE CONTROL PLANE</small></div>
        <button className="language-toggle" type="button" onClick={() => setLanguage(isFA ? "en" : "fa")} aria-label={isFA ? "Switch to English" : "تغییر زبان به فارسی"}>{isFA ? "EN" : "FA"}</button>
      </header>

      <a className="skip-link" href="#login-form">{isFA ? "رفتن به فرم ورود" : "Skip to sign in"}</a>
      <section className="login-content" dir="ltr">
        <div className="login-art" aria-hidden="true">
          <div className="art-ring ring-a" />
          <div className="art-ring ring-b" />
          <svg className="mascot-illustration" viewBox="0 0 320 390" role="img" aria-label={isFA ? "شخصیت سایبرلینک" : "Cyberlink character"} xmlns="http://www.w3.org/2000/svg">
            <defs>
              <linearGradient id="cyberShell" x1="0" y1="0" x2="1" y2="1"><stop stopColor="#ff8bc8"/><stop offset=".48" stopColor="#a96be8"/><stop offset="1" stopColor="#35d8d0"/></linearGradient>
              <linearGradient id="cyberFace" x1="0" y1="0" x2="0.9" y2="1"><stop stopColor="#29364d"/><stop offset="1" stopColor="#111c30"/></linearGradient>
              <linearGradient id="cyberSuit" x1="0" y1="0" x2="1" y2="1"><stop stopColor="#f36bb5"/><stop offset=".52" stopColor="#6559b9"/><stop offset="1" stopColor="#21bdbb"/></linearGradient>
              <linearGradient id="cyberVisor" x1="0" y1="0" x2="1" y2="1"><stop stopColor="#ffc2e4"/><stop offset=".5" stopColor="#7cebe5"/><stop offset="1" stopColor="#9b8cff"/></linearGradient>
            </defs>
            <ellipse cx="160" cy="365" rx="105" ry="15" fill="#06101d" opacity=".28"/>
            <path d="M75 354c4-62 28-103 85-112 57 9 81 50 85 112-47 27-123 27-170 0Z" fill="url(#cyberSuit)" stroke="#f8b8e4" strokeWidth="3"/>
            <path d="m122 251 38 35 38-35 22 22-24 78h-72l-24-78 22-22Z" fill="#17283c" stroke="#77e9e2" strokeWidth="3"/>
            <path d="m160 284 15 31-15 28-15-28 15-31Z" fill="url(#cyberShell)"/>
            <path d="M95 133c0-64 28-102 65-102s65 38 65 102v36c0 52-29 86-65 86s-65-34-65-86v-36Z" fill="url(#cyberShell)" stroke="#ffd0ed" strokeWidth="4"/>
            <path d="M112 123c0-43 19-69 48-69s48 26 48 69v49c0 38-21 62-48 62s-48-24-48-62v-49Z" fill="url(#cyberFace)" stroke="#5fe4df" strokeWidth="3"/>
            <path d="M108 139c16-18 33-27 52-27s36 9 52 27l-8 36c-15 13-29 19-44 19s-29-6-44-19l-8-36Z" fill="#101d32" stroke="url(#cyberVisor)" strokeWidth="4"/>
            <path d="m124 151 25-8-7 16-18 5m72-13-25-8 7 16 18 5" fill="none" stroke="#8ff8ee" strokeWidth="7" strokeLinecap="round"/>
            <path d="M145 202h30" stroke="#ff9bcf" strokeWidth="4" strokeLinecap="round"/>
            <path d="M85 131 58 154l19 15m158-38 27 23-19 15" fill="none" stroke="#75e8e2" strokeWidth="8" strokeLinecap="round" strokeLinejoin="round"/>
            <path d="m125 79 35-31 35 31" fill="none" stroke="#fff0fa" strokeWidth="5" strokeLinecap="round" opacity=".9"/>
            <circle cx="160" cy="28" r="9" fill="#ffb5df" stroke="#fff" strokeWidth="3"/>
            <path d="M82 314h-25m181 0h-25" stroke="#fff" strokeWidth="4" strokeLinecap="round" opacity=".7"/>
            <path d="m95 340 22-9m108 9-22-9" stroke="#bafbf2" strokeWidth="4" strokeLinecap="round"/>
          </svg>
          <div className="art-caption"><i />{isFA ? "مرکز کنترل هوشمند" : "INTELLIGENT CONTROL CENTER"}</div>
        </div>

        <div className="login-card" dir="ltr">
          <div className="eyebrow"><span />{isFA ? "خوش آمدید" : "WELCOME BACK"}</div>
          <h1 ref={loginHeadingRef} className="view-heading" tabIndex={-1}>{isFA ? "ورود مدیر" : "Admin Sign In"}</h1>
          <p className="muted">{isFA ? "برای ورود به پنل امن خود مشخصات را وارد کنید." : "Enter your credentials to access your secure workspace."}</p>
          {sessionNotice && <div className="error-message session-notice" role="alert"><span>{friendlyError(new Error(sessionNotice), isFA, "status")}</span><button type="button" onClick={() => void retrySession()} disabled={busy}>{busy ? (isFA ? "در حال بررسی..." : "Checking...") : (isFA ? "تلاش دوباره" : "Retry")}</button></div>}
          <form id="login-form" onSubmit={handleLogin} aria-busy={busy}>
            <label htmlFor="username">{isFA ? "نام کاربری" : "USERNAME"}</label>
            <div className="field-wrap">
              <span className="field-icon" aria-hidden="true">◎</span>
              <input id="username" dir="ltr" autoCapitalize="none" spellCheck={false} autoComplete="username" value={username} onChange={event => { setUsername(event.target.value); if (error) setError(""); setCredentialsRejected(false); }} placeholder={isFA ? "نام کاربری مدیر" : "Your administrator username"} aria-invalid={credentialsRejected} aria-describedby={error ? "login-error" : undefined} required />
            </div>

            <label htmlFor="password">{isFA ? "رمز عبور" : "PASSWORD"}</label>
            <div className="field-wrap">
              <span className="field-icon" aria-hidden="true">⌑</span>
              <input id="password" dir="ltr" type={showPassword ? "text" : "password"} autoCapitalize="none" autoComplete="current-password" value={password} onChange={event => { setPassword(event.target.value); if (error) setError(""); setCredentialsRejected(false); }} placeholder="••••••••••••" aria-invalid={credentialsRejected} aria-describedby={error ? "login-error" : undefined} required />
              <button className="show-password" type="button" onClick={() => setShowPassword(!showPassword)} aria-pressed={showPassword} aria-label={showPassword ? (isFA ? "مخفی کردن رمز عبور" : "Hide password") : (isFA ? "نمایش رمز عبور" : "Show password")}>{showPassword ? (isFA ? "مخفی" : "Hide") : (isFA ? "نمایش" : "Show")}</button>
            </div>

            {error && <div className="error-message" id="login-error" role="alert" aria-live="assertive">{error}</div>}
            <button className="primary-button" type="submit" disabled={busy}>
              {busy ? (isFA ? "در حال ورود..." : "Signing in...") : (isFA ? "ورود امن به پنل" : "Sign in securely")}
              <span aria-hidden="true">↗</span>
            </button>
          </form>
          <div className="login-foot"><span className="lock-icon" aria-hidden="true">▣</span>{isFA ? "ارتباط امن و نشست محافظت‌شده" : "Protected session · Secure authentication"}</div>
        </div>
      </section>
      <footer className="login-footer">LUXURY PANEL <span>•</span> PRIVATE ADMINISTRATION</footer>
    </main>;
  }

  const capabilities = status?.capabilities ?? {};
  const apiReachable = status !== null;
  const apiHealthy = status?.status === "ok";
  const databaseHealthy = status?.database === "connected";

  const stateLabel = apiHealthy && databaseHealthy ? (isFA ? "عملیاتی" : "Operational") : apiReachable ? (isFA ? "نیازمند بررسی" : "Needs attention") : (isFA ? "بدون اتصال" : "Offline");
  const trafficPrevious = trafficHistory.length > 1 ? trafficHistory[trafficHistory.length - 2] : null;
  const trafficLatest = trafficHistory.length ? trafficHistory[trafficHistory.length - 1] : null;
  const trafficElapsed = trafficPrevious && trafficLatest ? (trafficLatest.at - trafficPrevious.at) / 1000 : 0;
  const downloadRate = trafficPrevious && trafficElapsed > 0 ? Math.max(0,(trafficLatest!.rx-trafficPrevious.rx)/trafficElapsed) : null;
  const uploadRate = trafficPrevious && trafficElapsed > 0 ? Math.max(0,(trafficLatest!.tx-trafficPrevious.tx)/trafficElapsed) : null;
  const totalNetworkBytes = dashboardData ? dashboardData.telemetry.network_rx_bytes + dashboardData.telemetry.network_tx_bytes : null;
  const chartLine = (key:"rx"|"tx") => {
    if (trafficHistory.length < 2) return "";
    const values=trafficHistory.map(point=>point[key]);
    const low=Math.min(...values), high=Math.max(...values), span=Math.max(1,high-low);
    return values.map((value,index)=>`${(index/(values.length-1))*100},${34-((value-low)/span)*22}`).join(" ");
  };

  return <main className={"dashboard-shell pro-dashboard" + (dashboardTheme === "aurora" ? " theme-aurora" : "")} dir="ltr">
    {mobileNavOpen && <button className="mobile-nav-backdrop" type="button" aria-label={isFA ? "بستن منو" : "Close navigation"} onClick={closeMobileNavigation} />}
    <aside ref={sidebarRef} className={mobileNavOpen ? "sidebar open" : "sidebar"}>
      <div className="sidebar-brand">
        <div className="brand-lockup"><div className="brand-mark">L<span>✦</span></div><div><strong>LUXURY PANEL</strong><small>VPN CONTROL CENTER</small></div></div>
        <button ref={mobileMenuButtonRef} className="mobile-menu-toggle" type="button" onClick={() => setMobileNavOpen(!mobileNavOpen)} aria-controls="primary-navigation" aria-expanded={mobileNavOpen} aria-label={mobileNavOpen ? (isFA ? "بستن منو" : "Close navigation") : (isFA ? "باز کردن منو" : "Open navigation")}>{mobileNavOpen ? "×" : "☰"}</button>
      </div>
      <div className="nav-caption">{isFA ? "فضای مدیریت" : "WORKSPACE"}</div>
      <nav ref={primaryNavigationRef} id="primary-navigation" aria-label={isFA ? "ناوبری اصلی" : "Main navigation"}>
        <button className={"nav-item nav-tone-rose " + (view === "dashboard" ? "active" : "")} type="button" aria-current={view === "dashboard" ? "page" : undefined} onClick={() => { setView("dashboard"); closeMobileNavigation(); }}><span aria-hidden="true">◈</span>{isFA ? "داشبورد" : "Dashboard"}</button>
        <button className="nav-item nav-tone-cyan disabled" type="button" disabled><span aria-hidden="true">⌘</span>{isFA ? "سرورها و نودها" : "Nodes & Servers"}<i>PHASE 7</i></button>
        <button className={"nav-item nav-tone-violet " + (view === "accounts" ? "active" : "")} type="button" aria-current={view === "accounts" ? "page" : undefined} onClick={() => { setView("accounts"); closeMobileNavigation(); void Promise.all([loadAccounts(), loadXrayInbounds()]); }}><span aria-hidden="true">◉</span>{isFA ? "اکانت‌ها" : "Accounts"}<i>LIVE</i></button>
        <button className={"nav-item nav-tone-amber " + (view === "xray" ? "active" : "")} type="button" aria-current={view === "xray" ? "page" : undefined} onClick={() => { setView("xray"); setMobileNavOpen(false); void loadXrayInbounds(); }}><span aria-hidden="true">⇄</span>{isFA ? "ورودی‌های Xray" : "Xray Inbounds"}<i>LIVE</i></button>
        <button className="nav-item nav-tone-mint disabled" type="button" disabled><span aria-hidden="true">◇</span>{isFA ? "اشتراک‌ها" : "Subscriptions"}<i>PLANNED</i></button>
      </nav>
      <div className="sidebar-section-label">{isFA ? "مدیریت سامانه" : "CONTROL PLANE"}</div>
      <div className="sidebar-shortcuts">
        <div><span className="shortcut-dot pink-dot"/> {isFA ? "پروتکل‌ها" : "Protocols"}</div>
        <div><span className="shortcut-dot aqua-dot"/> {isFA ? "امنیت و دسترسی" : "Security & Access"}</div>
        <div><span className="shortcut-dot violet-dot"/> {isFA ? "گزارش‌ها" : "Analytics"}</div>
      </div>
      <div className="sidebar-bottom">
        <div className="secure-indicator"><span />{isFA ? "محیط امن مدیریت" : "Secure workspace"}</div>
        <small>BUILD 0.1 · DEVELOPMENT</small>
      </div>
    </aside>

    <a className="skip-link" href="#dashboard-content">{isFA ? "رفتن به محتوای اصلی" : "Skip to main content"}</a>
    <section className="dashboard-main pro-dashboard-main" id="dashboard-content" tabIndex={-1}>
      <header className="pro-topbar">
        <div className="topbar-brand"><div className="brand-mark">L<span>✦</span></div><div className="brand-copy"><strong>LUXURY PANEL</strong><small>VPN CONTROL CENTER</small></div></div>
        <div className="topbar-title">
          <div className="eyebrow"><span />{view === "xray" ? (isFA ? "مدیریت هسته Xray" : "XRAY CONTROL") : view === "accounts" ? (isFA ? "مدیریت کاربران" : "ACCOUNT CONTROL") : (isFA ? "مرکز فرماندهی شبکه" : "NETWORK COMMAND CENTER")}</div>
          <h1 ref={dashboardHeadingRef} className="view-heading" tabIndex={-1}>{view === "xray" ? (isFA ? "مدیریت ورودی‌های Xray" : "Xray Inbounds") : view === "accounts" ? (isFA ? "مدیریت اکانت‌ها" : "Service Accounts") : (isFA ? "داشبورد مدیریت" : "Control Dashboard")}</h1>
          <p>{view === "xray" ? (isFA ? "ساخت و مدیریت ورودی‌های VLESS؛ تنظیمات محرمانه به‌صورت رمزنگاری‌شده نگهداری می‌شوند." : "Create and manage VLESS inbounds. Sensitive configuration is encrypted at rest.") : view === "accounts" ? (isFA ? "ساخت اکانت و اتصال آن به ورودی VLESS؛ اطلاعات اتصال محرمانه نمایش داده می‌شوند." : "Create service accounts and bind them to a VLESS inbound.") : (isFA ? "نمای کلی زیرساخت، سرویس‌ها و وضعیت مدیریت VPN" : "Infrastructure, services and VPN management at a glance")}</p>
        </div>
        <div className="header-actions">
          <div className={apiHealthy && databaseHealthy ? "live-status live-ok" : "live-status live-warn"}><i />{stateLabel}</div>
          <button className="theme-toggle" type="button" onClick={() => setDashboardTheme(current => current === "aurora" ? "neon" : "aurora")} aria-label={dashboardTheme === "aurora" ? (isFA ? "تغییر به تم نئونی" : "Switch to neon theme") : (isFA ? "تغییر به تم روشن" : "Switch to light theme")} title={dashboardTheme === "aurora" ? (isFA ? "تم نئونی" : "Neon theme") : (isFA ? "تم روشن" : "Light theme")}><span aria-hidden="true">{dashboardTheme === "aurora" ? "◐" : "☀"}</span><span>{dashboardTheme === "aurora" ? (isFA ? "تم نئونی" : "Neon") : (isFA ? "تم روشن" : "Light")}</span></button>
          <button className="refresh-button" type="button" onClick={() => void refreshStatus()} disabled={refreshing} aria-label={isFA ? "به‌روزرسانی وضعیت" : "Refresh system status"}>
            <span className={refreshing ? "refresh-symbol spinning" : "refresh-symbol"} aria-hidden="true">↻</span>
            <span>{refreshing ? (isFA ? "در حال بررسی" : "Refreshing") : (isFA ? "به‌روزرسانی" : "Refresh")}</span>
          </button>
          <button className="language-toggle" type="button" onClick={() => setLanguage(isFA ? "en" : "fa")} aria-label={isFA ? "Switch to English" : "تغییر زبان به فارسی"}>{isFA ? "EN" : "FA"}</button>
          <div className="admin-chip"><div className="admin-avatar">{admin?.username.slice(0, 1).toUpperCase() ?? "A"}</div><div><strong>{admin?.username}</strong><small>{formatRole(admin?.role, isFA)}</small></div></div>
          <button className="logout-button" type="button" onClick={handleLogout} disabled={busy}>{isFA ? "خروج" : "Sign out"}</button>
        </div>
      </header>

      {logoutError && <div className="dashboard-alert logout-alert" role="alert"><span>{logoutError}</span><button type="button" onClick={() => void handleLogout()} disabled={busy}>{busy ? (isFA ? "در حال خروج..." : "Signing out...") : (isFA ? "تلاش دوباره برای خروج" : "Retry sign out")}</button></div>}
      {statusError && <div className="dashboard-alert" role="alert"><span>{statusError}</span><button type="button" onClick={() => void refreshStatus()} disabled={refreshing}>{isFA ? "تلاش دوباره" : "Try again"}</button></div>}
      {dashboardError && <div className="dashboard-alert" role="alert"><span>{dashboardError}</span><button type="button" onClick={() => void refreshStatus()} disabled={refreshing}>{isFA ? "دریافت دوباره اطلاعات" : "Retry dashboard data"}</button></div>}

      {view === "dashboard" ? (dashboardTheme === "aurora" ? <div className="aurora-dashboard" dir="ltr">
        <section className="aurora-welcome">
          <div><small>PREMIUM VPN MANAGEMENT</small><h2>{isFA ? "سلام، خوش آمدید" : "Welcome back"} <span>✦</span></h2><p>{isFA ? "وضعیت واقعی سرویس‌ها و کاربران شما" : "Your live infrastructure and account overview"}</p></div>
          <div className="aurora-welcome-orb" aria-hidden="true">✦</div>
        </section>
        <section className="aurora-stats">
          <article className="aurora-stat aurora-purple"><div><span>{isFA ? "کل کاربران" : "TOTAL USERS"}</span><i>♙</i></div><strong>{dashboardData ? dashboardData.accounts.total.toLocaleString(isFA ? "fa-IR" : "en-US") : "—"}</strong><small>{isFA ? "حساب‌های ثبت‌شده" : "Registered accounts"}</small></article>
          <article className="aurora-stat aurora-green"><div><span>{isFA ? "کاربران آنلاین" : "ONLINE USERS"}</span><i>⌁</i></div><strong>{dashboardData?.accounts.online == null ? "—" : dashboardData.accounts.online.toLocaleString(isFA ? "fa-IR" : "en-US")}</strong><small>{isFA ? "اتصال‌های فعال" : "Active connections"}</small></article>
          <article className="aurora-stat aurora-orange"><div><span>{isFA ? "کاربران منقضی" : "EXPIRED USERS"}</span><i>◷</i></div><strong>{dashboardData ? dashboardData.accounts.expired.toLocaleString(isFA ? "fa-IR" : "en-US") : "—"}</strong><small>{isFA ? "نیازمند تمدید" : "Need renewal"}</small></article>
          <article className="aurora-stat aurora-blue"><div><span>{isFA ? "کاربران غیرمنقضی" : "NON-EXPIRED USERS"}</span><i>✓</i></div><strong>{dashboardData ? Math.max(0,dashboardData.accounts.total-dashboardData.accounts.expired).toLocaleString(isFA ? "fa-IR" : "en-US") : "—"}</strong><small>{isFA ? "حساب‌های منقضی‌نشده" : "Non-expired accounts"}</small></article>
        </section>
        <section className="aurora-content-grid">
          <article className="aurora-panel aurora-traffic">
            <div className="aurora-panel-head"><div><span>▥</span><h3>{isFA ? "تحلیل ترافیک زنده" : "Live network traffic"}</h3></div><small>{isFA ? "نمونه‌برداری لحظه‌ای" : "LIVE SAMPLING"}</small></div>
            <div className="aurora-traffic-values"><b>{isFA ? "دریافت" : "DOWNLOAD"} <strong>{downloadRate === null ? "—" : formatRate(downloadRate)}</strong></b><b>{isFA ? "ارسال" : "UPLOAD"} <strong>{uploadRate === null ? "—" : formatRate(uploadRate)}</strong></b></div>
            <svg className="aurora-traffic-chart" viewBox="0 0 100 30" preserveAspectRatio="none" role="img" aria-label={isFA ? "نمودار ترافیک زنده" : "Live traffic chart"}>
              <path d="M0 7H100M0 15H100M0 23H100" />
              {trafficHistory.length > 1 ? <><polyline className="aurora-rx" points={chartLine("rx")}/><polyline className="aurora-tx" points={chartLine("tx")}/></> : <text x="50" y="17" textAnchor="middle">{isFA ? "در انتظار نمونه‌های واقعی ترافیک..." : "Waiting for live traffic samples..."}</text>}
            </svg>
            <div className="aurora-chart-legend"><span><i className="rx-dot"/> {isFA ? "دریافت" : "RX"}</span><span><i className="tx-dot"/> {isFA ? "ارسال" : "TX"}</span><b>{totalNetworkBytes === null ? "—" : formatBytes(totalNetworkBytes)} {isFA ? "مجموع ترافیک" : "total transferred"}</b></div>
          </article>
          <article className="aurora-panel aurora-user-status">
            <div className="aurora-panel-head"><div><span>◉</span><h3>{isFA ? "وضعیت کاربران" : "Account status"}</h3></div></div>
            <div className="aurora-donut-wrap"><div className="aurora-donut" style={{background:dashboardData ? `conic-gradient(#21b982 0 ${dashboardData.accounts.total ? Math.max(0,dashboardData.accounts.total-dashboardData.accounts.expired)/dashboardData.accounts.total*100 : 0}%,#f2a94c ${dashboardData.accounts.total ? Math.max(0,dashboardData.accounts.total-dashboardData.accounts.expired)/dashboardData.accounts.total*100 : 0}% 100%)` : "conic-gradient(#dfe4f2 0 100%)"}}/><div><strong>{dashboardData ? dashboardData.accounts.total.toLocaleString(isFA ? "fa-IR" : "en-US") : "—"}</strong><small>{isFA ? "کل حساب‌ها" : "TOTAL"}</small></div></div>
            <div className="aurora-status-legend"><span><i className="good"/> {isFA ? "معتبر" : "Not expired"} <b>{dashboardData ? Math.max(0,dashboardData.accounts.total-dashboardData.accounts.expired) : "—"}</b></span><span><i className="expired"/> {isFA ? "منقضی" : "Expired"} <b>{dashboardData?.accounts.expired ?? "—"}</b></span></div>
          </article>
        </section>
        <section className="aurora-bottom-grid">
          <article className="aurora-panel aurora-server-panel">
            <div className="aurora-panel-head"><div><span>⌖</span><h3>{isFA ? "وضعیت سرور فعلی" : "Current server"}</h3></div><small>{apiHealthy && databaseHealthy ? (isFA ? "عملیاتی" : "OPERATIONAL") : (isFA ? "نیازمند بررسی" : "ATTENTION")}</small></div>
            <div className="aurora-server-summary"><div className="aurora-server-flag">{countryFlag(dashboardData?.telemetry.country_code)}</div><div><strong>{dashboardData?.telemetry.city || dashboardData?.telemetry.country || (isFA ? "موقعیت نامشخص" : "Location unavailable")}</strong><small>{dashboardData?.telemetry.country ?? "—"} · {dashboardData?.telemetry.hostname ?? "—"}</small></div></div>
            <div className="aurora-server-details"><span>{isFA ? "آدرس IP" : "PUBLIC IP"}<b>{dashboardData?.telemetry.public_ip ?? "—"}</b></span><span>{isFA ? "سیستم‌عامل" : "OPERATING SYSTEM"}<b>{dashboardData?.telemetry.os ?? "—"}</b></span><span>{isFA ? "زمان فعالیت" : "UPTIME"}<b>{dashboardData?.telemetry.uptime_seconds !== undefined ? formatUptime(dashboardData.telemetry.uptime_seconds,isFA) : "—"}</b></span><span>CPU<b>{dashboardData ? dashboardData.telemetry.cpu_percent.toFixed(1)+"%" : "—"}</b></span><span>RAM<b>{dashboardData ? formatBytes(dashboardData.telemetry.memory_used_bytes)+" / "+formatBytes(dashboardData.telemetry.memory_total_bytes) : "—"}</b></span><span>DISK<b>{dashboardData ? formatBytes(dashboardData.telemetry.disk_used_bytes)+" / "+formatBytes(dashboardData.telemetry.disk_total_bytes) : "—"}</b></span></div>
          </article>
          <article className="aurora-panel aurora-protocol-panel">
            <div className="aurora-panel-head"><div><span>◇</span><h3>{isFA ? "وضعیت پروتکل‌ها" : "Protocol capabilities"}</h3></div></div>
            <div className="aurora-protocol-list">{(["xray","openvpn","l2tp_ipsec","ikev2","wireguard"] as const).map((key,index)=><div className="aurora-protocol" key={key}><i className={"aurora-protocol-icon p"+index}>{["ϟ","⬡","⌑","◇","◈"][index]}</i><b>{protocolLabels[key]}</b><span className={capabilities[key] ? "supported" : "unavailable"}>{capabilities[key] ? (isFA ? "فعال" : "AVAILABLE") : (isFA ? "غیرفعال" : "UNAVAILABLE")}</span></div>)}</div>
            <p className="aurora-note">{isFA ? "وضعیت از قابلیت‌های گزارش‌شده توسط سرور خوانده می‌شود." : "Status is read from capabilities reported by this server."}</p>
          </article>
        </section>
        <section className="aurora-panel aurora-recent-panel">
          <div className="aurora-panel-head"><div><span>♙</span><h3>{isFA ? "آخرین حساب‌های ثبت‌شده" : "Recent accounts"}</h3></div><small>{accounts.length.toLocaleString(isFA ? "fa-IR" : "en-US")} {isFA ? "حساب" : "ACCOUNTS"}</small></div>
          <div className="aurora-account-table"><div className="aurora-account-row aurora-account-header"><span>{isFA ? "وضعیت" : "STATUS"}</span><span>{isFA ? "نام کاربری" : "USERNAME"}</span><span>{isFA ? "مصرف" : "USED"}</span><span>{isFA ? "سرعت دانلود" : "DOWNLOAD"}</span><span>{isFA ? "سرعت آپلود" : "UPLOAD"}</span></div>
            {accounts.slice().sort((a,b)=>Date.parse(b.updated_at)-Date.parse(a.updated_at)).slice(0,5).map(account=><div className="aurora-account-row" key={account.id}><span className={account.online===true?"is-online":account.online===false?"is-offline":"is-unknown"}>{account.online===true?(isFA?"آنلاین":"Online"):account.online===false?(isFA?"آفلاین":"Offline"):(isFA?"نامشخص":"Unknown")}</span><b title={account.username}>{account.username}</b><span>{formatBytes(account.used_bytes)}</span><span>{formatRate(account.download_bytes_per_second)}</span><span>{formatRate(account.upload_bytes_per_second)}</span></div>)}
            {accounts.length===0 && <div className="aurora-empty">{accountError || (isFA ? "حسابی برای نمایش وجود ندارد." : "No accounts available.")}</div>}
          </div>
        </section>
      </div> : <div className="template-dashboard" dir="ltr">
        
        <div className="template-live template-online"><i className={apiHealthy && databaseHealthy ? "is-live" : "is-offline"}/><b>{apiHealthy && databaseHealthy ? (isFA ? "آنلاین" : "Online") : (isFA ? "نیازمند بررسی" : "Attention")}</b></div>
        <div className="template-admin">{admin?.username ?? "—"}<small>{formatRole(admin?.role,isFA)}</small></div>
        <div className="template-kpi template-kpi-users"><span className="template-kpi-label">{isFA ? "کل اکانت‌ها" : "TOTAL ACCOUNTS"}</span><span className="template-kpi-value">{dashboardData?.accounts.total ?? "—"}</span></div>
        <div className="template-kpi template-kpi-online"><span className="template-kpi-label">{isFA ? "کاربران آنلاین" : "ONLINE USERS"}</span><span className="template-kpi-value">{dashboardData?.accounts.online ?? "—"}</span></div>
        <div className="template-kpi template-kpi-gateways"><span className="template-kpi-label">{isFA ? "ورودی‌های فعال" : "ACTIVE INBOUNDS"}</span><span className="template-kpi-value">{xrayInbounds.filter(item=>item.enabled).length}</span></div>
        <div className="template-kpi template-kpi-traffic"><span className="template-kpi-label">{isFA ? "مجموع ترافیک" : "NETWORK TRAFFIC"}</span><span className="template-kpi-value">{totalNetworkBytes === null ? "—" : formatBytes(totalNetworkBytes)}</span></div>
        <div className="template-server-values">
          <span>{dashboardData?.telemetry.city ?? (isFA ? "نامشخص" : "Unknown")}</span>
          <span>{dashboardData?.telemetry.country ? countryFlag(dashboardData.telemetry.country_code)+" "+dashboardData.telemetry.country : "—"}</span>
          <span>{dashboardData?.telemetry.os ?? "—"}</span>
          <span>{dashboardData?.telemetry.public_ip ?? "—"}</span>
          <span>{dashboardData?.telemetry.uptime_seconds !== undefined ? formatUptime(dashboardData.telemetry.uptime_seconds,isFA) : "—"}</span>
          <span>{dashboardData ? dashboardData.telemetry.cpu_percent.toFixed(1)+"%" : "—"}</span>
          <span>{dashboardData ? formatBytes(dashboardData.telemetry.memory_used_bytes)+" / "+formatBytes(dashboardData.telemetry.memory_total_bytes) : "—"}</span>
          <span>{dashboardData ? formatBytes(dashboardData.telemetry.disk_used_bytes)+" / "+formatBytes(dashboardData.telemetry.disk_total_bytes) : "—"}</span>
        </div>
        <div className="template-server-visual"><strong>{countryFlag(dashboardData?.telemetry.country_code)}</strong><span>{dashboardData?.telemetry.city ?? "—"}</span><b>{dashboardData?.telemetry.hostname ?? "—"}</b></div>
        <div className="template-chart">
          <div className="template-chart-head"><span>{isFA ? "دریافت" : "RX"}: {downloadRate === null ? "—" : formatRate(downloadRate)}</span><span>{isFA ? "ارسال" : "TX"}: {uploadRate === null ? "—" : formatRate(uploadRate)}</span></div>
          <svg viewBox="0 0 100 30" preserveAspectRatio="none" aria-label="Live network traffic">
            {trafficHistory.length > 1 ? <><polyline className="template-rx" points={chartLine("rx")}/><polyline className="template-tx" points={chartLine("tx")}/></> : <text x="50" y="16" textAnchor="middle">{isFA ? "در حال جمع‌آوری داده واقعی..." : "Collecting live samples..."}</text>}
          </svg>
        </div>
        <div className="template-recent"><div className="template-section-label">{isFA ? "آخرین اتصال‌ها" : "RECENT CONNECTIONS"}</div>
          {accounts.slice().sort((a,b)=>Date.parse(b.updated_at)-Date.parse(a.updated_at)).slice(0,5).map(account=><div className="template-recent-row" key={account.id}>
            <span className={account.online===true?"online":account.online===false?"offline":"unknown"}>{account.online===true?"●":account.online===false?"●":"?"}</span>
            <span>—</span>
            <span>{formatBytes(account.used_bytes)}</span>
            <span>{account.online===true||account.online===false?"VLESS":"—"}</span>
            <span className="template-user-cell">
              <b title={account.username}>{account.username}</b>
              <small className="template-live-speed" aria-label={"Live speed: download " + formatRate(account.download_bytes_per_second) + ", upload " + formatRate(account.upload_bytes_per_second)}>
                <span className="live-download">↓ {formatRate(account.download_bytes_per_second)}</span>
                <span className="live-upload">↑ {formatRate(account.upload_bytes_per_second)}</span>
              </small>
            </span>
          </div>)}
          {accounts.length===0 && <div className="template-empty">{accountError || (isFA ? "هنوز اکانتی ثبت نشده است" : "No accounts recorded yet")}</div>}
        </div>
        <div className="template-protocol-dots" aria-label={isFA ? "وضعیت پروتکل‌ها" : "Protocol status"}>
          {(["xray","openvpn","l2tp_ipsec","ikev2","wireguard"] as const).map((key,index)=><span key={key} className={"template-protocol-item "+(capabilities[key]===true?"ready":"not-ready")} title={protocolLabels[key]}><i aria-hidden="true"/><b>{["XR","OV","L2","IK","WG"][index]}</b></span>)}
        </div>
        <div className="template-system-values">
          <div><b>{dashboardData ? dashboardData.telemetry.cpu_percent.toFixed(1)+"%" : "—"}</b><small>{isFA ? "پردازنده" : "CPU"}</small></div>
          <div><b>{dashboardData ? dashboardData.telemetry.memory_percent.toFixed(1)+"%" : "—"}</b><small>{isFA ? "حافظه" : "MEMORY"}</small></div>
          <div><b>{dashboardData ? dashboardData.telemetry.disk_percent.toFixed(1)+"%" : "—"}</b><small>{isFA ? "فضای دیسک" : "DISK"}</small></div>
        </div>
        <div className="template-nav-hitareas">
          <button style={{top:"10.5%",height:"7%"}} aria-label="Dashboard" onClick={()=>setView("dashboard")}/>
          <button style={{top:"18.5%",height:"7%"}} aria-label="Accounts" onClick={()=>{setView("accounts");void loadAccounts();void loadXrayInbounds();}}/>
          <button style={{top:"26%",height:"7%"}} aria-label="Xray inbounds" onClick={()=>{setView("xray");void loadXrayInbounds();}}/>
          <button style={{top:"34%",height:"7%"}} aria-label="Nodes and servers" disabled/>
          <button style={{top:"42%",height:"7%"}} aria-label="Traffic statistics" onClick={()=>void refreshStatus()}/>
          <button style={{top:"50%",height:"7%"}} aria-label="Settings" disabled/>
          <button style={{top:"58%",height:"7%"}} aria-label="Logs" disabled/>
          <button style={{top:"66%",height:"7%"}} aria-label="Sign out" onClick={()=>void handleLogout()}/>
        </div>
        <button className="template-refresh" onClick={()=>void refreshStatus()} aria-label={isFA?"به‌روزرسانی":"Refresh"}>↻</button>
        {dashboardError && <div className="template-error">{dashboardError}</div>}
      </div>) : <section className="xray-management-page">
        <div className="xray-page-heading">
          <div><small>{isFA ? "VLESS · مدیریت ورودی" : "VLESS · INBOUND MANAGEMENT"}</small><h2>{isFA ? "ساخت ورودی جدید" : "Create an inbound"}</h2><p>{isFA ? "هر ورودی پس از اعتبارسنجی هسته، به‌صورت اتمیک اعمال می‌شود." : "Each inbound is validated by Xray and applied atomically with rollback on failure."}</p></div>
          <div className="xray-count"><strong>{xrayInbounds.length}</strong><span>{isFA ? "ورودی فعال در فهرست" : "Configured inbounds"}</span></div>
        </div>
        {xrayError && <div className="dashboard-alert" role="alert">{xrayError}</div>}
        <form className="xray-form pro-panel" onSubmit={handleCreateXrayInbound}>
          <div className="xray-form-grid">
            <label>{isFA ? "نام / Tag" : "Inbound tag"}<input required maxLength={120} value={xrayForm.tag} onChange={event => updateXrayForm("tag",event.target.value)} /></label>
            <label>{isFA ? "پورت" : "Port"}<input required type="number" min="1" max="65535" value={xrayForm.port} onChange={event => updateXrayForm("port",event.target.value)} /></label>
            <label>{isFA ? "امنیت" : "Security"}<select value={xrayForm.security} onChange={event => updateXrayForm("security",event.target.value as XrayForm["security"])}><option value="tls">TLS</option><option value="reality">REALITY</option></select></label>
            <label>{isFA ? "انتقال" : "Transport"}<select value={xrayForm.transport} onChange={event => updateXrayForm("transport",event.target.value as XrayForm["transport"])}><option value="raw">RAW / TCP</option><option value="ws">WebSocket</option><option value="grpc">gRPC</option></select></label>
          </div>
          {xrayForm.security === "tls" ? <div className="xray-form-grid">
            <label>{isFA ? "مسیر گواهی TLS" : "TLS certificate path"}<input required value={xrayForm.certificate} onChange={event => updateXrayForm("certificate",event.target.value)} /></label>
            <label>{isFA ? "مسیر کلید خصوصی TLS" : "TLS private key path"}<input required value={xrayForm.privateKey} onChange={event => updateXrayForm("privateKey",event.target.value)} /></label>
          </div> : <div className="xray-form-grid">
            <label>{isFA ? "مقصد REALITY" : "REALITY destination"}<input required value={xrayForm.realityDest} onChange={event => updateXrayForm("realityDest",event.target.value)} /></label>
            <label>{isFA ? "نام‌های سرور (با کاما)" : "Server names (comma separated)"}<input required value={xrayForm.serverNames} onChange={event => updateXrayForm("serverNames",event.target.value)} /></label>
            <label>{isFA ? "کلید خصوصی REALITY" : "REALITY private key"}<input required type="password" autoComplete="new-password" value={xrayForm.realityKey} onChange={event => updateXrayForm("realityKey",event.target.value)} /></label>
            <label>{isFA ? "Short IDها (با کاما)" : "Short IDs (comma separated)"}<input required value={xrayForm.shortIDs} onChange={event => updateXrayForm("shortIDs",event.target.value)} /></label>
          </div>}
          {xrayForm.transport === "ws" && <div className="xray-form-grid"><label>WebSocket path<input value={xrayForm.path} onChange={event => updateXrayForm("path",event.target.value)} /></label><label>Host header<input value={xrayForm.host} onChange={event => updateXrayForm("host",event.target.value)} /></label></div>}
          {xrayForm.transport === "grpc" && <div className="xray-form-grid"><label>gRPC service name<input value={xrayForm.serviceName} onChange={event => updateXrayForm("serviceName",event.target.value)} /></label></div>}
          <div className="xray-client-fields"><div><small>{isFA ? "اولین کاربر VLESS" : "INITIAL VLESS CLIENT"}</small><strong>{isFA ? "شناسه و برچسب کاربر" : "Client identity"}</strong></div><div className="xray-form-grid"><label>UUID<input required value={xrayForm.clientID} onChange={event => updateXrayForm("clientID",event.target.value)} /></label><label>{isFA ? "شناسه ایمیل / برچسب" : "Email identifier"}<input required value={xrayForm.clientEmail} onChange={event => updateXrayForm("clientEmail",event.target.value)} /></label></div></div>
          <div className="xray-form-actions"><p>{isFA ? "کلید خصوصی REALITY در پایگاه داده به‌صورت متن ساده ذخیره نمی‌شود." : "REALITY private keys are encrypted before being stored in PostgreSQL."}</p><button className="primary-action" type="submit" disabled={xrayBusy}>{xrayBusy ? (isFA ? "در حال اعمال..." : "Applying...") : (isFA ? "اعتبارسنجی و ساخت ورودی" : "Validate & create inbound")}</button></div>
        </form>
        <form className="xray-form pro-panel" onSubmit={handleAddXrayClient}>
          <div className="xray-list-heading"><div><small>{isFA ? "مدیریت کاربران" : "CLIENT LIFECYCLE"}</small><h2>{isFA ? "افزودن کاربر VLESS" : "Add a VLESS client"}</h2></div></div>
          <div className="xray-form-grid">
            <label>{isFA ? "ورودی مقصد" : "Target inbound"}<select required value={xrayClientTarget} onChange={event => setXrayClientTarget(event.target.value)}><option value="">{isFA ? "انتخاب ورودی" : "Select inbound"}</option>{xrayInbounds.map(item => <option key={item.id} value={item.id}>{item.tag} · :{item.port}</option>)}</select></label>
            <label>UUID<input required value={xrayClientID} onChange={event => setXrayClientID(event.target.value)} placeholder="xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx" /></label>
            <label>{isFA ? "شناسه / Email" : "Client label"}<input required maxLength={128} value={xrayClientEmail} onChange={event => setXrayClientEmail(event.target.value)} placeholder="client-name" /></label>
          </div>
          <div className="xray-form-actions"><p>{isFA ? "شناسه UUID را برای هر کاربر یکتا وارد کنید." : "Use a unique UUID for each VLESS client."}</p><button className="primary-action" type="submit" disabled={xrayBusy || !xrayClientTarget}>{isFA ? "افزودن کاربر و اعمال تنظیمات" : "Add client & apply"}</button></div>
        </form>
        <div className="xray-list-heading"><div><small>{isFA ? "پیکربندی ذخیره‌شده" : "PERSISTED CONFIGURATION"}</small><h2>{isFA ? "ورودی‌های موجود" : "Configured inbounds"}</h2></div><button className="refresh-button" type="button" onClick={() => void loadXrayInbounds()}>{isFA ? "بازخوانی" : "Reload"}</button></div>
        <div className="xray-inbound-list">{xrayInbounds.length === 0 ? <div className="xray-empty">{isFA ? "هنوز ورودی Xray ساخته نشده است." : "No Xray inbounds have been created yet."}</div> : xrayInbounds.map(item => <article className="xray-inbound-card" key={item.id}><div className="xray-inbound-symbol">V</div><div className="xray-inbound-info"><strong>{item.tag}</strong><span>{item.security.toUpperCase()} · {item.transport.toUpperCase()} · :{item.port}</span><small>{isFA ? "شناسه" : "ID"}: {item.id}</small><div className="xray-client-list">{item.clients.map(client => <div className="xray-client-row" key={client.id}><span><b>{client.email}</b><small>{client.id}</small></span><button type="button" className="danger-action" disabled={xrayBusy} onClick={() => void handleDeleteXrayClient(item.id,client.id)}>{isFA ? "حذف کاربر" : "Remove client"}</button></div>)}</div></div><button type="button" className="danger-action" disabled={xrayBusy} onClick={() => void handleDeleteXrayInbound(item.id)}>{isFA ? "حذف ورودی" : "Delete inbound"}</button></article>)}</div>
      </section>}
      {view === "accounts" && <section className="xray-management-page">
        <div className="xray-page-heading">
          <div><small>{isFA ? "مدیریت سرویس" : "SERVICE LIFECYCLE"}</small><h2>{isFA ? "ساخت و اتصال اکانت VLESS" : "Create & bind VLESS accounts"}</h2><p>{isFA ? "اکانت‌ها در پایگاه داده ثبت می‌شوند و می‌توان آن‌ها را به یک ورودی فعال Xray متصل کرد." : "Accounts are stored in the database and can be bound to an enabled Xray inbound."}</p></div>
          <div className="xray-count"><strong>{accounts.length}</strong><span>{isFA ? "اکانت ثبت‌شده" : "Service accounts"}</span></div>
        </div>
        {accountError && <div className="dashboard-alert" role="alert">{accountError}</div>}
        <form className="xray-form pro-panel" onSubmit={handleCreateAccount}>
          <div className="xray-list-heading"><div><small>{isFA ? "اکانت جدید" : "NEW SERVICE ACCOUNT"}</small><h2>{isFA ? "ایجاد اکانت" : "Create account"}</h2></div></div>
          <div className="xray-form-grid">
            <label>{isFA ? "نام کاربری" : "Username"}<input required maxLength={255} value={accountUsername} onChange={event => setAccountUsername(event.target.value)} /></label>
            <label>{isFA ? "مدت اعتبار (روز)" : "Validity (days)"}<input required type="number" min="1" max="36500" value={accountDays} onChange={event => setAccountDays(event.target.value)} /></label>
            <label>{isFA ? "حجم (GB؛ صفر = نامحدود)" : "Quota (GB; 0 = unlimited)"}<input required type="number" min="0" step="0.1" value={accountQuotaGB} onChange={event => setAccountQuotaGB(event.target.value)} /></label>
          </div>
          <div className="xray-form-actions"><p>{isFA ? "صفر برای حجم به معنی نامحدود است؛ اجرای محدودیت ترافیک هنوز به آمارگیر واقعی Xray نیاز دارد." : "Zero means unlimited. Quota enforcement still requires the live Xray stats adapter."}</p><button className="primary-action" type="submit" disabled={accountBusy || !accountUsername.trim()}>{accountBusy ? (isFA ? "در حال ثبت..." : "Saving...") : (isFA ? "ایجاد اکانت" : "Create account")}</button></div>
        </form>
        <form className="xray-form pro-panel" onSubmit={handleBindAccount}>
          <div className="xray-list-heading"><div><small>{isFA ? "اتصال به هسته" : "XRAY PROVISIONING"}</small><h2>{isFA ? "اتصال اکانت به ورودی VLESS" : "Bind account to VLESS inbound"}</h2></div></div>
          <div className="xray-form-grid">
            <label>{isFA ? "اکانت" : "Account"}<select required value={bindingAccountID} onChange={event => setBindingAccountID(event.target.value)}><option value="">{isFA ? "انتخاب اکانت" : "Select account"}</option>{accounts.map(item => <option key={item.id} value={item.id}>{item.username} · {item.enabled ? "ON" : "OFF"}</option>)}</select></label>
            <label>{isFA ? "ورودی Xray" : "Xray inbound"}<select required value={bindingInboundID} onChange={event => setBindingInboundID(event.target.value)}><option value="">{isFA ? "انتخاب ورودی" : "Select inbound"}</option>{xrayInbounds.filter(item => item.enabled).map(item => <option key={item.id} value={item.id}>{item.tag} · {item.security.toUpperCase()} · :{item.port}</option>)}</select></label>
          </div>
          <div className="xray-form-actions"><p>{isFA ? "UUID به‌صورت رمزنگاری‌شده ذخیره می‌شود و فقط در پاسخ اتصال جدید نمایش داده می‌شود." : "The UUID is encrypted at rest and returned only when a new binding is created."}</p><button className="primary-action" type="submit" disabled={accountBusy || !bindingAccountID || !bindingInboundID}>{isFA ? "ساخت شناسه و اتصال" : "Generate UUID & bind"}</button></div>
          {issuedClientID && <div className="xray-issued-secret"><strong>{isFA ? "UUID ساخته‌شده — آن را ذخیره کنید" : "Generated UUID — save it now"}</strong><code>{issuedClientID}</code><button type="button" className="refresh-button" onClick={() => { void navigator.clipboard?.writeText(issuedClientID); }}>{isFA ? "کپی UUID" : "Copy UUID"}</button></div>}
        </form>
        <div className="xray-list-heading"><div><small>{isFA ? "فهرست پایگاه داده" : "DATABASE RECORDS"}</small><h2>{isFA ? "اکانت‌های ثبت‌شده" : "Registered accounts"}</h2></div><button className="refresh-button" type="button" onClick={() => void loadAccounts()}>{isFA ? "بازخوانی" : "Reload"}</button></div>
        <div className="xray-inbound-list">{accounts.length === 0 ? <div className="xray-empty">{isFA ? "هنوز اکانتی ثبت نشده است." : "No service accounts yet."}</div> : accounts.map(item => <article className="xray-inbound-card" key={item.id}><div className="xray-inbound-symbol">A</div><div className="xray-inbound-info"><strong>{item.username}</strong><span>{item.enabled ? (isFA ? "فعال" : "Enabled") : (isFA ? "غیرفعال" : "Disabled")} · {item.expires_at ? new Date(item.expires_at).toLocaleString(isFA ? "fa-IR" : "en-US") : (isFA ? "بدون انقضا" : "No expiry")} · <b className={item.online === true ? "session-state is-online" : item.online === false ? "session-state is-offline" : "session-state is-unknown"}>{item.online === true ? (isFA ? "آنلاین" : "Online") : item.online === false ? (isFA ? "آفلاین" : "Offline") : (isFA ? "نامشخص" : "Unknown")}</b></span><small>{isFA ? "مصرف ثبت‌شده" : "Recorded usage"}: {formatBytes(item.used_bytes)} · {isFA ? "سهمیه" : "Quota"}: {item.quota_bytes === null ? (isFA ? "نامحدود" : "Unlimited") : formatBytes(item.quota_bytes)}</small><small className="account-live-speed"><b>LIVE SPEED</b> <span>↓ {formatRate(item.download_bytes_per_second)}</span> <span>↑ {formatRate(item.upload_bytes_per_second)}</span></small><div className="account-actions"><button type="button" className="refresh-button" disabled={accountBusy} onClick={() => void handleRenewAccount(item)}>{isFA ? "تمدید ۳۰ روزه" : "Renew 30 days"}</button><button type="button" className="refresh-button" disabled={accountBusy} onClick={() => void handleToggleAccount(item)}>{item.enabled ? (isFA ? "غیرفعال‌سازی" : "Disable") : (isFA ? "فعال‌سازی" : "Enable")}</button></div></div></article>)}</div>
      </section>}
      <footer className="dashboard-footer">LUXURY PANEL <span>•</span> {isFA ? "نسخه توسعه — قابلیت‌های ناقص فعال نمایش داده نمی‌شوند" : "Development build — incomplete features are never shown as active"}</footer>
    </section>
  </main>;
}
