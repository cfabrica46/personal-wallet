import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, type Settings, type Account, type FinancialEvent, type Wallet, type Category, type Planning } from './api'
import { VirtualWallet } from './VirtualWallet'
import { AccountForm, TimezoneForm } from './forms'
import { MovementForm } from './MovementForm'
import { BudgetPanel } from './BudgetPanel'
import { PlanningPanel } from './PlanningPanel'
import { PlansPanel } from './PlansPanel'
import { LiquidityPanel } from './LiquidityPanel'
import { TransferPanel } from './TransferPanel'
import { formatMoney } from './money.mjs'
import './style.css'

const eventNames: Record<string, string> = { opening: 'Saldo inicial', income: 'Ingreso', expense: 'Gasto', transfer: 'Transferencia' }

function App() {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [accounts, setAccounts] = useState<Account[]>([])
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [categories, setCategories] = useState<Category[]>([])
  const [revision, setRevision] = useState(0)
  const [planning, setPlanning] = useState<Planning>({ cycles: [], calendar: {id:'', week_start:1, weekend_start:6, weekend_end:0}, periods: [] })
  const [selected, setSelected] = useState<Account | null>(null)
  const [events, setEvents] = useState<FinancialEvent[]>([])
  const [loading, setLoading] = useState(true)
  const [reading, setReading] = useState(false)
  const [openingBusy, setOpeningBusy] = useState(false)
  const [movementBusy, setMovementBusy] = useState(false)
  const [walletBusy, setWalletBusy] = useState(false)
  const locked = reading || openingBusy || movementBusy || walletBusy
  const [loadError, setLoadError] = useState('')
  const [readError, setReadError] = useState('')
  const [readTarget, setReadTarget] = useState<string | undefined>()

  async function refresh(id?: string) {
    const [s, list] = await Promise.all([api<Settings>('/settings'), api<Account[]>('/accounts')])
    setSettings(s); setAccounts(list)
    if (s.timezone) {
      const [walletList, categoryList, planningState] = await Promise.all([
        Promise.all(['PEN','USD'].map(c => api<Wallet>(`/wallet/${c}`))), api<Category[]>('/categories'),
        api<Planning>('/planning'),
      ])
      setWallets(walletList); setCategories(categoryList); setPlanning(planningState)
    }
    if (id) {
      const [account, history] = await Promise.all([api<Account>(`/accounts/${id}`), api<FinancialEvent[]>(`/accounts/${id}/events`)])
      setSelected(account); setEvents(history)
    }
    setRevision(value => value + 1)
  }
  async function initialLoad() {
    setLoading(true); setLoadError('')
    try { await refresh() } catch { setLoadError('No pudimos cargar la aplicación local. Comprueba que el backend está encendido y reintenta.') } finally { setLoading(false) }
  }
  useEffect(() => { void initialLoad() }, [])
  async function selectAccount(id?: string) {
    setReading(true); setReadError(''); setReadTarget(id)
    try { await refresh(id) } catch { setReadError('No pudimos actualizar los datos. Reintenta la consulta; no se ha enviado ninguna operación financiera.') } finally { setReading(false) }
  }

  return <div className="shell">
    <a className="skip-link" href="#main-content">Ir al contenido</a>
    <header><a className="brand" href="/"><span aria-hidden="true">◈</span><span>Personal Wallet</span></a><span className="badge">LOCAL · DEMO SINTÉTICA</span></header>
    <main id="main-content" tabIndex={-1}>
      <div className="heading">
        <div><p className="eyebrow">FINANCIAL TRACKER / 01</p><h1>Tu dinero, con claridad.</h1><p className="muted">Cuentas reales. Saldos registrados. Historia que puedes explicar.</p></div>
        {settings?.timezone && <span className="timezone">{settings.timezone}<br /><small>{settings.today}</small></span>}
      </div>
      <aside className="notice">Demo local. Usa solo datos ficticios. Puedes registrar ingresos, gastos y transferencias; las correcciones y la recuperación de backups siguen pendientes.</aside>
      {loadError && <div role="alert" className="message error">{loadError}<button type="button" onClick={initialLoad}>Reintentar carga</button></div>}
      {loading ? <p role="status">Cargando cuentas…</p> : !settings ? <p>No se pudo conectar con la aplicación local.</p> : !settings.timezone ?
        <TimezoneForm onConfigured={s => {setSettings(s); void selectAccount()}} /> :
        <><VirtualWallet wallets={wallets} today={settings.today || ''} cyclesStarted={planning.cycles.length > 0} refresh={() => refresh(selected?.id)} locked={locked} onBusy={setWalletBusy} />
        <PlanningPanel planning={planning} categories={categories} today={settings.today || ''} revision={revision}
          refresh={() => refresh(selected?.id)} locked={locked} onBusy={setWalletBusy} />
         <BudgetPanel categories={categories} today={settings.today || ''} revision={revision}
           refresh={() => refresh(selected?.id)} locked={locked} onBusy={setWalletBusy} />
          <PlansPanel accounts={accounts} wallets={wallets} categories={categories} planning={planning} today={settings.today || ''} revision={revision}
            refresh={() => refresh(selected?.id)} locked={locked} onBusy={setWalletBusy} />
          <LiquidityPanel revision={revision} locked={locked} onBusy={setWalletBusy} />
          <TransferPanel accounts={accounts} today={settings.today || ''} locked={locked} onBusy={setWalletBusy} refresh={() => refresh(selected?.id)} />
        <div className="grid">
          <section className="card" aria-busy={reading}>
            <div className="section-title"><h2>Cuentas físicas</h2><span className="count">{accounts.length}</span></div>
            {readError && <div role="alert" className="message error">{readError}<button type="button" disabled={locked} onClick={() => selectAccount(readTarget)}>Reintentar consulta</button></div>}
            {accounts.length === 0 ? <div className="empty"><span aria-hidden="true">↗</span><h3>Un comienzo ordenado</h3><p>Crea tu primera cuenta y registra cuánto tenía en la fecha de apertura.</p></div> :
              <div className="accounts">{accounts.map(account => <button type="button" className={`account ${selected?.id === account.id ? 'selected' : ''}`} key={account.id} onClick={() => selectAccount(account.id)} disabled={locked} aria-pressed={selected?.id === account.id}>
                <span><strong>{account.name}</strong><small>{account.currency} · {account.liquidity === 'liquid' ? 'Líquida' : 'Reservada'}</small></span>
                <b>{formatMoney(account.balance_minor, account.currency)}</b>
              </button>)}</div>}
            {selected && <div className="history" id="account-detail">
              <p className="eyebrow">SALDO REGISTRADO</p><h3>{selected.name}</h3>
              <p className="balance">{formatMoney(selected.balance_minor, selected.currency)}</p><h3>Historial</h3>
              <p className="muted">La apertura establece el saldo; no es un ingreso.</p>
              <div className="table-scroll"><table><thead><tr><th scope="col">Evento</th><th scope="col">Fecha efectiva</th><th scope="col">Importe</th></tr></thead>
                  <tbody>{events.map(event => <tr key={event.id}><td>{eventNames[event.kind] ?? event.kind}{event.kind === 'expense' && <small>{event.category_name || 'Sin categoría'}</small>}{event.kind === 'transfer' && <><small>{BigInt(event.amount_minor) < 0n ? 'Hacia' : 'Desde'}: {event.counterparty_name}</small><small>Referencia: {event.id}</small></>}{event.cycle_name && <small>Ciclo: {event.cycle_name}</small>}<small>Registrado: {event.created_at}</small></td><td>{event.effective_date}</td><td>{formatMoney(event.amount_minor, event.currency)}</td></tr>)}</tbody>
               </table></div>
               <fieldset disabled={reading || openingBusy || walletBusy}>
                   <MovementForm key={selected.id} account={selected} funds={wallets.find(w => w.currency === selected.currency)?.funds || []} categories={categories} cycles={planning.cycles} today={settings.today || ''} onRecorded={refresh} onBusy={setMovementBusy} />
               </fieldset>
            </div>}
          </section>
          <fieldset disabled={reading || movementBusy || walletBusy}>
            <AccountForm today={settings.today || ''} onCreated={refresh} onBusy={setOpeningBusy} />
          </fieldset>
        </div></>}
      <footer>Los saldos se muestran por cuenta y moneda. No representan capacidad de gasto planificada.</footer>
    </main>
  </div>
}

createRoot(document.getElementById('root')!).render(<App />)
