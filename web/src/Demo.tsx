import { useEffect, useState } from "react";
import "./demo.css";

const users = [
  {name:"amin-premium",protocol:"VLESS",used:"128.4 GB",limit:"200 GB",speed:"8.42 MB/s",state:"آنلاین",tone:"mint"},
  {name:"gold-user-02",protocol:"WireGuard",used:"64.8 GB",limit:"100 GB",speed:"2.16 MB/s",state:"آنلاین",tone:"violet"},
  {name:"mobile-client",protocol:"OpenVPN",used:"18.2 GB",limit:"50 GB",speed:"—",state:"آفلاین",tone:"amber"},
  {name:"office-link",protocol:"L2TP / IPsec",used:"نامحدود",limit:"نامحدود",speed:"1.08 MB/s",state:"آنلاین",tone:"pink"},
];

export default function Demo() {
  const [now,setNow]=useState(new Date());
  const [active,setActive]=useState("نمای کلی");
  const [mobile,setMobile]=useState(false);
  useEffect(()=>{const t=window.setInterval(()=>setNow(new Date()),1000);return()=>window.clearInterval(t)},[]);
  const time=now.toLocaleTimeString("fa-IR",{hour:"2-digit",minute:"2-digit",second:"2-digit"});
  return <div className="lux-demo" dir="rtl">
    <aside className={mobile?"lux-side open":"lux-side"}>
      <div className="lux-brand"><div className="lux-brand-icon">L<span>✦</span></div><div><b>LUXURY PANEL</b><small>CONTROL CENTER</small></div></div>
      <div className="lux-side-label">مدیریت پنل</div>
      {["نمای کلی","کاربران","پروتکل‌ها","سرورها","آمار ترافیک","گزارش‌ها","تنظیمات"].map((item,i)=><button key={item} className={active===item?"lux-nav selected":"lux-nav"} onClick={()=>{setActive(item);setMobile(false)}}><span>{["◈","♙","⌘","▣","⌁","▤","⚙"][i]}</span>{item}{item==="کاربران"&&<i>۱۲</i>}</button>)}
      <div className="lux-side-bottom"><div className="lux-server-light"><i/> سرور اصلی <b>متصل</b></div><small>نسخه نمایشی · اطلاعات ساختگی</small></div>
    </aside>
    <main className="lux-main">
      <header className="lux-top"><button className="lux-menu" onClick={()=>setMobile(!mobile)}>☰</button><div><small>چهارشنبه، ۲ دی ۱۴۰۵</small><h1>{active==="نمای کلی"?"داشبورد مدیریت":active}</h1></div><div className="lux-top-right"><div className="lux-live"><i/> LIVE <b>{time}</b></div><button className="lux-bell">♧<em/></button><div className="lux-avatar">A</div><div className="lux-admin"><b>مدیر سیستم</b><small>مدیر کل</small></div></div></header>
      <div className="lux-demo-banner"><span>✦</span><div><b>حالت پیش‌نمایش طراحی</b><small>تمام آمار، کاربران و سرعت‌ها نمونه هستند و از سرور واقعی دریافت نمی‌شوند.</small></div><strong>DEMO MODE</strong></div>
      <section className="lux-welcome"><div><small>خوش آمدید، مدیر عزیز 👋</small><h2>همه‌چیز تحت کنترل شماست.</h2><p>وضعیت سرویس‌ها و فعالیت شبکه را در یک نگاه بررسی کنید.</p></div><div className="lux-welcome-orb"><span>LP</span><i/><b/></div></section>
      <section className="lux-stats">
        <article className="lux-stat stat-cyan"><div className="lux-stat-head"><span>کاربران کل</span><i>♙</i></div><strong>۱,۲۸۴</strong><small> <b>↑ ۱۲.۸٪</b> نسبت به ماه قبل</small><div className="lux-mini-bars">{[25,42,33,58,46,72,61,88,69,100,78,92].map((v,i)=><i key={i} style={{height:v+"%"}}/>)}</div></article>
        <article className="lux-stat stat-pink"><div className="lux-stat-head"><span>کاربران آنلاین</span><i>◉</i></div><strong>۳۴۸</strong><small><b>↑ ۸.۲٪</b> اتصال فعال هم‌اکنون</small><div className="lux-stat-glow">348</div></article>
        <article className="lux-stat stat-gold"><div className="lux-stat-head"><span>مصرف ترافیک</span><i>⇅</i></div><strong>۲.۴۸ <small>TB</small></strong><small><b>↑ ۱۸.۴٪</b> مصرف این ماه</small><div className="lux-stat-glow">↗</div></article>
        <article className="lux-stat stat-violet"><div className="lux-stat-head"><span>درآمد این ماه</span><i>♧</i></div><strong>۸۴.۶ <small>میلیون</small></strong><small><b>↑ ۲۴.۱٪</b> نسبت به ماه قبل</small><div className="lux-stat-glow">✧</div></article>
      </section>
      <section className="lux-grid">
        <article className="lux-panel lux-traffic"><div className="lux-panel-title"><div><small>NETWORK ANALYTICS</small><h3>ترافیک لحظه‌ای شبکه</h3></div><div className="lux-period"><button>روزانه</button><button className="chosen">هفتگی</button><button>ماهانه</button></div></div><div className="lux-chart-legend"><span><i className="download"/> دانلود <b>۸۴.۲ MB/s</b></span><span><i className="upload"/> آپلود <b>۲۸.۶ MB/s</b></span></div><div className="lux-chart"><div className="lux-ylabels"><span>۱۰۰</span><span>۷۵</span><span>۵۰</span><span>۲۵</span><span>۰</span></div><svg viewBox="0 0 720 190" preserveAspectRatio="none" role="img" aria-label="نمودار نمونه ترافیک"><defs><linearGradient id="luxFillA" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stopColor="#39e5d0" stopOpacity=".25"/><stop offset="1" stopColor="#39e5d0" stopOpacity="0"/></linearGradient><linearGradient id="luxFillB" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stopColor="#ed62b3" stopOpacity=".18"/><stop offset="1" stopColor="#ed62b3" stopOpacity="0"/></linearGradient></defs>{[20,58,96,134,172].map(y=><path key={y} d={`M0 ${y} H720`} stroke="#ffffff13" strokeDasharray="4 6"/>)}<path d="M0 130 C45 120 50 90 95 102 S150 145 190 96 S250 72 290 90 S345 40 390 67 S450 105 490 60 S550 72 590 42 S650 68 720 25 V190 H0Z" fill="url(#luxFillA)"/><path d="M0 150 C45 145 60 120 95 135 S150 150 190 130 S250 112 290 128 S345 95 390 118 S450 132 490 105 S550 118 590 98 S650 115 720 82 V190 H0Z" fill="url(#luxFillB)"/><path d="M0 130 C45 120 50 90 95 102 S150 145 190 96 S250 72 290 90 S345 40 390 67 S450 105 490 60 S550 72 590 42 S650 68 720 25" fill="none" stroke="#39e5d0" strokeWidth="3" strokeLinecap="round"/><path d="M0 150 C45 145 60 120 95 135 S150 150 190 130 S250 112 290 128 S345 95 390 118 S450 132 490 105 S550 118 590 98 S650 115 720 82" fill="none" stroke="#ed62b3" strokeWidth="2.5" strokeLinecap="round"/></svg></div><div className="lux-xlabels"><span>شنبه</span><span>یکشنبه</span><span>دوشنبه</span><span>سه‌شنبه</span><span>چهارشنبه</span><span>پنجشنبه</span><span>جمعه</span></div></article>
        <article className="lux-panel lux-health"><div className="lux-panel-title"><div><small>SYSTEM OVERVIEW</small><h3>سلامت سرور</h3></div><span className="lux-ok">● پایدار</span></div><div className="lux-gauges"><div className="lux-gauge gauge-cpu"><div><b>۳۸٪</b><small>CPU</small></div></div><div className="lux-gauge gauge-ram"><div><b>۶۴٪</b><small>RAM</small></div></div><div className="lux-gauge gauge-disk"><div><b>۴۲٪</b><small>DISK</small></div></div></div><div className="lux-health-lines"><div><span>آپتایم سرور</span><b>۲۸ روز، ۱۴ ساعت</b></div><div><span>پینگ میانگین</span><b className="green">۲۴ ms</b></div><div><span>موقعیت سرور</span><b>🇩🇪 فرانکفورت</b></div></div></article>
      </section>
      <section className="lux-grid lower-grid"><article className="lux-panel lux-users"><div className="lux-panel-title"><div><small>LIVE CONNECTIONS</small><h3>اتصالات کاربران</h3></div><button className="lux-view-all" onClick={()=>setActive("کاربران")}>مشاهده همه ←</button></div><div className="lux-table-wrap"><table><thead><tr><th>نام کاربری</th><th>پروتکل</th><th>مصرف / حجم</th><th>سرعت لحظه‌ای</th><th>وضعیت</th></tr></thead><tbody>{users.map(u=><tr key={u.name}><td><span className="lux-user-dot">{u.name.slice(0,1).toUpperCase()}</span><b>{u.name}</b></td><td><span className={"lux-proto "+u.tone}>{u.protocol}</span></td><td>{u.used} <small>/ {u.limit}</small></td><td className="lux-speed">↓ {u.speed}</td><td><span className={u.state==="آنلاین"?"lux-online":"lux-offline"}><i/>{u.state}</span></td></tr>)}</tbody></table></div></article><article className="lux-panel lux-protocols"><div className="lux-panel-title"><div><small>PROTOCOL STATUS</small><h3>وضعیت پروتکل‌ها</h3></div><span className="lux-ok">۳ فعال</span></div>{[{n:"VLESS / Xray",p:"۴۴۳",s:"فعال",c:"mint",ic:"V"},{n:"WireGuard",p:"۵۱۸۲۰",s:"فعال",c:"violet",ic:"W"},{n:"OpenVPN",p:"۱۱۹۴",s:"فعال",c:"amber",ic:"O"},{n:"L2TP / IPsec",p:"۱۷۰۱",s:"در انتظار",c:"pink",ic:"L"}].map(p=><div className="lux-protocol-row" key={p.n}><span className={"lux-proto-icon "+p.c}>{p.ic}</span><div><b>{p.n}</b><small>PORT : {p.p}</small></div><span className={p.s==="فعال"?"lux-online":"lux-wait"}><i/>{p.s}</span></div>)}</article></section>
      <footer className="lux-footer">LUXURY PANEL <span>✦</span> طراحی شده برای مدیریت حرفه‌ای شبکه <small>PREVIEW BUILD</small></footer>
    </main>
  </div>;
}
