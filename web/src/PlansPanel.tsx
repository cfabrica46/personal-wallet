import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, ApiError, type Account, type Wallet, type Category, type Planning, type Plan, type PlanInput, type FinancialEvent } from './api'
import { ErrorSummary, FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor, formatMoney } from './money.mjs'

type Attempt = { key: string; path: string; body: object; title: string; planID: string; accountID?: string }
const storageKey = 'wallet.pending-plans'
function pending(): Attempt | null {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
}
const states: Record<string, string> = { pending: 'Pendiente', partial: 'Parcial', completed: 'Completado', cancelled: 'Cancelado' }
const actions: Record<string, string> = { create: 'Creación', edit: 'Edición', payment: 'Pago vinculado', cancel: 'Cancelación del remanente' }
const fields = {
  kind: { id: 'plan-kind', label: 'Tipo de plan' }, currency: { id: 'plan-currency', label: 'Moneda del plan' },
  description: { id: 'plan-description', label: 'Descripción del plan' }, amount_minor: { id: 'plan-amount', label: 'Importe total del plan' },
  date: { id: 'plan-date', label: 'Fecha prevista del plan' }, category_id: { id: 'plan-category', label: 'Categoría prevista' },
  fund_id: { id: 'plan-fund', label: 'Fondo previsto' }, account_id: { id: 'plan-account', label: 'Cuenta prevista' },
  event_id: { id: 'payment-event', label: 'Gasto existente' }, effective_date: { id: 'payment-date', label: 'Fecha del pago' },
}
const paymentFields = {
  ...fields, amount_minor: { id: 'payment-amount', label: 'Importe del pago' },
  account_id: { id: 'payment-account', label: 'Cuenta del pago' },
  category_id: { id: 'payment-category', label: 'Categoría del pago' }, fund_id: { id: 'payment-fund', label: 'Origen del pago' },
  cycle_id: { id: 'payment-cycle', label: 'Ciclo del pago' },
}
const decimal = (n: string) => `${BigInt(n) / 100n}.${(BigInt(n) % 100n).toString().padStart(2, '0')}`
const blank = (today: string): PlanInput => ({ kind: 'commitment', currency: 'PEN', description: '', amount_minor: '', date: today, category_id: '', fund_id: '', account_id: '' })

export function PlansPanel({ accounts, wallets, categories, planning, today, revision, refresh, locked, onBusy }: {
  accounts: Account[]; wallets: Wallet[]; categories: Category[]; planning: Planning; today: string; revision: number
  refresh: () => Promise<void>; locked: boolean; onBusy: (busy: boolean) => void
}) {
  const [plans, setPlans] = useState<Plan[]>([])
  // Keep the observed version with the draft; background refresh cannot silently
  // turn an old edit/payment into an operation on a different plan revision.
  const [selected, setSelected] = useState<Plan | null>(null)
  const [draft, setDraft] = useState(() => blank(today))
  const [amount, setAmount] = useState('')
  const [attempt, setAttempt] = useState(pending)
  const recovery = useRef(attempt)
  const [busy, setBusy] = useState(false)
  const [readWarning, setReadWarning] = useState(false)
  const [confirmedPlanID, setConfirmedPlanID] = useState('')
  const [queryError, setQueryError] = useState('')
  const [success, setSuccess] = useState('')
  const [dirty, setDirty] = useState(false)
  const [editorOpen, setEditorOpen] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [payOpen, setPayOpen] = useState(false)
  const [mode, setMode] = useState('new')
  const [payAccount, setPayAccount] = useState('')
  const [payAmount, setPayAmount] = useState('')
  const [payDate, setPayDate] = useState(today)
  const [payFund, setPayFund] = useState('')
  const [payCategory, setPayCategory] = useState('')
  const [payCycle, setPayCycle] = useState('')
  const [eventID, setEventID] = useState('')
  const [events, setEvents] = useState<FinancialEvent[]>([])
  const [eventError, setEventError] = useState('')
  const [eventReload, setEventReload] = useState(0)
  const [paymentFeedback, setPaymentFeedback] = useState(false)
  const activeFields = paymentFeedback
    ? mode === 'existing' ? { account_id: paymentFields.account_id, event_id: paymentFields.event_id } : paymentFields
    : fields
  const feedback = useFeedback(activeFields, 'plans-errors', 'plans-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1
  const disabled = locked || busy || !!attempt || readWarning
  const open = selected && ['pending', 'partial'].includes(selected.status)
  function context(payment: boolean) {
    if (payment !== paymentFeedback) feedback.clear()
    setPaymentFeedback(payment)
  }
  function restore(value: Attempt, values: Plan[]) {
    const body = value.body as Partial<PlanInput> & { version_id?: string; event_id?: string; movement?: { amount_minor: string; effective_date: string; fund_id: string; category_id: string; cycle_id: string } }
    const p = values.find(p => p.id === value.planID)
    if (p) setSelected({ ...p, version_id: body.version_id || p.version_id })
    if (value.path.endsWith('/payments')) {
      setDraft(p || blank(today)); setAmount(p ? decimal(p.amount_minor) : '')
      setPayOpen(true); setPaymentFeedback(true); setMode(body.event_id ? 'existing' : 'new')
      setPayAccount(value.accountID || body.account_id || ''); setEventID(body.event_id || '')
      if (body.movement) {
        setPayAmount(decimal(body.movement.amount_minor)); setPayDate(body.movement.effective_date)
        setPayFund(body.movement.fund_id); setPayCategory(body.movement.category_id); setPayCycle(body.movement.cycle_id)
      }
    } else if (!value.path.endsWith('/cancel')) {
      setDraft({ ...blank(today), ...body } as PlanInput)
      setAmount(body.amount_minor ? decimal(body.amount_minor) : ''); setEditorOpen(true)
    }
  }
  function pick(p: Plan | null) {
    setSelected(p); setDraft(p ? { ...p } : blank(today)); setAmount(p ? decimal(p.amount_minor) : '')
    setPayFund(p?.fund_id || ''); setPayCategory(p?.category_id || ''); setEventID(''); setPayAmount('')
    setPayAccount(''); setConfirm(false); setDirty(false); feedback.clear(); setPayOpen(false)
  }
  function change<K extends keyof PlanInput>(key: K, value: PlanInput[K]) {
    setDraft(d => ({ ...d, [key]: value })); setDirty(true); feedback.updateError(key)
  }
  useEffect(() => {
    let current = true
    api<Plan[]>('/plans').then(value => { if (current) {
      setPlans(value); setQueryError('')
      if (recovery.current) { restore(recovery.current, value); recovery.current = null }
    } })
      .catch(() => { if (current) setQueryError('No se pudieron consultar los planes. Actualiza la consulta.') })
    return () => { current = false }
  }, [revision])
  useEffect(() => {
    if (!dirty || attempt) return
    const warn = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty, attempt])
  useEffect(() => {
    let current = true
    setEvents([]); setEventError(''); setEventID('')
    if (payAccount && mode === 'existing') api<FinancialEvent[]>(`/accounts/${payAccount}/events`)
      .then(value => { if (current) {
        setEvents(value)
        const restored = (attempt?.body as { event_id?: string } | undefined)?.event_id
        if (restored) setEventID(restored)
      } })
      .catch(() => { if (current) setEventError('No se pudieron consultar los gastos. Reintenta la consulta.') })
    return () => { current = false }
  }, [payAccount, mode, revision, eventReload])
  function working(value: boolean) { setBusy(value); onBusy(value) }
  async function updateRead(id = selected?.id || '', confirmed = false) {
    try {
      await refresh()
      const values = await api<Plan[]>('/plans')
      setPlans(values); setQueryError(''); setReadWarning(false)
      pick(values.find(p => p.id === id) || null)
    } catch {
      if (confirmed) { setReadWarning(true); feedback.focus('plans-read-warning') }
      else { setQueryError('No se pudieron consultar los planes. Reintenta la consulta.'); feedback.focus('plans-query-error') }
    }
  }
  async function send(value: Attempt) {
    feedback.clear(); setSuccess(''); working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(value)); setAttempt(value)
      const result = await api<{ id: string }>(value.path, {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': value.key }, body: JSON.stringify(value.body),
      })
      sessionStorage.removeItem(storageKey); setAttempt(null); setDirty(false); setConfirm(false); setSuccess(value.title)
      setConfirmedPlanID(value.planID || result.id)
      await updateRead(value.planID || result.id, true)
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) {
        sessionStorage.removeItem(storageKey); setAttempt(null); setDirty(true)
      }
      const visibleContext = !value.planID || value.planID === selected?.id
      feedback.failed(!visibleContext && error instanceof ApiError ? new ApiError(error.message, error.status, error.code) : error,
        'No se pudo confirmar el envío. Conservamos los datos y la key; reintenta el mismo envío.')
    } finally { working(false) }
  }
  function save(e: FormEvent) {
    e.preventDefault(); setPaymentFeedback(false); feedback.clear()
    const errors: Record<string, string> = {}
    let units = ''
    try { units = decimalToMinor(amount); if (units === '0') errors.amount_minor = 'El importe debe ser positivo.' } catch (error) { errors.amount_minor = (error as Error).message }
    if (!draft.description.trim()) errors.description = 'Escribe la descripción del plan.'
    if (!draft.date) errors.date = 'Selecciona la fecha prevista.'
    if (Object.keys(errors).length) { feedback.invalid(errors); return }
    const body: PlanInput & { version_id?: string } = {
      kind: draft.kind, currency: draft.currency, description: draft.description, amount_minor: units, date: draft.date,
      category_id: draft.category_id, fund_id: draft.fund_id, account_id: draft.account_id,
    }
    if (selected) body.version_id = selected.version_id
    void send({ key: crypto.randomUUID(), path: selected ? `/plans/${selected.id}` : '/plans', body, planID: selected?.id || '', title: selected ? 'Plan actualizado.' : 'Plan creado.' })
  }
  function pay(e: FormEvent) {
    e.preventDefault(); setPaymentFeedback(true); feedback.clear()
    if (!selected) return
    const errors: Record<string, string> = {}
    let units = ''
    if (!payAccount) errors.account_id = 'Selecciona la cuenta del pago.'
    if (mode === 'existing') { if (!eventID) errors.event_id = 'Selecciona un gasto existente.' }
    else {
      try { units = decimalToMinor(payAmount); if (units === '0') errors.amount_minor = 'El pago debe ser positivo.' } catch (error) { errors.amount_minor = (error as Error).message }
      if (!payDate) errors.effective_date = 'Selecciona la fecha real del pago.'
    }
    if (Object.keys(errors).length) { feedback.invalid(errors); return }
    const body = mode === 'existing' ? { version_id: selected.version_id, event_id: eventID } : {
      version_id: selected.version_id, account_id: payAccount,
      movement: { kind: 'expense', currency: selected.currency, amount_minor: units, effective_date: payDate, fund_id: payFund, category_id: payCategory, cycle_id: payCycle },
    }
    void send({ key: crypto.randomUUID(), path: `/plans/${selected.id}/payments`, body, planID: selected.id, accountID: payAccount, title: mode === 'existing' ? 'Gasto vinculado. No se volvió a descontar dinero.' : 'Pago registrado y vinculado.' })
  }
  function input(field: 'description' | 'date' | 'amount_minor', label: string, value: string, onChange: (value: string) => void, type = 'text') {
    const id = fields[field].id
    return <div className="form-field"><label htmlFor={id}>{label}</label>
      <input id={id} name={field} type={type} autoComplete="off" inputMode={field === 'amount_minor' ? 'decimal' : undefined}
        maxLength={field === 'description' ? 200 : undefined} value={value} onChange={e => onChange(e.target.value)}
        placeholder={field === 'description' ? 'Ej. Servicio demo…' : field === 'amount_minor' ? 'Ej. 100.00…' : undefined}
        aria-invalid={!!feedback.errors[field]} aria-describedby={feedback.errors[field] ? `${id}-error` : undefined} />
      <FieldError id={id} message={feedback.errors[field]} single={single} /></div>
  }
  const linked = new Set(plans.flatMap(p => p.payments.map(v => v.event_id)))
  return <section className="card wallet budgets plans" aria-labelledby="plans-title" aria-busy={busy}>
    <h2 id="plans-title">Compromisos e ingresos esperados</h2>
    <p className="muted">Un plan no cambia saldos ni reserva dinero. Solo el gasto ejecutado afecta tu patrimonio. El cobro de esperados estará disponible en MVP-04.1.</p>
    <button type="button" className="secondary" disabled={locked || busy || !!attempt} onClick={async () => {
      if (dirty && !window.confirm('Actualizar los planes descartará el borrador sin guardar. ¿Quieres continuar?')) return
      working(true); try { await updateRead(selected?.id, readWarning) } finally { working(false) }
    }}>Actualizar planes</button>
    {queryError && <p id="plans-query-error" role="alert" tabIndex={-1} className="message error">{queryError}</p>}
    {plans.length === 0 && !queryError && <p>No hay planes registrados. Crea un compromiso o un ingreso esperado.</p>}
    {plans.length > 0 && <div className="table-scroll" role="region" aria-label="Tabla de planes; desplazamiento horizontal" tabIndex={0}><table aria-label="Planes registrados"><thead><tr><th scope="col">Plan</th><th scope="col">Previsto</th><th scope="col">Ejecutado</th><th scope="col">Pendiente</th><th scope="col">Estado</th></tr></thead>
      <tbody>{plans.map(p => <tr key={p.id}><th scope="row">{p.description}<small>{p.kind === 'commitment' ? 'Compromiso' : 'Ingreso esperado'} · {p.date}</small></th>
        <td>{formatMoney(p.amount_minor, p.currency)}</td><td>{formatMoney(p.executed_minor, p.currency)}</td><td>{formatMoney(p.remaining_minor, p.currency)}</td>
        <td>{states[p.status]}{p.status === 'cancelled' && <small>Cancelado: {formatMoney(p.cancelled_minor, p.currency)}</small>}</td></tr>)}</tbody></table></div>}
    <fieldset disabled={disabled}>
      <div className="form-field"><label htmlFor="plan-selection">Plan a gestionar</label>
        <select id="plan-selection" name="plan_id" autoComplete="off" value={selected?.id || ''} onChange={e => {
          if (dirty && !window.confirm('Hay un borrador sin guardar. ¿Quieres descartarlo y cambiar de plan?')) return
          pick(plans.find(p => p.id === e.target.value) || null); setEditorOpen(true)
        }}><option value="">Crear un plan nuevo</option>{plans.map(p => <option key={p.id} value={p.id}>{p.description} · {p.currency} · {states[p.status]}</option>)}</select>
      </div>
    </fieldset>
    <ErrorSummary id="plans-errors" errors={feedback.errors} fields={activeFields} />
    {(!selected || open) && <details open={editorOpen} onToggle={e => setEditorOpen(e.currentTarget.open)}><summary>{selected ? 'Editar plan' : 'Crear plan'}</summary>
      <form onSubmit={save} noValidate><fieldset disabled={disabled} onFocus={() => context(false)}><legend className="sr-only">Datos previstos</legend>
        <fieldset disabled={!!selected}><div className="pair">
          <SelectField field="kind" fields={fields} value={draft.kind} onChange={v => { change('kind', v); setDraft(d => ({ ...d, category_id: '', fund_id: '', account_id: '' })) }} single={single} error={feedback.errors.kind}><option value="commitment">Compromiso</option><option value="expected_income">Ingreso esperado</option></SelectField>
          <SelectField field="currency" fields={fields} value={draft.currency} onChange={v => { change('currency', v); setDraft(d => ({ ...d, fund_id: '', account_id: '' })) }} single={single} error={feedback.errors.currency}><option>PEN</option><option>USD</option></SelectField>
        </div></fieldset>
        {input('description', 'Descripción del plan', draft.description, v => change('description', v))}
        {input('amount_minor', `Importe total del plan (${draft.currency})`, amount, v => { setAmount(v); setDirty(true); feedback.updateError('amount_minor') })}
        {input('date', 'Fecha prevista del plan', draft.date, v => change('date', v), 'date')}
        {draft.kind === 'commitment' ? <>
          <SelectField field="category_id" fields={fields} value={draft.category_id} onChange={v => change('category_id', v)} single={single} error={feedback.errors.category_id}>
            <option value="">Sin restricción de categoría</option>{categories.filter(c => c.kind === 'expense').map(c => <option disabled={c.archived} key={c.id} value={c.id}>{c.name}{c.archived ? ' · archivada' : ''}</option>)}
          </SelectField>
          <SelectField field="fund_id" fields={fields} value={draft.fund_id} onChange={v => change('fund_id', v)} single={single} error={feedback.errors.fund_id}>
            <option value="">Sin restricción de fondo</option>{wallets.find(w => w.currency === draft.currency)?.funds.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
          </SelectField>
          <p className="field-help">Si indicas categoría o fondo, el gasto debe coincidir. Esto no reserva dinero.</p>
        </> : <SelectField field="account_id" fields={fields} value={draft.account_id} onChange={v => change('account_id', v)} single={single} error={feedback.errors.account_id}>
          <option value="">Sin cuenta prevista</option>{accounts.filter(a => a.currency === draft.currency).map(a => <option key={a.id} value={a.id}>{a.name}</option>)}
        </SelectField>}
        <button type="submit">{busy ? 'Guardando…' : selected ? 'Guardar cambios del plan' : 'Guardar plan'}</button>
      </fieldset></form>
    </details>}
    {selected && <>
      <h3>{selected.description}</h3>
      <p>{states[selected.status]} · Ejecutado: {formatMoney(selected.executed_minor, selected.currency)} · Pendiente: {formatMoney(selected.remaining_minor, selected.currency)}</p>
      {open && selected.kind === 'commitment' && <details open={payOpen} onToggle={e => setPayOpen(e.currentTarget.open)}><summary>Pagar o vincular gasto</summary>
        <form onSubmit={pay} noValidate><fieldset disabled={disabled} onFocus={() => context(true)} onChange={() => setDirty(true)}><legend className="sr-only">Ejecución del compromiso</legend>
          <div className="form-field"><label htmlFor="payment-mode">Modo de pago</label>
            <select id="payment-mode" name="payment_mode" autoComplete="off" value={mode} onChange={e => { setMode(e.target.value); feedback.clear() }}><option value="new">Registrar gasto nuevo</option><option value="existing">Vincular gasto existente</option></select></div>
          <SelectField field="account_id" fields={paymentFields} value={payAccount} onChange={setPayAccount} single={single} error={feedback.errors.account_id}>
            <option value="">Seleccionar cuenta</option>{accounts.filter(a => a.currency === selected.currency).map(a => <option key={a.id} value={a.id}>{a.name}</option>)}
          </SelectField>
          {mode === 'existing' ? <>
            <SelectField field="event_id" fields={paymentFields} value={eventID} onChange={setEventID} single={single} error={feedback.errors.event_id}>
              <option value="">Seleccionar gasto</option>{events.filter(e => e.kind === 'expense' && !linked.has(e.id)).map(e => <option key={e.id} value={e.id}>{e.effective_date} · {formatMoney((-BigInt(e.amount_minor)).toString(), e.currency)} · {e.category_name || 'Sin categoría'} · {e.id}</option>)}
            </SelectField>
            {eventError && <div className="message error" role="alert">{eventError}<button type="button" onClick={() => setEventReload(v => v + 1)}>Reintentar lista de gastos</button></div>}
            <p className="field-help">Se vincula el gasto completo a este único compromiso, sin cambiar saldos, categoría, fondo ni ciclo.</p>
          </> : <>
            <div className="form-field"><label htmlFor="payment-amount">Importe del pago ({selected.currency})</label>
              <input id="payment-amount" name="amount_minor" autoComplete="off" inputMode="decimal" placeholder="Ej. 40.00…" value={payAmount} onChange={e => { setPayAmount(e.target.value); feedback.updateError('amount_minor') }}
                aria-invalid={!!feedback.errors.amount_minor} aria-describedby={feedback.errors.amount_minor ? 'payment-amount-error' : undefined} />
              <FieldError id="payment-amount" message={feedback.errors.amount_minor} single={single} /></div>
            <div className="form-field"><label htmlFor="payment-date">Fecha del pago</label>
              <input id="payment-date" name="effective_date" type="date" autoComplete="off" max={today} value={payDate} onChange={e => setPayDate(e.target.value)}
                aria-invalid={!!feedback.errors.effective_date} aria-describedby={feedback.errors.effective_date ? 'payment-date-error' : undefined} />
              <FieldError id="payment-date" message={feedback.errors.effective_date} single={single} /></div>
            <SelectField field="fund_id" fields={paymentFields} value={payFund} onChange={setPayFund} single={single} error={feedback.errors.fund_id}>
              <option value="">Sin asignar</option>{wallets.find(w => w.currency === selected.currency)?.funds.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
            </SelectField>
            <SelectField field="category_id" fields={paymentFields} value={payCategory} onChange={setPayCategory} single={single} error={feedback.errors.category_id}>
              <option value="">Sin categoría</option>{categories.filter(c => c.kind === 'expense' && !c.archived).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
            </SelectField>
            <SelectField field="cycle_id" fields={paymentFields} value={payCycle} onChange={setPayCycle} single={single} error={feedback.errors.cycle_id}>
              <option value="">Automático</option>{planning.cycles.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
            </SelectField>
          </>}
          <button type="submit">{busy ? 'Confirmando…' : mode === 'existing' ? 'Vincular gasto existente' : 'Registrar pago'}</button>
        </fieldset></form>
      </details>}
      {open && <fieldset disabled={disabled}>
        {confirm ? <div className="message warning" role="alert">Cancelar el remanente de {selected.description}: {formatMoney(selected.remaining_minor, selected.currency)}. Los pagos ejecutados se conservan; no se revierte dinero.
          <button type="button" onClick={() => void send({ key: crypto.randomUUID(), path: `/plans/${selected.id}/cancel`, body: { version_id: selected.version_id }, planID: selected.id, title: 'Remanente cancelado. Los pagos se conservan.' })}>Confirmar cancelación del remanente</button>
          <button type="button" className="secondary" onClick={() => setConfirm(false)}>Conservar plan</button>
        </div> : <button type="button" className="secondary" onClick={() => setConfirm(true)}>Cancelar remanente</button>}
      </fieldset>}
      <details><summary>Historial del plan</summary>
        <ol aria-label="Versiones del plan">{selected.versions.map(v => <li key={v.id}>{actions[v.action]} · {v.description} · {formatMoney(v.amount_minor, v.currency)} · fecha prevista {v.date}<small>Registrado: {v.created_at}; categoría: {categories.find(c => c.id === v.category_id)?.name || v.category_id || 'sin restricción'}; fondo: {wallets.flatMap(w => w.funds).find(f => f.id === v.fund_id)?.name || v.fund_id || 'sin restricción'}; cuenta: {accounts.find(a => a.id === v.account_id)?.name || v.account_id || 'sin cuenta prevista'}</small></li>)}</ol>
        <ul aria-label="Pagos del plan">{selected.payments.map(p => <li key={p.event_id}>{p.effective_date} · {formatMoney(p.amount_minor, selected.currency)} · {accounts.find(a => a.id === p.account_id)?.name || p.account_id}<small>Evento: {p.event_id}; vinculado: {p.created_at}</small></li>)}</ul>
      </details>
    </>}
    <RequestError id="plans-request-error" message={feedback.requestError} />
    {success && <p className="message success" role="status">{success}</p>}
    {attempt && <div className="message warning">Envío pendiente. Conservamos su contenido en esta pestaña.
      <button type="button" disabled={busy || locked} onClick={() => void send(attempt)}>Reintentar plan pendiente</button>
    </div>}
    {readWarning && <div id="plans-read-warning" role="alert" tabIndex={-1} className="message warning">El cambio está guardado. No se pudo actualizar la consulta.
      <button type="button" disabled={busy || locked} onClick={async () => { working(true); try { await updateRead(confirmedPlanID || selected?.id, true) } finally { working(false) } }}>Reintentar consulta de planes</button>
    </div>}
  </section>
}
