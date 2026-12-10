import { useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Account } from './api'
import { ErrorSummary, FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor, formatMoney } from './money.mjs'

const storageKey = 'wallet.pending-transfer'
const fields = {
  source_account_id: { id: 'transfer-source', label: 'Cuenta origen' },
  destination_account_id: { id: 'transfer-destination', label: 'Cuenta destino' },
  amount_minor: { id: 'transfer-amount', label: 'Importe a transferir' },
  effective_date: { id: 'transfer-date', label: 'Fecha de transferencia' },
}
type Body = { source_account_id: string; destination_account_id: string; currency: string; amount_minor: string; effective_date: string }
type Attempt = { key: string; body: Body }
type Props = { accounts: Account[]; today: string; locked: boolean; onBusy: (value: boolean) => void; refresh: () => Promise<void> }

export function TransferPanel({ accounts, today, locked, onBusy, refresh }: Props) {
  const [attempt, setAttempt] = useState<Attempt | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
  })
  const [source, setSource] = useState(attempt?.body.source_account_id || '')
  const [destination, setDestination] = useState(attempt?.body.destination_account_id || '')
  const [amount, setAmount] = useState(() => {
    if (!attempt) return ''
    const n = BigInt(attempt.body.amount_minor)
    return `${n / 100n}.${(n % 100n).toString().padStart(2, '0')}`
  })
  const [date, setDate] = useState(attempt?.body.effective_date || today)
  const [review, setReview] = useState<Body | null>(null)
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [success, setSuccess] = useState('')
  const [readWarning, setReadWarning] = useState(false)
  const feedback = useFeedback(fields, 'transfer-errors', 'transfer-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1
  const from = accounts.find(a => a.id === source)
  const to = accounts.find(a => a.id === destination)
  const frozen = locked || busy || !!attempt || !!review || readWarning
  useEffect(() => {
    if (!dirty && !attempt) return
    const warn = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty, attempt])
  function working(value: boolean) { setBusy(value); onBusy(value) }
  function change() { setDirty(true); setSuccess(''); feedback.clear() }
  function forget() {
    setAttempt(null)
    try { sessionStorage.removeItem(storageKey) } catch { /* No new write is needed to retry a read. */ }
  }
  async function updateRead() {
    try { await refresh(); setReadWarning(false) }
    catch { setReadWarning(true); feedback.focus('transfer-read-warning') }
  }
  function preview(e: FormEvent) {
    e.preventDefault(); feedback.clear(); setSuccess('')
    const errors: Record<string, string> = {}
    if (!from || from.archived) errors.source_account_id = 'Selecciona una cuenta origen activa.'
    if (!to || to.archived) errors.destination_account_id = 'Selecciona una cuenta destino activa.'
    else if (source === destination) errors.destination_account_id = 'Selecciona una cuenta distinta del origen.'
    else if (from && from.currency !== to.currency) errors.destination_account_id = 'Las cuentas deben tener la misma moneda.'
    let units = ''
    try { units = decimalToMinor(amount); if (units === '0') errors.amount_minor = 'El importe debe ser mayor que cero.' }
    catch (error) { errors.amount_minor = (error as Error).message }
    if (!date || date > today) errors.effective_date = 'Selecciona una fecha efectiva hasta hoy.'
    if (Object.keys(errors).length) { feedback.invalid(errors); return }
    setReview({ source_account_id: source, destination_account_id: destination, currency: from!.currency, amount_minor: units, effective_date: date })
    feedback.focus('transfer-review')
  }
  async function send(value: Attempt) {
    feedback.clear(); setSuccess(''); working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(value)); setAttempt(value)
      await api('/transfers', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': value.key },
        body: JSON.stringify(value.body),
      })
      forget(); setReview(null); setDirty(false); setAmount('')
      setSuccess('Transferencia registrada. No se creó un ingreso ni un gasto.')
      await updateRead()
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) {
        forget(); setReview(null); setDirty(true)
      }
      feedback.failed(error, 'No pudimos confirmar la transferencia. Conserva esta pestaña y reintenta el mismo envío.')
    } finally { working(false) }
  }
  const summary = attempt?.body || review
  return <section className="card wallet transfers" aria-labelledby="transfer-title" aria-busy={busy}>
    <h2 id="transfer-title">Transferencias entre cuentas</h2>
    <p className="muted">Registra un traslado ya realizado entre cuentas de la misma moneda. No ejecuta pagos bancarios ni cambia tus fondos virtuales.</p>
    {accounts.filter(a => !a.archived).length < 2 && <p>Para registrar un traslado, crea dos cuentas activas de la misma moneda en «Nueva cuenta».</p>}
    <form noValidate onSubmit={preview}>
      <ErrorSummary id="transfer-errors" errors={feedback.errors} fields={fields} />
      <fieldset disabled={frozen}>
        <legend className="sr-only">Datos de la transferencia</legend>
        <SelectField field="source_account_id" fields={fields} value={source} single={single} error={feedback.errors.source_account_id}
          onChange={value => { setSource(value); setDestination(''); change() }}>
          <option value="">Seleccionar origen</option>
          {accounts.map(a => <option key={a.id} value={a.id} disabled={a.archived}>{a.name} · {a.currency}{a.archived ? ' · archivada' : ''}</option>)}
        </SelectField>
        <SelectField field="destination_account_id" fields={fields} value={destination} single={single} error={feedback.errors.destination_account_id}
          onChange={value => { setDestination(value); change() }}>
          <option value="">Seleccionar destino</option>
          {accounts.filter(a => a.id === destination || (a.id !== source && (!from || a.currency === from.currency))).map(a =>
            <option key={a.id} value={a.id} disabled={a.archived}>{a.name} · {a.currency}{a.archived ? ' · archivada' : ''}</option>)}
        </SelectField>
        <div className="form-field">
          <label htmlFor="transfer-amount">Importe a transferir{from ? ` (${from.currency})` : ''}</label>
          <input id="transfer-amount" name="amount_minor" inputMode="decimal" autoComplete="off" placeholder="Ej. 300.00…" value={amount}
            onChange={e => { setAmount(e.target.value); change() }} aria-invalid={!!feedback.errors.amount_minor}
            aria-describedby={feedback.errors.amount_minor ? 'transfer-amount-error' : undefined} />
          <FieldError id="transfer-amount" message={feedback.errors.amount_minor} single={single} />
        </div>
        <div className="form-field">
          <label htmlFor="transfer-date">Fecha de transferencia</label>
          <input id="transfer-date" name="effective_date" autoComplete="off" type="date" max={today} value={date} onChange={e => { setDate(e.target.value); change() }}
            aria-invalid={!!feedback.errors.effective_date} aria-describedby={feedback.errors.effective_date ? 'transfer-date-error' : undefined} />
          <FieldError id="transfer-date" message={feedback.errors.effective_date} single={single} />
        </div>
      </fieldset>
      {!summary && <button disabled={locked || busy || readWarning}>Revisar transferencia</button>}
      {summary && <div id="transfer-review" className="transfer-review" tabIndex={-1} role="region" aria-label="Resumen de transferencia">
        <h3>{attempt ? 'Transferencia pendiente de confirmar' : 'Revisa el traslado'}</h3>
        <p>Sale de <strong>{from?.name || summary.source_account_id}</strong>: {formatMoney(summary.amount_minor, summary.currency)}</p>
        <p>Entra en <strong>{to?.name || summary.destination_account_id}</strong>: {formatMoney(summary.amount_minor, summary.currency)}</p>
        <p>Fecha efectiva: {summary.effective_date}. El patrimonio y las asignaciones no cambian.</p>
        {from?.liquidity !== to?.liquidity && <p className="message warning">El traslado entre una cuenta líquida y una reservada cambia la liquidez elegible, no el patrimonio.</p>}
        <button type="button" disabled={locked || busy} onClick={() => void send(attempt || { key: crypto.randomUUID(), body: summary })}>
          {busy ? 'Registrando…' : attempt ? 'Reintentar transferencia pendiente' : 'Confirmar transferencia'}
        </button>
        {!attempt && <button type="button" className="secondary" disabled={locked || busy} onClick={() => { setReview(null); feedback.focus('transfer-source') }}>Volver a editar</button>}
        {attempt && <p className="field-help">Se conserva el mismo envío para evitar duplicados. No cierres la pestaña ni borres su almacenamiento antes de resolverlo.</p>}
      </div>}
      <RequestError id="transfer-request-error" message={feedback.requestError} />
      {success && <p className="message success" role="status">{success}</p>}
      {readWarning && <div id="transfer-read-warning" tabIndex={-1} role="alert" className="message warning">
        La transferencia ya está registrada. No se pudieron actualizar los saldos y el historial.
        <button type="button" disabled={locked || busy} onClick={async () => { working(true); try { await updateRead() } finally { working(false) } }}>Reintentar consulta de transferencia</button>
      </div>}
    </form>
  </section>
}
