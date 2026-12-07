import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { api, ApiError, type AccountInput, type Settings } from './api'
import { decimalToMinor, formatMoney } from './money.mjs'

type Errors = Record<string, string>
type FieldSpec = Record<string, { id: string; label: string }>
const accountFields: FieldSpec = {
  name: { id: 'account-name', label: 'Nombre de cuenta' },
  currency: { id: 'account-currency', label: 'Moneda' },
  kind: { id: 'account-kind', label: 'Tipo' },
  liquidity: { id: 'account-liquidity', label: 'Liquidez' },
  'opening.amount_minor': { id: 'opening-amount', label: 'Saldo inicial' },
  'opening.effective_date': { id: 'opening-date', label: 'Fecha de apertura' },
}
const zoneFields: FieldSpec = { timezone: { id: 'timezone', label: 'Timezone' } }
const pendingKey = 'wallet.pending-opening'
type Attempt = { key: string; body: AccountInput }

function readAttempt(): Attempt | null {
  try { return JSON.parse(sessionStorage.getItem(pendingKey) || 'null') } catch { return null }
}

// Focus is requested only after submission, never on blur or every keystroke.
export function useFeedback(fields: FieldSpec, summaryId: string, requestId: string, busy: boolean) {
  const [errors, setErrors] = useState<Errors>({})
  const [requestError, setRequestError] = useState('')
  const [focusTarget, focus] = useState<string | null>(null)
  useEffect(() => {
    if (busy || !focusTarget) return
    const target = document.getElementById(focusTarget)
    if (target) {
      target.focus({ preventScroll: true })
      ;(target.closest('.form-field') || target).scrollIntoView({ block: 'nearest' })
    }
    focus(null)
  }, [focusTarget, busy])
  function invalid(next: Errors) {
    setErrors(next)
    setRequestError('')
    const keys = Object.keys(next)
    focus(keys.length > 1 ? summaryId : fields[keys[0]].id)
  }
  function requestFailed(message: string) {
    setRequestError(message)
    focus(requestId)
  }
  function failed(error: unknown, fallback: string) {
    if (error instanceof ApiError && error.field && Object.hasOwn(fields, error.field)) {
      const message = error.code === 'name_taken' ? `${error.message} Usa otro nombre.` : error.message
      invalid({ [error.field]: message })
    } else {
      requestFailed(error instanceof ApiError ? error.message : fallback)
    }
  }
  function updateError(field: string, message?: string) {
    setErrors(current => {
      const next = { ...current }
      if (message) next[field] = message
      else delete next[field]
      return next
    })
  }
  function clear() { setErrors({}); setRequestError('') }
  return { errors, requestError, invalid, failed, updateError, clear, focus }
}

export function FieldError({ id, message, single }: { id: string; message?: string; single: boolean }) {
  return message ? <p id={`${id}-error`} className="field-error" role={single ? 'alert' : undefined}>{message}</p> : null
}

export function ErrorSummary({ id, errors, fields }: { id: string; errors: Errors; fields: FieldSpec }) {
  if (Object.keys(errors).length < 2) return null
  return <div id={id} className="message error error-summary" role="alert" tabIndex={-1} aria-labelledby={`${id}-title`}>
    <h3 id={`${id}-title`}>Revisa estos campos</h3>
    <ul>{Object.entries(errors).map(([key, message]) => <li key={key}>
      <a href={`#${fields[key].id}`} onClick={event => {
        event.preventDefault()
        document.getElementById(fields[key].id)?.focus()
      }}>{fields[key].label}: {message}</a>
    </li>)}</ul>
  </div>
}

export function RequestError({ id, message }: { id: string; message: string }) {
  return message ? <div id={id} role="alert" tabIndex={-1} className="message error request-error">{message}</div> : null
}

export function SelectField({ field, fields = accountFields, value, onChange, error, single, children }: {
  field: string; value: string; onChange: (value: string) => void
  fields?: FieldSpec
  error?: string; single: boolean; children: ReactNode
}) {
  const { id, label } = fields[field]
  return <div className="form-field">
    <label htmlFor={id}>{label}</label>
    <div className="select-wrap">
      <select id={id} name={field} value={value} onChange={event => onChange(event.target.value)}
        aria-invalid={!!error} aria-describedby={error ? `${id}-error` : undefined}>
        {children}
      </select>
      <svg className="select-chevron" viewBox="0 0 20 20" aria-hidden="true" focusable="false">
        <path d="m5 8 5 5 5-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </div>
    <FieldError id={id} message={error} single={single} />
  </div>
}

export function TimezoneForm({ onConfigured }: { onConfigured: (settings: Settings) => void }) {
  const [zone, setZone] = useState('')
  const [busy, setBusy] = useState(false)
  const [detected] = useState(() => Intl.DateTimeFormat().resolvedOptions().timeZone || '')
  const feedback = useFeedback(zoneFields, 'timezone-error-summary', 'timezone-request-error', busy)
  const validate = (value: string) => value.trim() ? undefined : 'Escribe una timezone IANA o utiliza la zona detectada.'
  function change(value: string) {
    setZone(value)
    if (feedback.errors.timezone) feedback.updateError('timezone', validate(value))
  }
  async function configure(event: FormEvent) {
    event.preventDefault()
    feedback.clear()
    const error = validate(zone)
    if (error) { feedback.invalid({ timezone: error }); return }
    setBusy(true)
    try {
      const settings = await api<Settings>('/settings', {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ timezone: zone.trim() }),
      })
      onConfigured(settings)
    } catch (error) {
      feedback.failed(error, 'No pudimos confirmar la configuración. Revisa la conexión y vuelve a intentarlo.')
    } finally { setBusy(false) }
  }
  return <section className="card setup">
    <p className="eyebrow">ANTES DE EMPEZAR</p><h2>Configura tu calendario financiero</h2>
    <p>La timezone determina la fecha de hoy. Selecciona explícitamente la zona que quieres utilizar.</p>
    <form noValidate onSubmit={configure} aria-busy={busy}>
      <div className="form-field">
        <label htmlFor="timezone">Timezone</label>
        <input id="timezone" name="timezone" required autoComplete="off" spellCheck={false} disabled={busy}
          value={zone} onChange={event => change(event.target.value)}
          placeholder="Ej. Etc/UTC…" aria-invalid={!!feedback.errors.timezone}
          aria-describedby={`timezone-help${feedback.errors.timezone ? ' timezone-error' : ''}`} />
        <p id="timezone-help" className="field-help">Identificador IANA. Por ejemplo, Etc/UTC.</p>
        <FieldError id="timezone" message={feedback.errors.timezone} single />
      </div>
      {detected && <div className="zone-suggestion">
        <p>Zona detectada: <strong>{detected}</strong></p>
        <button type="button" className="secondary suggestion-action" disabled={busy} onClick={() => change(detected)}>Usar zona detectada</button>
      </div>}
      <button type="submit" disabled={busy}>{busy ? 'Configurando…' : 'Confirmar timezone'}</button>
      <RequestError id="timezone-request-error" message={feedback.requestError} />
    </form>
  </section>
}

export function AccountForm({ today, onCreated, onBusy }: { today: string; onCreated: (id: string) => Promise<void>; onBusy: (busy: boolean) => void }) {
  const [attempt, setAttempt] = useState<Attempt | null>(readAttempt)
  const [name, setName] = useState(attempt?.body.name || '')
  const [currency, setCurrency] = useState(attempt?.body.currency || 'PEN')
  const [kind, setKind] = useState(attempt?.body.kind || 'checking')
  const [liquidity, setLiquidity] = useState(attempt?.body.liquidity || 'liquid')
  const [amount, setAmount] = useState(() => {
    if (!attempt) return ''
    const units = BigInt(attempt.body.opening.amount_minor)
    return `${units / 100n}.${(units % 100n).toString().padStart(2, '0')}`
  })
  const [date, setDate] = useState(attempt?.body.opening.effective_date || today)
  const [phase, setPhase] = useState<'sending' | 'reading' | null>(null)
  const busy = phase !== null
  const [success, setSuccess] = useState('')
  const [createdID, setCreatedID] = useState<string | null>(null)
  const [readWarning, setReadWarning] = useState(false)
  const feedback = useFeedback(accountFields, 'account-error-summary', 'account-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1

  function validate(field: string, value: string): string | undefined {
    if (field === 'name' && !value.trim()) return 'Escribe un nombre para la cuenta.'
    if (field === 'opening.amount_minor') {
      if (!value) return 'Escribe un saldo inicial. Para abrir en cero, escribe 0.'
      try { decimalToMinor(value) } catch (error) { return (error as Error).message }
    }
    if (field === 'opening.effective_date') {
      if (!value) return 'Selecciona la fecha de apertura.'
      if (value > today) return 'La fecha de apertura no puede ser futura.'
    }
  }
  function changed(field: string, value: string, setter: (value: string) => void) {
    setter(value)
    if (feedback.errors[field]) feedback.updateError(field, validate(field, value))
  }
  function blurred(field: string, value: string) {
    // Do not flag empty untouched fields on blur.
    // A server error (e.g. duplicate name) remains until the value changes.
    if (value && !feedback.errors[field]) feedback.updateError(field, validate(field, value))
  }

  async function submit(event?: FormEvent) {
    event?.preventDefault()
    feedback.clear(); setSuccess(''); setReadWarning(false)
    if (!attempt) {
      const errors: Errors = {}
      for (const [field, value] of [['name', name], ['opening.amount_minor', amount], ['opening.effective_date', date]]) {
        const message = validate(field, value)
        if (message) errors[field] = message
      }
      if (Object.keys(errors).length) { feedback.invalid(errors); return }
    }
    setPhase('sending')
    onBusy(true)
    let active = attempt
    try {
      if (!active) {
        active = { key: crypto.randomUUID(), body: { name, currency, kind, liquidity, opening: { amount_minor: decimalToMinor(amount), effective_date: date } } }
        sessionStorage.setItem(pendingKey, JSON.stringify(active)); setAttempt(active)
      }
      const result = await api<{ account_id: string }>('/accounts', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': active.key }, body: JSON.stringify(active.body),
      })
      // From this point creation is confirmed. A failed GET must never be
      // presented as failed creation or trigger another POST.
      setCreatedID(result.account_id)
      setSuccess('Cuenta creada. Saldo inicial registrado.')
      setPhase('reading')
      setAttempt(null); setName(''); setAmount('')
      try { sessionStorage.removeItem(pendingKey) } catch { /* replay remains safe with the same persisted key */ }
      try { await onCreated(result.account_id) } catch {
        setReadWarning(true); feedback.focus('created-read-error')
      }
    } catch (error) {
      if (error instanceof ApiError && [400, 409, 422].includes(error.status)) {
        try { sessionStorage.removeItem(pendingKey) } catch { /* a repeated rejected request is still safe */ }
        setAttempt(null)
      }
      feedback.failed(error, 'No pudimos confirmar el envío. Revisa la conexión. Si hay un intento pendiente, reintenta el mismo envío.')
    } finally { setPhase(null); onBusy(false) }
  }
  async function retryRead() {
    if (!createdID) return
    onBusy(true)
    setPhase('reading')
    try { await onCreated(createdID); setReadWarning(false) } catch {
      setReadWarning(true); feedback.focus('created-read-error')
    } finally { setPhase(null); onBusy(false) }
  }

  return <section className="card account-form">
    <p className="eyebrow">REGISTRO MANUAL</p><h2>Nueva cuenta</h2>
    <p className="muted">Moneda y apertura quedarán en el historial. Todos los campos son obligatorios.</p>
    <form noValidate onSubmit={submit} aria-busy={busy}>
      <ErrorSummary id="account-error-summary" errors={feedback.errors} fields={accountFields} />
      <fieldset disabled={busy || !!attempt}>
        <legend className="sr-only">Datos de la cuenta y saldo inicial</legend>
        <div className="form-field">
          <label htmlFor="account-name">Nombre de cuenta</label>
          <input id="account-name" name="name" required maxLength={100} autoComplete="off"
            placeholder="Ej. Cuenta demo…" value={name}
            onChange={event => changed('name', event.target.value, setName)} onBlur={() => blurred('name', name)}
            aria-invalid={!!feedback.errors.name} aria-describedby={feedback.errors.name ? 'account-name-error' : undefined} />
          <FieldError id="account-name" message={feedback.errors.name} single={single} />
        </div>
        <div className="pair">
          <SelectField field="currency" value={currency} onChange={value => changed('currency', value, setCurrency)} error={feedback.errors.currency} single={single}><option>PEN</option><option>USD</option></SelectField>
          <SelectField field="kind" value={kind} onChange={value => changed('kind', value, setKind)} error={feedback.errors.kind} single={single}>
            <option value="checking">Corriente</option><option value="savings">Ahorro</option><option value="cash">Efectivo</option><option value="other">Otra</option>
          </SelectField>
        </div>
        <SelectField field="liquidity" value={liquidity} onChange={value => changed('liquidity', value, setLiquidity)} error={feedback.errors.liquidity} single={single}>
          <option value="liquid">Líquida</option><option value="reserved">Reservada</option>
        </SelectField>
        <div className="form-field">
          <label htmlFor="opening-amount">Saldo inicial</label>
          <input id="opening-amount" name="opening.amount_minor" required inputMode="decimal" autoComplete="off"
            placeholder="Ej. 2500.00…" value={amount}
            onChange={event => changed('opening.amount_minor', event.target.value, setAmount)} onBlur={() => blurred('opening.amount_minor', amount)}
            aria-invalid={!!feedback.errors['opening.amount_minor']}
            aria-describedby={`amount-help${feedback.errors['opening.amount_minor'] ? ' opening-amount-error' : ''}`} />
          <p id="amount-help" className="field-help">Punto decimal, sin miles. Para abrir en cero, escribe 0.</p>
          <FieldError id="opening-amount" message={feedback.errors['opening.amount_minor']} single={single} />
        </div>
        <div className="form-field">
          <label htmlFor="opening-date">Fecha de apertura</label>
          <input id="opening-date" name="opening.effective_date" type="date" required max={today} value={date}
            onChange={event => changed('opening.effective_date', event.target.value, setDate)}
            aria-invalid={!!feedback.errors['opening.effective_date']} aria-describedby={feedback.errors['opening.effective_date'] ? 'opening-date-error' : undefined} />
          <FieldError id="opening-date" message={feedback.errors['opening.effective_date']} single={single} />
        </div>
        <button type="submit" disabled={busy || !!attempt}>{phase === 'sending' ? 'Guardando…' : phase === 'reading' ? 'Actualizando…' : 'Crear cuenta'}</button>
      </fieldset>
      <RequestError id="account-request-error" message={feedback.requestError} />
      {attempt && <div className="message warning">
        <strong>Intento pendiente: {attempt.body.name}</strong>
        <p>{formatMoney(attempt.body.opening.amount_minor, attempt.body.currency)} · {attempt.body.opening.effective_date}</p>
        <p>El envío está congelado para evitar duplicados. Reintenta el mismo contenido: podría estar confirmado.</p>
        <button type="button" disabled={busy} onClick={() => submit()}>Reintentar mismo envío</button>
      </div>}
      {success && <div role="status" className="message success">{success}</div>}
      {readWarning && <div id="created-read-error" role="alert" tabIndex={-1} className="message warning">
        <p>La cuenta ya está registrada, pero no pudimos actualizar el saldo y el historial. Reintenta la consulta.</p>
        <button type="button" disabled={busy} onClick={retryRead}>Actualizar cuenta creada</button>
      </div>}
    </form>
  </section>
}
