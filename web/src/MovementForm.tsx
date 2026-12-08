import { useState, type FormEvent } from 'react'
import { api, ApiError, type Account, type Fund, type Category, type Cycle } from './api'
import { ErrorSummary, FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor } from './money.mjs'

const fields = {
  kind: { id: 'movement-kind', label: 'Tipo de movimiento' },
  amount_minor: { id: 'movement-amount', label: 'Importe' },
  effective_date: { id: 'movement-date', label: 'Fecha efectiva' },
  category_id: { id: 'movement-category', label: 'Categoría del gasto (opcional)' },
  cycle_id: { id: 'movement-cycle', label: 'Ciclo del movimiento' },
}
type Attempt = {
  key: string
  body: { kind: string; currency: string; amount_minor: string; effective_date: string; fund_id?: string; category_id?: string; cycle_id?: string }
}
type Props = {
  account: Account
  funds: Fund[]
  categories: Category[]
  cycles: Cycle[]
  today: string
  onRecorded: (id: string) => Promise<void>
  onBusy: (busy: boolean) => void
}

export function MovementForm({ account, funds, categories, cycles, today, onRecorded, onBusy }: Props) {
  const storageKey = `wallet.pending-movement.${account.id}`
  const [attempt, setAttempt] = useState<Attempt | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
  })
  const [kind, setKind] = useState(attempt?.body.kind ?? 'expense')
  const [fund, setFund] = useState(attempt?.body.fund_id ?? '')
  const [category, setCategory] = useState(attempt?.body.category_id ?? '')
  const [cycle, setCycle] = useState(attempt?.body.cycle_id ?? '')
  const [amount, setAmount] = useState(() => {
    if (!attempt) return ''
    const units = BigInt(attempt.body.amount_minor)
    return `${units / 100n}.${(units % 100n).toString().padStart(2, '0')}`
  })
  const [date, setDate] = useState(attempt?.body.effective_date ?? today)
  const [busy, setBusy] = useState(false)
  const [confirmed, setConfirmed] = useState('')
  const [readWarning, setReadWarning] = useState(false)
  const feedback = useFeedback(fields, 'movement-summary', 'movement-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1

  function working(value: boolean) {
    setBusy(value)
    onBusy(value)
  }
  function forgetAttempt() {
    setAttempt(null)
    try { sessionStorage.removeItem(storageKey) } catch { /* Stored replay still uses the original key. */ }
  }
  async function refresh() {
    try {
      await onRecorded(account.id)
      setReadWarning(false)
    } catch {
      setReadWarning(true)
      feedback.focus('movement-read-warning')
    }
  }
  async function submit(event: FormEvent) {
    event.preventDefault()
    feedback.clear()
    setConfirmed('')
    let active = attempt
    if (!active) {
      let units = ''
      const errors: Record<string, string> = {}
      try {
        units = decimalToMinor(amount)
        if (units === '0') errors.amount_minor = 'El importe debe ser mayor que cero.'
      } catch (error) { errors.amount_minor = (error as Error).message }
      if (!date || date > today) errors.effective_date = 'Selecciona una fecha efectiva hasta hoy.'
      if (Object.keys(errors).length) { feedback.invalid(errors); return }
      active = { key: crypto.randomUUID(), body: { kind, currency: account.currency, amount_minor: units, effective_date: date, ...(kind === 'expense' && fund ? {fund_id: fund} : {}), ...(kind === 'expense' && category ? {category_id: category} : {}), ...(cycle ? {cycle_id: cycle} : {}) } }
    }
    working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(active))
      setAttempt(active)
      await api(`/accounts/${account.id}/events`, {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': active.key },
        body: JSON.stringify(active.body),
      })
      forgetAttempt()
      setConfirmed(kind === 'income' ? 'Ingreso registrado.' : 'Gasto registrado.')
      setAmount('')
      await refresh()
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) forgetAttempt()
      feedback.failed(error, 'No pudimos confirmar el movimiento. Revisa la conexión y reintenta el mismo envío.')
    } finally { working(false) }
  }

  return <form aria-labelledby="movement-title" noValidate onSubmit={submit} aria-busy={busy}>
    <h3 id="movement-title">Registrar movimiento</h3>
    <p className="muted">Cuenta: {account.name} · {account.currency}</p>
    <ErrorSummary id="movement-summary" errors={feedback.errors} fields={fields} />
    <fieldset disabled={busy || !!attempt || readWarning}>
      <legend className="sr-only">Datos del movimiento</legend>
      <SelectField field="kind" fields={fields} value={kind} onChange={value => { setKind(value); feedback.clear() }}
        error={feedback.errors.kind} single={single}>
        <option value="expense">Gasto</option><option value="income">Ingreso</option>
      </SelectField>
      {cycles.length > 0 && <SelectField field="cycle_id" fields={fields} value={cycle}
        onChange={value => { setCycle(value); feedback.clear() }} error={feedback.errors.cycle_id} single={single}>
        <option value="">Automático según fecha; ciclo activo si es hoy</option>
        {cycles.map(c => <option key={c.id} value={c.id}>{c.name} · {c.start_date}{c.end_date ? ` a ${c.end_date}` : ' · activo'}</option>)}
      </SelectField>}
      {kind === 'expense' && <SelectField field="category_id" fields={fields} value={category}
        onChange={value => { setCategory(value); feedback.clear() }} error={feedback.errors.category_id} single={single}>
        <option value="">Sin categoría</option>
        {categories.filter(c => c.kind === 'expense' && (!c.archived || c.id === category)).map(c =>
          <option key={c.id} value={c.id} disabled={c.archived}>{c.name}{c.archived ? ' (archivada)' : ''}</option>)}
      </SelectField>}
      {kind === 'expense' && <label>Cargar gasto a<select name="fund_id" value={fund} onChange={e => setFund(e.target.value)}>
        <option value="">Sin asignar</option>{funds.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
      </select></label>}
      <div className="form-field">
        <label htmlFor="movement-amount">Importe ({account.currency})</label>
        <input id="movement-amount" name="amount_minor" required inputMode="decimal" autoComplete="off"
          placeholder="Ej. 180.50…" value={amount} onChange={e => { setAmount(e.target.value); feedback.updateError('amount_minor') }}
          aria-invalid={!!feedback.errors.amount_minor} aria-describedby={`movement-hint${feedback.errors.amount_minor ? ' movement-amount-error' : ''}`} />
        <p id="movement-hint" className="field-help">Escribe el importe sin signo. El gasto se resta del saldo.</p>
        <FieldError id="movement-amount" message={feedback.errors.amount_minor} single={single} />
      </div>
      <div className="form-field">
        <label htmlFor="movement-date">Fecha efectiva</label>
        <input id="movement-date" name="effective_date" type="date" required autoComplete="off" value={date} max={today}
          onChange={e => { setDate(e.target.value); feedback.clear() }} aria-invalid={!!feedback.errors.effective_date}
          aria-describedby={feedback.errors.effective_date ? 'movement-date-error' : undefined} />
        <FieldError id="movement-date" message={feedback.errors.effective_date} single={single} />
      </div>
    </fieldset>
    <RequestError id="movement-request-error" message={feedback.requestError} />
    {attempt && !busy && <p className="message warning">Envío pendiente. Los datos se conservan para reintentar sin duplicarlo.</p>}
    <button type="submit" disabled={busy || readWarning}>
      {busy ? 'Actualizando…' : attempt ? 'Reintentar movimiento pendiente' : kind === 'income' ? 'Registrar ingreso' : 'Registrar gasto'}
    </button>
    {confirmed && <p className="message success" role="status">{confirmed}</p>}
    {readWarning && <div id="movement-read-warning" role="alert" tabIndex={-1} className="message warning">
      El movimiento ya está registrado. No se pudo actualizar el saldo y el historial.
      <button type="button" disabled={busy} onClick={async () => { working(true); try { await refresh() } finally { working(false) } }}>
        Actualizar saldo e historial
      </button>
    </div>}
  </form>
}
