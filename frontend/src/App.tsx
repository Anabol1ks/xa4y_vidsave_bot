import { useEffect, useMemo, useState } from "react"
import { Activity, ArrowDown, ArrowLeft, ArrowRight, ArrowUpRight, BarChart3, Bot, Check, ChevronDown, ChevronLeft, ChevronRight, CircleAlert, Clock3, Database, Download, ExternalLink, House, Layers, Moon, RefreshCw, Search, Settings2, ShieldCheck, Sun, Users, X } from "lucide-react"
import { Area, AreaChart, Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts"
import * as Dialog from "@radix-ui/react-dialog"
import { Button } from "./components/ui/button"
import { Switch } from "./components/ui/switch"
import { ConfirmDialog } from "./components/ui/confirm-dialog"
import { format, initialSettings, periods, platformNames, rate, series, totals, userCounts, users, type Period, type Platform, type Settings } from "./data"

const tabs = [
 {id:"overview",label:"Обзор",Icon:House},
 {id:"analytics",label:"Аналитика",Icon:BarChart3},
 {id:"people",label:"Люди",Icon:Users},
 {id:"bot",label:"Бот",Icon:Bot},
 {id:"management",label:"Управление",Icon:Settings2}
] as const
type Tab = typeof tabs[number]["id"]
type Theme = "light"|"dark"
type Pending = {title:string;description:string;apply:()=>void}
const getTab=():Tab=>tabs.find(t=>"#"+t.id===window.location.hash)?.id??"overview"
const initialTheme=():Theme=>window.matchMedia("(prefers-color-scheme: light)").matches?"light":"dark"
function PeriodSelect({period,onChange}:{period:Period;onChange:(p:Period)=>void}){
 return <label className="select-wrap"><span className="sr-only">Период</span><select aria-label="Период" value={period} onChange={e=>onChange(e.target.value as Period)}>{Object.entries(periods).map(([v,l])=><option value={v} key={v}>{l}</option>)}</select><ChevronDown size={14} aria-hidden/></label>
}
function Section({title,aside,children}:{title:string;aside?:React.ReactNode;children:React.ReactNode}){
 return <section className="section"><div className="section-heading"><h2>{title}</h2>{aside}</div>{children}</section>
}
function Metric({label,value,detail}:{label:string;value:string;detail?:string}){
 return <div className="metric"><div className="muted">{label}</div><strong>{value}</strong>{detail&&<small>{detail}</small>}</div>
}
function Status({children="Бот работает",kind="success"}:{children?:React.ReactNode;kind?:"success"|"warning"|"danger"|"neutral"}){
 return <span className={"status "+kind}><i aria-hidden/>{children}</span>
}
const names:Record<string,string>={requests:"Запросы",success:"Доставки",errors:"Ошибки"}
function Trend({data,mode="area",metric="requests"}:{data:ReturnType<typeof series>;mode?:"area"|"bar";metric?:"requests"|"success"|"errors"}){
 const common=<><CartesianGrid vertical={false} stroke="var(--line)" strokeDasharray="3 4"/><XAxis dataKey="date" tickLine={false} axisLine={false} tick={{fontSize:11,fill:"var(--muted-fg)"}} minTickGap={18}/><YAxis width={35} tickLine={false} axisLine={false} tick={{fontSize:10,fill:"var(--muted-fg)"}} tickFormatter={v=>v>=1000?(v/1000).toFixed(1)+"к":String(v)}/><Tooltip cursor={{stroke:"var(--line)",fill:"var(--hover)"}} contentStyle={{background:"var(--surface)",border:"1px solid var(--line)",borderRadius:8,fontSize:12,color:"var(--fg)"}} labelStyle={{color:"var(--fg)"}} itemStyle={{color:"var(--fg)"}} formatter={(v)=>[format(Number(v)),names[metric]]}/></>
 return <div className="trend" role="group" aria-label={"График: "+names[metric]}><ResponsiveContainer width="100%" height="100%" minWidth={0}>{mode==="area"?<AreaChart accessibilityLayer data={data} margin={{top:8,right:12,bottom:0,left:0}}>{common}<defs><linearGradient id="pulse-fill" x1="0" x2="0" y1="0" y2="1"><stop offset="0%" stopColor="var(--accent)" stopOpacity={.18}/><stop offset="100%" stopColor="var(--accent)" stopOpacity={.01}/></linearGradient></defs><Area type="linear" dataKey={metric} stroke={metric==="errors"?"var(--danger-fg)":"var(--accent)"} strokeWidth={2} fill="url(#pulse-fill)" isAnimationActive={false} activeDot={{r:4}}/></AreaChart>:<BarChart accessibilityLayer data={data} margin={{top:8,right:12,bottom:0,left:0}}>{common}<Bar dataKey={metric} fill={metric==="errors"?"var(--danger-fg)":"var(--accent)"} radius={[4,4,0,0]} isAnimationActive={false} maxBarSize={38}/></BarChart>}</ResponsiveContainer><span className="sr-only">{data.map(x=>x.date+": "+x[metric]).join("; ")}</span></div>
}
function Ranking({period,onPlatform}:{period:Period;onPlatform?:(p:Platform)=>void}){
 const total=totals(series(period)).requests
 const values=[Math.round(total*.55),Math.round(total*.33),total-Math.round(total*.55)-Math.round(total*.33)]
 return <div className="ranking">{platformNames.map((p,i)=><button key={p} disabled={!onPlatform} className="ranking-row" onClick={()=>onPlatform?.(p)}><span>{p}</span><span className="track"><i style={{width:100*values[i]/total+"%"}}/></span><strong>{format(values[i])}</strong>{onPlatform&&<ChevronRight size={14}/>}</button>)}</div>
}
function Overview({period,goAnalytics,maintenance}:{period:Period;goAnalytics:(p?:Platform)=>void;maintenance:boolean}){
 const data=series(period),n=totals(data),u=userCounts[period]
 return <div className="overview"><div className="row"><Status kind={maintenance?"warning":"success"}>{maintenance?"Технические работы":"Бот работает"}</Status><span className="muted">Демо · обновлено сейчас</span></div>
 <div className="pulse-hero"><span className="muted">Успешные доставки</span><div className="hero-number">{format(n.success)}</div><div className="positive"><ArrowUpRight size={15}/> {period==="7d"?"+12,4% к предыдущим 7 дням":"Демонстрационные показатели"}</div></div>
 <div className="row chart-heading"><h2>Запросы по {period==="24h"?"часам":"периоду"}</h2><strong>{format(n.requests)} всего</strong></div><Trend data={data}/>
 <div className="pulse-minor"><div><span className="muted">Активные</span><strong>{format(u.active)}</strong></div><div><span className="muted">Новые</span><strong>{format(u.new)}</strong></div><div><span className="muted">Успех</span><strong>{rate(n.success,n.requests)}</strong></div></div>
 <Section title="Платформы" aside={<span className="muted">Запросы</span>}><Ranking period={period} onPlatform={goAnalytics}/></Section>
 <button className="text-link" onClick={()=>goAnalytics()}>Подробнее об аналитике <ArrowRight size={15}/></button></div>
}
function Analytics({period,platform,setPlatform}:{period:Period;platform:Platform|"all";setPlatform:(p:Platform|"all")=>void}){
 const [chat,setChat]=useState<"all"|"private"|"group">("all"),[metric,setMetric]=useState<"requests"|"success"|"errors">("requests")
 const data=series(period,platform,chat),n=totals(data)
 const errorLabels=["Видео недоступно","Ошибка загрузчика","Ограничение платформы","Ошибка отправки"]
 const errorCounts=[Math.round(n.errors*.46),Math.round(n.errors*.27),Math.round(n.errors*.16)];errorCounts.push(Math.max(0,n.errors-errorCounts.reduce((a,b)=>a+b,0)))
 return <div className="console"><div className="filters"><label><span>Платформа</span><select aria-label="Платформа" value={platform} onChange={e=>setPlatform(e.target.value as Platform|"all")}><option value="all">Все платформы</option>{platformNames.map(p=><option key={p}>{p}</option>)}</select></label><label><span>Тип чата</span><select aria-label="Тип чата" value={chat} onChange={e=>setChat(e.target.value as typeof chat)}><option value="all">Все чаты</option><option value="private">Личные</option><option value="group">Группы</option></select></label></div>
 <div className="metrics"><Metric label="Запросы" value={format(n.requests)} detail="За выбранный период"/><Metric label="Доставки" value={format(n.success)} detail="Подтверждённые Telegram"/><Metric label="Успешность" value={rate(n.success,n.requests)} detail="От всех запросов"/><Metric label="Ошибки" value={format(n.errors)} detail="Без успешной доставки"/></div>
 <Section title="Динамика"><div className="segmented" aria-label="Метрика графика">{(["requests","success","errors"] as const).map(m=><button key={m} aria-pressed={metric===m} onClick={()=>setMetric(m)}>{names[m]}</button>)}</div><Trend data={data} mode="bar" metric={metric}/></Section>
 <Section title="Способы доставки" aside={<span className="muted">Успешные</span>}><div className="stack"><div style={{width:"42%"}}/><div style={{width:"35%"}}/><div style={{width:"17%"}}/><div style={{width:"6%"}}/></div><div className="list">{["Новая загрузка","Кэш по ссылке","Кэш по SHA256","Общая загрузка"].map((x,i)=><div className="list-row" key={x}><span className="legend"><i style={{opacity:1-i*.22}}/>{x}</span><strong>{format(i===3?n.success-Math.round(n.success*.42)-Math.round(n.success*.35)-Math.round(n.success*.17):Math.round(n.success*[.42,.35,.17][i]))}</strong></div>)}</div></Section>
 <Section title="Причины ошибок" aside={<span className="muted">{format(n.errors)} всего</span>}><div className="list">{errorLabels.map((s,i)=><div key={s} className="list-row"><span>{s}</span><strong>{format(errorCounts[i])}</strong></div>)}</div></Section>
 <Section title="Время доставки" aside={<span className="muted">Демо</span>}><div className="metrics"><Metric label="p50" value="3,4 с" detail="Медиана"/><Metric label="p95" value="9,1 с" detail="95% быстрее"/></div></Section></div>
}
function People({period}:{period:Period}){
 const [query,setQuery]=useState(""),[newOnly,setNewOnly]=useState(false),[page,setPage]=useState(0),[selected,setSelected]=useState<number|null>(null)
 const filtered=useMemo(()=>users.filter(u=>(!newOnly||u.new)&&(!query||String(u.id).includes(query.trim().replace(/^#/,"")))),[query,newOnly])
 const pages=Math.max(1,Math.ceil(filtered.length/8)),current=Math.min(page,pages-1),selectedUser=users.find(u=>u.id===selected)
 return <div className="console"><div className="metrics"><Metric label="Всего с начала учёта" value="1 248"/><Metric label="Новые за период" value={format(userCounts[period].new)}/><Metric label="DAU · 24 ч" value="86"/><Metric label="WAU / MAU" value="342 / 815"/></div>
 <Section title="Пользователи" aside={<span className="muted">38 демо-записей</span>}><div className="search-wrap"><Search size={17}/><input aria-label="Поиск пользователя" placeholder="Поиск по номеру" value={query} onChange={e=>{setQuery(e.target.value);setPage(0)}}/>{query&&<button aria-label="Очистить поиск" onClick={()=>{setQuery("");setPage(0)}}><X size={15}/></button>}</div>
 <div className="segmented people-filter"><button aria-pressed={!newOnly} onClick={()=>{setNewOnly(false);setPage(0)}}>Все</button><button aria-pressed={newOnly} onClick={()=>{setNewOnly(true);setPage(0)}}>Новые</button></div>
 {filtered.length===0?<div className="empty"><Users size={25}/><strong>Ничего не найдено</strong><span>Измени поисковый запрос</span><Button variant="outline" onClick={()=>{setQuery("");setNewOnly(false);setPage(0)}}>Сбросить фильтры</Button></div>:<><div className="list user-list">{filtered.slice(current*8,current*8+8).map(u=><button className="list-row user-row" key={u.id} onClick={()=>setSelected(u.id)}><span className="avatar">#{String(u.id).slice(-2)}</span><span className="user-text"><strong>Пользователь #{u.id}</strong><small>{u.last}{u.new?" · Новый":""}</small></span><span className="user-count"><strong>{u.requests}</strong><small>запросов</small></span><ChevronRight size={15}/></button>)}</div><div className="pagination"><span className="muted">{current*8+1}–{Math.min(current*8+8,filtered.length)} из {filtered.length}</span><Button variant="outline" size="icon" aria-label="Предыдущая страница" disabled={current===0} onClick={()=>setPage(current-1)}><ChevronLeft size={17}/></Button><Button variant="outline" size="icon" aria-label="Следующая страница" disabled={current>=pages-1} onClick={()=>setPage(current+1)}><ChevronRight size={17}/></Button></div></>}
 </Section><Dialog.Root open={selectedUser!==undefined} onOpenChange={v=>{if(!v)setSelected(null)}}><Dialog.Portal><Dialog.Overlay className="detail-backdrop"/>{selectedUser&&<Dialog.Content aria-label="Карточка пользователя" className="detail-sheet" aria-describedby={undefined}><div className="row"><Dialog.Title>Пользователь #{selectedUser.id}</Dialog.Title><Dialog.Close asChild><Button variant="ghost" size="icon" aria-label="Закрыть"><X size={19}/></Button></Dialog.Close></div><div className="metrics"><Metric label="Запросы" value={format(selectedUser.requests)}/><Metric label="Доставки" value={format(selectedUser.success)}/></div><div className="list"><div className="list-row"><span>Первое обращение</span><strong>{selectedUser.first}</strong></div><div className="list-row"><span>Последнее</span><strong>{selectedUser.last}</strong></div><div className="list-row"><span>Основная платформа</span><strong>{selectedUser.platform}</strong></div></div><p className="muted">Обезличенные демонстрационные данные</p></Dialog.Content>}</Dialog.Portal></Dialog.Root></div>
}
function BotScreen({settings}:{settings:Settings}){
 return <div className="console"><div className="row statusbar"><Status kind={settings.maintenance?"warning":"success"}>{settings.maintenance?"Технические работы":"Бот работает"}</Status><span className="muted">Демо · 2 ч 14 мин</span></div>
 <Section title="Очередь сейчас" aside={<span className="muted">0 ожидают</span>}><div className="queue-number">1 <span>/ 3</span></div><div className="workers"><i className="busy"/><i/><i/><span className="muted">1 активный воркер</span></div><div className="metrics"><Metric label="Объединено" value="18"/><Metric label="Отклонено" value="4"/></div></Section>
 <Section title="Состояние загрузчиков" aside={<span className="muted">Последняя попытка</span>}><div className="list">{platformNames.map((p,i)=><div key={p} className="list-row"><span className="user-text"><strong>{p}</strong><small>{i===0?"yt-dlp · fallback": "yt-dlp"} · {i+1} мин назад</small></span><Status kind={settings[p.toLowerCase() as "tiktok"|"instagram"|"youtube"]?"success":"neutral"}>{settings[p.toLowerCase() as "tiktok"|"instagram"|"youtube"]?"Успех":"Выключено"}</Status></div>)}</div></Section>
 <Section title="Сжатие и кэш"><div className="metrics"><Metric label="Сжатие" value={settings.compression?"Вкл.":"Выкл."} detail="12 успешных из 13"/><Metric label="Экономия трафика" value="64%" detail="Демонстрационная"/><Metric label="Ссылки в кэше" value="8 421"/><Metric label="Альбомы" value="214"/></div></Section>
 <Section title="Развёртывания" aside={<span className="muted">История · демо</span>}><div className="list">{[["Stage 12","a3a06f6","09 дек · 01:32"],["Удаление Stage 7","1b7ce5c","09 дек · 01:10"],["Stage 10–11","364c382","08 дек · 22:40"]].map(([n,sha,t])=><div className="list-row" key={sha}><span className="user-text"><strong>{n}</strong><small>{sha} · {t}</small></span><Status>Success</Status></div>)}</div></Section></div>
}
const controls:{key:keyof Settings;label:string;detail:string}[]=[{key:"photos",label:"Фотографии TikTok",detail:"Альбомы и фото-публикации"},{key:"fallback",label:"Резервный загрузчик",detail:"TikTok при технической ошибке"},{key:"compression",label:"Сжатие видео",detail:"Подбор размера для Telegram"},{key:"batch",label:"Несколько ссылок",detail:"До трёх ссылок в сообщении"}]
function Management({settings,change,ask,audit,cacheCount}:{settings:Settings;change:(k:keyof Settings,v:boolean|number,label:string)=>void;ask:(p:Pending)=>void;audit:string[];cacheCount:number}){
 const toggle=(key:keyof Settings,label:string,detail:string)=><div className="setting-row" key={key}><label className="user-text" htmlFor={key}><strong>{label}</strong><small>{detail}</small></label><Switch id={key} aria-label={label} checked={Boolean(settings[key])} onCheckedChange={v=>change(key,v,label)}/></div>
 return <div className="console"><div className="demo-notice"><ShieldCheck size={18}/><div><strong>Безопасный режим прототипа</strong><small>Все действия меняют только демо-данные.</small></div></div>
 <Section title="Доступность бота"><div className="list">{toggle("maintenance","Технические работы","Приостановить новые загрузки")}</div></Section>
 <Section title="Платформы"><div className="list">{platformNames.map(p=>toggle(p.toLowerCase() as keyof Settings,p,"Принимать новые запросы"))}</div></Section>
 <Section title="Функции"><div className="list">{controls.map(c=>toggle(c.key,c.label,c.detail))}<div className="setting-row"><span className="user-text"><strong>Instagram-карусели</strong><small>Stage 11 отложен</small></span><Switch aria-label="Instagram-карусели" checked={false} disabled/></div></div></Section>
 <Section title="Ограничения"><div className="list"><div className="setting-row"><span className="user-text"><strong>Ссылок в сообщении</strong><small>Без превышения лимита очереди</small></span><select aria-label="Ссылок в сообщении" value={settings.batchLimit} onChange={e=>change("batchLimit",Number(e.target.value),"Ссылок в сообщении")}>{[1,2,3].map(n=><option key={n}>{n}</option>)}</select></div><div className="setting-row"><span className="user-text"><strong>Запросов в минуту</strong><small>На одного пользователя</small></span><select aria-label="Запросов в минуту" value={settings.userLimit} onChange={e=>change("userLimit",Number(e.target.value),"Запросов в минуту")}>{[3,5,10].map(n=><option key={n}>{n}</option>)}</select></div></div></Section>
 <Section title="Кэш"><div className="list-row"><span className="user-text"><strong>Демонстрационная запись</strong><small>{cacheCount?"TikTok · #812":"Запись удалена"}</small></span><Button size="sm" variant="outline" disabled={!cacheCount} onClick={()=>ask({title:"Удалить запись кэша?",description:"В прототипе будет удалена только демонстрационная запись. Реальный кэш не изменится.",apply:()=>{}})}>Удалить</Button></div></Section>
 <Section title="Журнал действий" aside={<span className="muted">Только в этой сессии</span>}>{audit.length?<div className="list">{audit.map((entry,i)=><div className="list-row" key={i}><span>{entry}</span><span className="muted">сейчас</span></div>)}</div>:<p className="empty-text">Изменений пока нет</p>}</Section></div>
}
export default function App(){
 const [tab,setTab]=useState<Tab>(getTab),[period,setPeriod]=useState<Period>("7d"),[theme,setTheme]=useState<Theme>(initialTheme),[platform,setPlatform]=useState<Platform|"all">("all")
 const [settings,setSettings]=useState<Settings>(initialSettings),[audit,setAudit]=useState<string[]>([]),[pending,setPending]=useState<Pending|null>(null),[cacheCount,setCacheCount]=useState(1),[toast,setToast]=useState("")
 useEffect(()=>{const f=()=>setTab(getTab());window.addEventListener("hashchange",f);return()=>window.removeEventListener("hashchange",f)},[])
 useEffect(()=>{document.documentElement.dataset.theme=theme;document.documentElement.style.colorScheme=theme},[theme])
 useEffect(()=>{if(toast){const timer=window.setTimeout(()=>setToast(""),2800);return()=>clearTimeout(timer)}},[toast])
 const navigate=(t:Tab)=>{setTab(t);window.location.hash=t;window.scrollTo({top:0,behavior:"instant"})}
 const goAnalytics=(p?:Platform)=>{setPlatform(p??"all");navigate("analytics")}
 const change=(k:keyof Settings,v:boolean|number,label:string)=>{
  const apply=()=>{setSettings(s=>({...s,[k]:v}));setAudit(a=>[label+": "+(typeof v==="boolean"?(v?"включено":"выключено"):v),...a]);setToast("Демо-настройка сохранена")}
  if(k==="maintenance"||(["tiktok","instagram","youtube"].includes(k)&&v===false))setPending({title:label+" — "+(v?"включить?":"выключить?"),description:"Изменение применяется только в прототипе. Реальный бот продолжит работать без изменений.",apply})
  else apply()
 }
 const ask=(p:Pending)=>{setPending({...p,apply:()=>{setCacheCount(0);setAudit(a=>["Демо-запись кэша удалена",...a]);setToast("Демо-запись удалена")}})}
 return <div className="shell"><aside className="desktop-nav"><div className="brand"><div className="brand-mark"><Activity size={21}/></div><div><strong>XA4Y Control</strong><small>Администрирование</small></div></div><nav aria-label="Основная навигация">{tabs.map(({id,label,Icon})=><button key={id} aria-current={tab===id?"page":undefined} onClick={()=>navigate(id)}><Icon size={19}/>{label}</button>)}</nav><div className="sidebar-bottom"><span className="demo-label">Прототип · 13.3</span><small>Без доступа к рабочему боту</small></div></aside>
 <div className="workspace"><header className="topbar"><div className="mobile-brand"><Activity size={20}/><strong>XA4Y Control</strong></div><div className="desktop-title">XA4Y <ChevronRight size={14}/> {tabs.find(t=>t.id===tab)?.label}</div><div className="top-actions"><span className="demo-label">Демо</span><Button variant="ghost" size="icon" aria-label={theme==="dark"?"Светлая тема":"Тёмная тема"} onClick={()=>setTheme(theme==="dark"?"light":"dark")}>{theme==="dark"?<Sun size={19}/>:<Moon size={19}/>}</Button></div></header>
 <main className={"main "+(tab==="overview"?"pulse":"")}><div className="page-heading"><div><h1>{tabs.find(t=>t.id===tab)?.label}</h1>{tab!=="overview"&&<p>{({analytics:"Запросы, доставка и ошибки",people:"Активность аудитории",bot:"Работа сервисов и очереди",management:"Функции и ограничения"} as Record<string,string>)[tab]}</p>}</div>{["overview","analytics","people"].includes(tab)&&<PeriodSelect period={period} onChange={setPeriod}/>}</div>
 {tab==="overview"?<Overview period={period} goAnalytics={goAnalytics} maintenance={settings.maintenance}/>:tab==="analytics"?<Analytics period={period} platform={platform} setPlatform={setPlatform}/>:tab==="people"?<People period={period}/>:tab==="bot"?<BotScreen settings={settings}/>:<Management settings={settings} change={change} ask={ask} audit={audit} cacheCount={cacheCount}/>}
 <footer>XA4Y Control · синтетические данные · Stage 13.3</footer></main></div>
 <nav className="bottom-nav" aria-label="Мобильная навигация">{tabs.map(({id,label,Icon})=><button key={id} aria-current={tab===id?"page":undefined} onClick={()=>navigate(id)}><Icon size={21}/><span>{label}</span></button>)}</nav>
 <ConfirmDialog open={pending!==null} onOpenChange={v=>{if(!v)setPending(null)}} title={pending?.title??""} description={pending?.description??""} onConfirm={()=>{pending?.apply();setPending(null)}}/>
 {toast&&<div className="toast" role="status"><Check size={17}/>{toast}</div>}</div>
}
