import { useState, type FormEvent } from 'react'
import { api, ApiError, type Fund, type Wallet } from './api'
import { decimalToMinor, formatMoney } from './money.mjs'

type Attempt = { path: string; key: string; body: Record<string,string> }
type Props = { wallets: Wallet[]; today: string; cyclesStarted: boolean; locked: boolean; refresh: () => Promise<void>; onBusy: (busy: boolean) => void }
const storage = 'wallet.pending-virtual'
const kinds: Record<string,string> = {
  contribution: 'Aporte', release: 'Liberación', transfer: 'Reasignación', rollover: 'Cierre mensual', expense: 'Gasto',
  manual: 'Asignación histórica', reallocation: 'Reasignación histórica', reversal: 'Reversa', income_distribution: 'Distribución',
  cycle_rollover: 'Cierre de ciclo',
}

function Goal({ fund, currency }: { fund: Fund; currency: string }) {
  if (!fund.target_minor) return null
  const target = BigInt(fund.target_minor), balance = BigInt(fund.balance_minor)
  const step = BigInt(fund.milestone_minor || '0')
  const next = step ? (balance / step + 1n) * step : target
  return <p>Meta: {formatMoney(target, currency)}. {balance >= target ? 'Meta alcanzada.' :
    <>Faltan {formatMoney(target - balance, currency)}.{next < target && <> Próximo hito: {formatMoney(next, currency)}.</>}</>}</p>
}

export function VirtualWallet({ wallets, today, cyclesStarted, locked, refresh, onBusy }: Props) {
  const [pending, setPending] = useState<Attempt | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(storage) || 'null') } catch { return null }
  })
  const [currency, setCurrency] = useState(pending?.body.currency ?? 'PEN')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [readFailed, setReadFailed] = useState(false)
  const w = wallets.find(item => item.currency === currency)
  const name = (id: string) => w?.funds.find(f => f.id === id)?.name ?? 'Sin asignar'

  async function reload() {
    try { await refresh(); setReadFailed(false) } catch { setReadFailed(true) }
  }
  async function send(attempt: Attempt, form?: HTMLFormElement) {
    setBusy(true); onBusy(true); setError(''); setNotice('')
    try {
      sessionStorage.setItem(storage, JSON.stringify(attempt))
      setPending(attempt)
      await api(attempt.path, { method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': attempt.key }, body: JSON.stringify(attempt.body) })
      sessionStorage.removeItem(storage); setPending(null)
      form?.reset()
      setNotice(attempt.path === '/funds' ? 'Cuenta virtual creada.' : attempt.path === '/fund-group' ? 'Grupo actualizado.' : 'Distribución registrada.')
      await reload()
    } catch (e) {
      if (e instanceof ApiError && [400,404,409,422].includes(e.status)) {
        sessionStorage.removeItem(storage); setPending(null)
      }
      setError(e instanceof ApiError ? e.message : 'No pudimos confirmar el envío. Reintenta con los mismos datos.')
    } finally { setBusy(false); onBusy(false) }
  }
  function submit(e: FormEvent<HTMLFormElement>, path: string) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const body: Record<string,string> = path === '/fund-group' ? {} : { currency }
    try {
      for (const [key, value] of data) {
        const text = String(value)
        body[key] = key.endsWith('_minor') && text ? decimalToMinor(text) : text
      }
    } catch (err) { setError((err as Error).message); return }
    void send({path, body, key: crypto.randomUUID()}, e.currentTarget)
  }
  const options = <><option value="">Sin asignar</option>{w?.funds.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}</>

  return <section className="card wallet" aria-labelledby="wallet-title" aria-busy={busy}>
    <h2 id="wallet-title">Cuentas virtuales</h2>
    <p>El mismo dinero, organizado por propósito. El patrimonio se cuenta una vez, en las cuentas físicas.</p>
    <fieldset disabled={busy || locked || !!pending || readFailed}>
      <label>Moneda de la billetera<select name="wallet_currency" value={currency} onChange={e => {setCurrency(e.target.value); setError(''); setNotice('')}}>
        <option>PEN</option><option>USD</option>
      </select></label>
      {w && <div key={currency}>
        <p className="wallet-totals">Patrimonio físico: <strong>{formatMoney(w.physical_minor,currency)}</strong> · Sin asignar: <strong>{formatMoney(w.unassigned_minor,currency)}</strong></p>
        {w.funds.map(f => <details key={f.id}><summary>{f.name} · {formatMoney(f.balance_minor,currency)}</summary>
          <p>{f.purpose === 'monthly' ? (cyclesStarted ? 'Gasto del ciclo: el remanente pasa a Sobrante al iniciar otro ciclo.' : 'Mensual legacy: el remanente pasa a Sobrante hasta activar el primer ciclo.') : f.purpose === 'surplus' ? 'Acumula los remanentes de cierres anteriores.' : 'Ahorro continuo.'} {f.group}</p>
          <Goal fund={f} currency={currency} />
          {f.purpose !== 'surplus' && <form autoComplete="off" onSubmit={e => submit(e,'/fund-group')}>
            <input type="hidden" name="fund_id" value={f.id}/>
            <label>Grupo de {f.name}<input name="group" defaultValue={f.group} maxLength={100}/></label>
            <button>Guardar grupo</button>
          </form>}
          <h3>Actividad de {f.name}</h3>
          {!w.history.some(a => a.source === f.id || a.destination === f.id) && <p>Sin actividad.</p>}
          <ul aria-label={`Actividad de ${f.name}`}>{w.history.filter(a => a.source === f.id || a.destination === f.id).reverse().map((a,i) =>
            <li key={i}>{a.date} · {kinds[a.kind] || a.kind} · {formatMoney(a.amount_minor,currency)} · {name(a.source)} → {a.kind === 'expense' ? 'Gasto físico' : name(a.destination)}</li>)}</ul>
        </details>)}
        <details><summary>Abrir cuenta virtual</summary>
          <form onSubmit={e => submit(e,'/funds')} autoComplete="off">
            <label>Nombre virtual<input required name="name" maxLength={100}/></label>
            <div className="form-field"><label htmlFor="virtual-purpose">Propósito</label><select id="virtual-purpose" name="purpose"><option value="saving">Ahorro continuo</option><option value="monthly">{cyclesStarted ? 'Gastos del ciclo' : 'Gastos del mes'}</option></select></div>
            <label>Grupo (opcional)<input name="group" maxLength={100}/></label>
            <label>Meta en {currency} (opcional)<input inputMode="decimal" name="target_minor"/></label>
            <label>Intervalo de hitos (opcional)<input inputMode="decimal" name="milestone_minor"/></label>
            <button>Crear cuenta virtual</button>
          </form>
        </details>
        <details><summary>Distribuir dinero</summary>
          <form onSubmit={e => submit(e,'/allocations')} autoComplete="off">
            <div className="pair"><label>Desde<select name="source">{options}</select></label>
              <label>Hacia<select name="destination">{options}</select></label></div>
            <label>Importe a distribuir ({currency})<input required inputMode="decimal" name="amount_minor"/></label>
            <label>Fecha de distribución<input required type="date" name="effective_date" defaultValue={today} max={today}/></label>
            <button>Registrar distribución</button>
          </form>
        </details>
      </div>}
    </fieldset>
    {error && <p role="alert" className="message error">{error}</p>}
    {pending && !busy && <button onClick={() => send(pending)}>Reintentar envío pendiente ({pending.body.currency})</button>}
    {notice && <p role="status" className="message success">{notice}</p>}
    {readFailed && <div role="alert">La operación está confirmada. Falta actualizar saldos. <button onClick={reload}>Actualizar billetera</button></div>}
  </section>
}
