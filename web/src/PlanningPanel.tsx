import { useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Category, type Planning, type PeriodReport } from './api'
import { ErrorSummary, FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor, formatMoney } from './money.mjs'

type Attempt = { key: string; path: string; body: Record<string, string | number>; title: string }
const storageKey = 'wallet.pending-planning'
const days = ['Domingo', 'Lunes', 'Martes', 'Miércoles', 'Jueves', 'Viernes', 'Sábado']
const kinds: Record<string, string> = { cycle: 'Ciclo completo', weekly: 'Semana', weekend: 'Fin de semana' }
const fields = {
  name: { id: 'cycle-name', label: 'Nombre del nuevo ciclo' },
  cycle_id: { id: 'planning-cycle', label: 'Ciclo a consultar' },
  currency: { id: 'planning-currency', label: 'Moneda del control' },
  kind: { id: 'planning-kind', label: 'Tipo de control' },
  reference_date: { id: 'planning-date', label: 'Fecha de referencia del control' },
  category_id: { id: 'planning-category', label: 'Categoría del control' },
  amount_minor: { id: 'planning-amount', label: 'Límite del control' },
}
function pending(): Attempt | null {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
}
export function PlanningPanel({ planning, categories, today, revision, refresh, locked, onBusy }: {
  planning: Planning; categories: Category[]; today: string; revision: number
  refresh: () => Promise<void>; locked: boolean; onBusy: (busy: boolean) => void
}) {
  const [attempt, setAttempt] = useState(pending)
  const [name, setName] = useState(String(attempt?.body.name ?? ''))
  const [cycleID, setCycleID] = useState(String(attempt?.body.cycle_id ?? ''))
  const activeCycle = planning.cycles.at(-1)
  const selectedCycle = cycleID || activeCycle?.id || ''
  const [currency, setCurrency] = useState(String(attempt?.body.currency ?? 'PEN'))
  const [kind, setKind] = useState(String(attempt?.body.kind ?? 'cycle'))
  const [date, setDate] = useState(String(attempt?.body.reference_date ?? today))
  const [periodID, setPeriodID] = useState(String(attempt?.body.period_id ?? ''))
  const [categoryID, setCategoryID] = useState(String(attempt?.body.category_id ?? ''))
  const [amount, setAmount] = useState(() => {
    const value = attempt?.body.amount_minor
    if (!value) return ''
    const n = BigInt(String(value))
    return `${n / 100n}.${(n % 100n).toString().padStart(2, '0')}`
  })
  const [calendarDraft, setCalendarDraft] = useState({
    week_start: Number(attempt?.body.week_start ?? planning.calendar.week_start),
    weekend_start: Number(attempt?.body.weekend_start ?? planning.calendar.weekend_start),
    weekend_end: Number(attempt?.body.weekend_end ?? planning.calendar.weekend_end),
  })
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [readWarning, setReadWarning] = useState(false)
  const [success, setSuccess] = useState('')
  const [report, setReport] = useState<PeriodReport | null>(null)
  const [queryError, setQueryError] = useState('')
  const [reload, setReload] = useState(0)
  const [limitOpen, setLimitOpen] = useState(attempt?.path === '/planning/budgets')
  const [cycleOpen, setCycleOpen] = useState(attempt?.path === '/cycles')
  const [calendarOpen, setCalendarOpen] = useState(attempt?.path === '/planning/calendar')
  const feedback = useFeedback(fields, 'planning-errors', 'planning-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1
  const disabled = locked || busy || !!attempt || readWarning
  const query = { cycle_id: selectedCycle, currency, kind, reference_date: date, calendar_id: planning.calendar.id, ...(periodID ? { period_id: periodID } : {}) }
  const path = `/planning/budgets?${new URLSearchParams(query)}`
  useEffect(() => {
    let current = true
    setReport(null); setQueryError('')
    if (selectedCycle) api<PeriodReport>(path).then(value => { if (current) setReport(value) })
      .catch(error => { if (current) setQueryError(error instanceof ApiError ? error.message : 'No se pudo consultar el control. Reintenta la consulta.') })
    return () => { current = false }
  }, [path, selectedCycle, revision, reload])
  function working(value: boolean) { setBusy(value); onBusy(value) }
  function forget() { setAttempt(null); sessionStorage.removeItem(storageKey) }
  async function updateRead() {
    try { await refresh(); setReload(v => v + 1); setReadWarning(false) }
    catch { setReadWarning(true); feedback.focus('planning-read-warning') }
  }
  async function send(value: Attempt) {
    feedback.clear(); setSuccess(''); working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(value)); setAttempt(value)
      const result = await api<{ id: string }>(value.path, {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': value.key }, body: JSON.stringify(value.body),
      })
      forget(); setSuccess(value.title); setConfirm(false)
      if (value.path === '/cycles') { setCycleID(result.id); setPeriodID(''); setName(''); setKind('cycle') }
      if (value.path === '/planning/budgets') setAmount('')
      await updateRead()
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) forget()
      feedback.failed(error, 'No se pudo confirmar el envío. Conservamos la key y los datos para reintentar sin duplicarlo.')
    } finally { working(false) }
  }
  function startCycle(event: FormEvent) {
    event.preventDefault(); feedback.clear()
    if (!name.trim()) { feedback.invalid({ name: 'Escribe el nombre del nuevo ciclo.' }); return }
    if (!confirm) { setConfirm(true); return }
    void send({ key: crypto.randomUUID(), path: '/cycles', body: { name, previous_id: activeCycle?.id ?? '' }, title: 'Ciclo iniciado.' })
  }
  function saveBudget(event: FormEvent) {
    event.preventDefault(); feedback.clear()
    const errors: Record<string, string> = {}
    let units = ''
    try { units = decimalToMinor(amount); if (units === '0') errors.amount_minor = 'El límite debe ser positivo.' }
    catch (error) { errors.amount_minor = (error as Error).message }
    if (!categoryID) errors.category_id = 'Selecciona una categoría.'
    if (Object.keys(errors).length) { feedback.invalid(errors); return }
    if (!report) { feedback.failed(new Error(), 'Consulta un intervalo válido antes de guardar.'); return }
    void send({ key: crypto.randomUUID(), path: '/planning/budgets', body: { ...query, category_id: categoryID, amount_minor: units }, title: 'Límite del control guardado.' })
  }
  return <section className="card wallet budgets" aria-labelledby="planning-title" aria-busy={busy}>
    <h2 id="planning-title">Ciclos y controles de gasto</h2>
    <p>{activeCycle ? <>Ciclo activo: <strong>{activeCycle.name}</strong> · desde {activeCycle.start_date}</> : 'Aún no hay un ciclo presupuestario.'}</p>
    <p className="muted">Recibir un ingreso o cambiar de mes no abre otro ciclo. La fecha real del gasto se conserva.</p>
    <button type="button" className="secondary" disabled={locked || busy} onClick={async () => {
      working(true); setConfirm(false); try { await updateRead() } finally { working(false) }
    }}>Actualizar planificación</button>
    {!activeCycle && <p className="message warning">La primera apertura conserva saldos y cierres calendario anteriores. Desde entonces los fondos de gasto solo cierran al iniciar otro ciclo.</p>}
    <ErrorSummary id="planning-errors" errors={feedback.errors} fields={fields} />
    <details open={cycleOpen} onToggle={e => setCycleOpen(e.currentTarget.open)}>
      <summary>Iniciar un nuevo ciclo</summary>
      <form onSubmit={startCycle} noValidate>
        <fieldset disabled={disabled}><legend className="sr-only">Apertura del ciclo</legend>
          <div className="form-field"><label htmlFor="cycle-name">Nombre del nuevo ciclo</label>
            <input id="cycle-name" name="name" autoComplete="off" maxLength={100} placeholder="Ej. Marzo demo…" value={name}
              onChange={e => { setName(e.target.value); setConfirm(false); feedback.updateError('name') }}
              aria-invalid={!!feedback.errors.name} aria-describedby={feedback.errors.name ? 'cycle-name-error' : undefined} />
            <FieldError id="cycle-name" message={feedback.errors.name} single={single} />
          </div>
          {confirm && <div className="message warning" role="alert">
            Se iniciará {name} hoy, {today}.{activeCycle && <> Se cerrará {activeCycle.name} y su restante de fondos de gasto pasará a Sobrante, en PEN y USD. Los ahorros no cambian.</>}
            {' '}Los movimientos anteriores conservan su ciclo. Las conversiones y asignaciones se hacen después; no se ejecutan aquí.
            <button type="button" className="secondary" onClick={() => setConfirm(false)}>Cancelar apertura</button>
          </div>}
          <button type="submit">{confirm ? 'Confirmar inicio de ciclo' : 'Iniciar ciclo'}</button>
        </fieldset>
      </form>
    </details>
    {selectedCycle && <>
      <fieldset disabled={disabled}><legend className="sr-only">Seleccionar control</legend>
        <SelectField field="cycle_id" fields={fields} value={selectedCycle} onChange={value => { setCycleID(value); setPeriodID(''); feedback.clear() }} error={feedback.errors.cycle_id} single={single}>
          {planning.cycles.map(c => <option key={c.id} value={c.id}>{c.name}{c.end_date ? ' · cerrado' : ' · activo'}</option>)}
        </SelectField>
        <div className="pair">
          <SelectField field="currency" fields={fields} value={currency} onChange={value => { setCurrency(value); setPeriodID('') }} error={feedback.errors.currency} single={single}><option>PEN</option><option>USD</option></SelectField>
          <SelectField field="kind" fields={fields} value={kind} onChange={value => { setKind(value); setPeriodID('') }} error={feedback.errors.kind} single={single}>
            {Object.entries(kinds).map(([id, label]) => <option key={id} value={id}>{label}</option>)}
          </SelectField>
        </div>
        {kind !== 'cycle' && <div className="form-field"><label htmlFor="planning-date">Fecha de referencia del control</label>
          <input id="planning-date" name="reference_date" autoComplete="off" type="date" value={date} onChange={e => { setDate(e.target.value); setPeriodID(''); feedback.clear() }}
            aria-invalid={!!feedback.errors.reference_date} aria-describedby={feedback.errors.reference_date ? 'planning-date-error' : undefined} />
          <FieldError id="planning-date" message={feedback.errors.reference_date} single={single} />
        </div>}
        <div className="form-field"><label htmlFor="planning-saved">Control guardado</label>
          <select id="planning-saved" name="period_id" autoComplete="off" value={periodID} onChange={e => setPeriodID(e.target.value)}>
            <option value="">Usar calendario actual</option>
            {planning.periods.filter(p => p.cycle_id === selectedCycle && p.currency === currency && p.kind === kind).map(p =>
              <option key={p.id} value={p.id}>{kinds[p.kind]} · {p.start_date} a {p.end_date || planning.cycles.find(c => c.id === p.cycle_id)?.end_date || 'próxima apertura'}</option>)}
          </select>
        </div>
      </fieldset>
      {queryError && <div role="alert" className="message error">{queryError}<button type="button" disabled={busy} onClick={() => setReload(v => v + 1)}>Reintentar control</button></div>}
      {!queryError && !report && <p role="status">Consultando control…</p>}
      {report && <>
        <p className="wallet-totals">Gasto total del ciclo, contado una vez: <strong>{formatMoney(report.cycle_total_minor, report.currency)}</strong></p>
        <div className="table-scroll"><table aria-label="Consumo del control">
          <caption>{kinds[report.kind]} · {report.start_date} a {report.end_date || 'próxima apertura'} · {report.currency}</caption>
          <thead><tr><th scope="col">Categoría</th><th scope="col">Límite</th><th scope="col">Consumido</th><th scope="col">Restante</th></tr></thead>
          <tbody>{report.rows.map(row => <tr key={row.category_id || 'uncategorized'}>
            <th scope="row">{row.name}{row.archived && <small>Archivada</small>}</th>
            <td>{row.limit_minor === null ? 'Sin límite' : formatMoney(row.limit_minor, report.currency)}</td>
            <td>{formatMoney(row.consumed_minor, report.currency)}</td>
            <td>{row.remaining_minor === null ? '—' : <>{formatMoney(row.remaining_minor, report.currency)}{BigInt(row.remaining_minor) < 0n && <small className="field-error">Límite excedido; no bloquea el gasto</small>}</>}</td>
          </tr>)}</tbody>
        </table></div>
      </>}
      <p className="field-help">Cada control mide los mismos gastos desde otra perspectiva. No sumes los consumos de ciclo, semana y fin de semana.</p>
      <details open={limitOpen} onToggle={e => setLimitOpen(e.currentTarget.open)}>
        <summary>Configurar límite del control</summary>
        <form onSubmit={saveBudget} noValidate>
          <fieldset disabled={disabled}><legend className="sr-only">Límite explícito del control</legend>
            <SelectField field="category_id" fields={fields} value={categoryID} onChange={value => { setCategoryID(value); feedback.clear() }} error={feedback.errors.category_id} single={single}>
              <option value="">Seleccionar categoría</option>{categories.filter(c => c.kind === 'expense' && !c.archived).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
            </SelectField>
            <div className="form-field"><label htmlFor="planning-amount">Límite del control ({currency})</label>
              <input id="planning-amount" name="amount_minor" inputMode="decimal" autoComplete="off" placeholder="Ej. 100.00…" value={amount}
                onChange={e => { setAmount(e.target.value); feedback.updateError('amount_minor') }} aria-invalid={!!feedback.errors.amount_minor}
                aria-describedby={feedback.errors.amount_minor ? 'planning-amount-error' : undefined} />
              <FieldError id="planning-amount" message={feedback.errors.amount_minor} single={single} />
            </div>
            <p className="field-help">Solo para este ciclo e intervalo; no se repite. Guardar conserva versiones anteriores.</p>
            <button type="submit" disabled={!report}>Guardar límite del control</button>
          </fieldset>
        </form>
      </details>
      {report && report.rows.some(r => r.versions.length) && <details><summary>Historial de límites del control</summary>
        {report.rows.filter(r => r.versions.length).map(r => <div key={r.category_id}><h3>{r.name}</h3><ol>{r.versions.map(v => <li key={v.id}>{formatMoney(v.amount_minor, report.currency)} <small>Registrado: {v.created_at}</small></li>)}</ol></div>)}
      </details>}
    </>}
    <details open={calendarOpen} onToggle={e => setCalendarOpen(e.currentTarget.open)}>
      <summary>Configurar calendario de controles</summary>
      <form onSubmit={e => { e.preventDefault(); void send({ key: crypto.randomUUID(), path: '/planning/calendar', body: calendarDraft, title: 'Calendario guardado.' }) }}>
        <fieldset disabled={disabled}><legend className="sr-only">Calendario semanal</legend>
          {([['week_start', 'Inicio de semana'], ['weekend_start', 'Inicio del fin de semana'], ['weekend_end', 'Fin del fin de semana']] as const).map(([field, label]) =>
            <div className="form-field" key={field}><label htmlFor={`planning-${field}`}>{label}</label>
              <select id={`planning-${field}`} name={field} autoComplete="off" value={calendarDraft[field]} onChange={e => setCalendarDraft(c => ({ ...c, [field]: Number(e.target.value) }))}>
                {days.map((label, i) => <option key={i} value={i}>{label}</option>)}
              </select>
            </div>)}
          <p className="field-help">Días inclusivos. Los intervalos guardados conservan su calendario; el nuevo calendario solo se aplica al preparar otros controles.</p>
          <button type="submit">Guardar calendario de controles</button>
        </fieldset>
      </form>
    </details>
    <RequestError id="planning-request-error" message={feedback.requestError} />
    {success && <p className="message success" role="status">{success}</p>}
    {attempt && <div className="message warning">Envío pendiente. Se conservan los datos; no inicies otra operación para sustituirlo.
      <button type="button" disabled={busy || (locked && !busy)} onClick={() => void send(attempt)}>Reintentar planificación pendiente</button>
    </div>}
    {readWarning && <div id="planning-read-warning" role="alert" tabIndex={-1} className="message warning">
      El cambio está guardado. No se pudo actualizar la consulta.
      <button type="button" disabled={busy} onClick={async () => { working(true); try { await updateRead() } finally { working(false) } }}>Actualizar ciclos y controles</button>
    </div>}
  </section>
}
