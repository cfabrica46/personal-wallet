import { useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Category, type BudgetReport } from './api'
import { ErrorSummary, FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor, formatMoney } from './money.mjs'

type Attempt = { key: string; path: string; body: Record<string, string | boolean>; message: string }
const storageKey = 'wallet.pending-budget'
const fields = {
  name: { id: 'category-name', label: 'Nombre de categoría' },
  category_id: { id: 'budget-category', label: 'Categoría del presupuesto' },
  amount_minor: { id: 'budget-amount', label: 'Límite mensual' },
  month: { id: 'budget-month', label: 'Mes del presupuesto' },
  currency: { id: 'budget-currency', label: 'Moneda del presupuesto' },
}
function pending(): Attempt | null {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
}

export function BudgetPanel({ categories, today, revision, refresh, locked, onBusy }: {
  categories: Category[]; today: string; revision: number; refresh: () => Promise<void>; locked: boolean; onBusy: (busy: boolean) => void
}) {
  const [attempt, setAttempt] = useState(pending)
  const [month, setMonth] = useState(String(attempt?.body.month ?? today.slice(0, 7)))
  const [currency, setCurrency] = useState(String(attempt?.body.currency ?? 'PEN'))
  const [categoryID, setCategoryID] = useState(String(attempt?.body.category_id ?? ''))
  const [editing, setEditing] = useState(attempt?.path.startsWith('/categories/') ? attempt.path.split('/').at(-1)! : '')
  const [name, setName] = useState(String(attempt?.body.name ?? ''))
  const [amount, setAmount] = useState(() => {
    const units = attempt?.body.amount_minor
    if (!units) return ''
    const value = BigInt(String(units))
    return `${value / 100n}.${(value % 100n).toString().padStart(2, '0')}`
  })
  const [report, setReport] = useState<BudgetReport | null>(null)
  const [queryError, setQueryError] = useState('')
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState(false)
  const [readWarning, setReadWarning] = useState(false)
  const [success, setSuccess] = useState('')
  const [archiveConfirm, setArchiveConfirm] = useState(false)
  const [limitOpen, setLimitOpen] = useState(attempt?.path === '/budgets')
  const [categoryOpen, setCategoryOpen] = useState(!!attempt?.path.startsWith('/categories'))
  const feedback = useFeedback(fields, 'budget-errors', 'budget-request-error', busy)
  const single = Object.keys(feedback.errors).length === 1
  const disabled = locked || busy || !!attempt || readWarning
  const reportPath = `/budgets?currency=${encodeURIComponent(currency)}&month=${encodeURIComponent(month)}`
  useEffect(() => {
    let active = true
    setReport(null); setQueryError('')
    api<BudgetReport>(reportPath).then(value => { if (active) setReport(value) })
      .catch(() => { if (active) setQueryError('No se pudo consultar el presupuesto. Revisa el mes y reintenta la consulta.') })
    return () => { active = false }
  }, [reportPath, revision, reload])

  function working(value: boolean) { setBusy(value); onBusy(value) }
  function forget() { setAttempt(null); sessionStorage.removeItem(storageKey) }
  async function updateRead() {
    try {
      await refresh()
      setReport(await api<BudgetReport>(reportPath))
      setQueryError('')
      setReadWarning(false)
    } catch {
      setReadWarning(true)
      feedback.focus('budget-read-warning')
    }
  }
  async function send(active: Attempt) {
    feedback.clear(); setSuccess(''); working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(active))
      setAttempt(active)
      await api(active.path, { method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': active.key }, body: JSON.stringify(active.body) })
      forget()
      setSuccess(active.message)
      setAmount(''); setName(''); setEditing(''); setArchiveConfirm(false)
      await updateRead()
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) forget()
      const issue = error instanceof ApiError && active.path.startsWith('/categories') && error.field === 'category_id'
        ? new ApiError(error.message, error.status, error.code) : error
      feedback.failed(issue, 'No se pudo confirmar el envío. Conservamos los datos para reintentar el mismo envío.')
    } finally { working(false) }
  }
  function categorySubmit(event: FormEvent, archive = false) {
    event.preventDefault(); feedback.clear()
    if (!name.trim()) { feedback.invalid({ name: 'Escribe el nombre de la categoría.' }); return }
    void send({ key: crypto.randomUUID(), path: editing ? `/categories/${editing}` : '/categories',
      body: editing ? { name, archived: archive } : { name, kind: 'expense' },
      message: archive ? 'Categoría archivada.' : editing ? 'Categoría actualizada.' : 'Categoría creada.' })
  }
  function budgetSubmit(event: FormEvent) {
    event.preventDefault(); feedback.clear()
    const errors: Record<string, string> = {}
    let units = ''
    try { units = decimalToMinor(amount); if (units === '0') errors.amount_minor = 'El límite debe ser mayor que cero.' }
    catch (error) { errors.amount_minor = (error as Error).message }
    if (!categoryID) errors.category_id = 'Selecciona una categoría de gasto.'
    if (!/^[0-9]{4}-(0[1-9]|1[0-2])$/.test(month) || month.startsWith('0000')) errors.month = 'Selecciona un mes válido.'
    if (Object.keys(errors).length) { feedback.invalid(errors); return }
    void send({ key: crypto.randomUUID(), path: '/budgets',
      body: { category_id: categoryID, currency, month, amount_minor: units }, message: 'Límite mensual guardado.' })
  }
  return <section className="card wallet budgets" aria-labelledby="budgets-title" aria-busy={busy}>
    <h2 id="budgets-title">Presupuestos mensuales</h2>
    <p className="muted">Un límite controla el gasto, no reserva dinero. Cada mes se configura por separado.</p>
    <ErrorSummary id="budget-errors" errors={feedback.errors} fields={fields} />
    <fieldset disabled={disabled}>
      <legend className="sr-only">Periodo del presupuesto</legend>
      <div className="pair">
        <div className="form-field"><label htmlFor="budget-month">Mes del presupuesto</label>
          <input id="budget-month" name="month" autoComplete="off" type="month" value={month} onChange={e => { setMonth(e.target.value); feedback.clear() }}
            aria-invalid={!!feedback.errors.month} aria-describedby={feedback.errors.month ? 'budget-month-error' : undefined} />
          <FieldError id="budget-month" message={feedback.errors.month} single={single} />
        </div>
        <SelectField field="currency" fields={fields} value={currency} onChange={setCurrency} single={single}>
          <option>PEN</option><option>USD</option>
        </SelectField>
      </div>
    </fieldset>
    {queryError ? <div role="alert" className="message error">{queryError}<button className="secondary" disabled={busy} onClick={() => setReload(v => v + 1)}>Reintentar presupuesto</button></div> :
      !report ? <p role="status">Consultando presupuesto…</p> :
        <div className="table-scroll"><table aria-label="Consumo mensual por categoría">
          <caption>{report.month} · {report.currency}</caption>
          <thead><tr><th scope="col">Categoría</th><th scope="col">Límite</th><th scope="col">Consumido</th><th scope="col">Restante</th></tr></thead>
          <tbody>{report.rows.map(row => <tr key={row.category_id || 'uncategorized'}>
            <th scope="row">{row.name}{row.archived && <small>Archivada</small>}</th>
            <td>{row.limit_minor === null ? 'Sin presupuesto' : formatMoney(row.limit_minor, report.currency)}</td>
            <td>{formatMoney(row.consumed_minor, report.currency)}</td>
            <td>{row.remaining_minor === null ? '—' : <>{formatMoney(row.remaining_minor, report.currency)}
              {BigInt(row.remaining_minor) < 0n && <small className="field-error">Límite excedido; no bloquea el gasto</small>}</>}</td>
          </tr>)}</tbody>
        </table></div>}
    <RequestError id="budget-request-error" message={feedback.requestError} />
    {success && <p className="message success" role="status">{success}</p>}
    {attempt && <div className="message warning">
      Envío pendiente: {attempt.path === '/budgets' ? `${attempt.body.month} · ${attempt.body.currency} · ${formatMoney(String(attempt.body.amount_minor), String(attempt.body.currency))}` : String(attempt.body.name)}.
      Los datos están congelados hasta confirmar el resultado.
      <button type="button" disabled={busy || (locked && !busy)} onClick={() => void send(attempt)}>Reintentar presupuesto o categoría pendiente</button>
    </div>}
    {readWarning && <div id="budget-read-warning" className="message warning" role="alert" tabIndex={-1}>
      El cambio está guardado. No se pudo actualizar la consulta.
      <button type="button" disabled={busy} onClick={async () => { working(true); try { await updateRead() } finally { working(false) } }}>Actualizar categorías y presupuesto</button>
    </div>}
    <details open={limitOpen} onToggle={e => setLimitOpen(e.currentTarget.open)}>
      <summary>Configurar límite mensual</summary>
      <form onSubmit={budgetSubmit} noValidate>
        <fieldset disabled={disabled}><legend className="sr-only">Límite mensual</legend>
          <SelectField field="category_id" fields={fields} value={categoryID} onChange={value => { setCategoryID(value); feedback.clear() }}
            error={feedback.errors.category_id} single={single}>
            <option value="">Seleccionar categoría</option>
            {categories.filter(c => c.kind === 'expense' && !c.archived).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
          </SelectField>
          <div className="form-field"><label htmlFor="budget-amount">Límite mensual ({currency})</label>
            <input id="budget-amount" name="amount_minor" inputMode="decimal" autoComplete="off" placeholder="Ej. 300.00…" value={amount}
              onChange={e => { setAmount(e.target.value); feedback.updateError('amount_minor') }}
              aria-invalid={!!feedback.errors.amount_minor} aria-describedby={`budget-limit-help${feedback.errors.amount_minor ? ' budget-amount-error' : ''}`} />
            <p className="field-help" id="budget-limit-help">Guardar añade una versión para {month}. No cambia otros meses ni mueve dinero.</p>
            <FieldError id="budget-amount" message={feedback.errors.amount_minor} single={single} />
          </div>
          <button type="submit">Guardar límite mensual</button>
        </fieldset>
      </form>
    </details>
    <details open={categoryOpen} onToggle={e => setCategoryOpen(e.currentTarget.open)}>
      <summary>Gestionar categorías de gasto</summary>
      <form onSubmit={categorySubmit} noValidate>
        <fieldset disabled={disabled}><legend className="sr-only">Categoría de gasto</legend>
          <div className="form-field"><label htmlFor="editing-category">Editar categoría</label><select id="editing-category" name="editing_category" autoComplete="off" value={editing} onChange={e => {
            setEditing(e.target.value); setName(categories.find(c => c.id === e.target.value)?.name ?? ''); setArchiveConfirm(false); feedback.clear()
          }}><option value="">Nueva categoría</option>{categories.filter(c => c.kind === 'expense' && !c.archived).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
          <div className="form-field"><label htmlFor="category-name">Nombre de categoría</label>
            <input id="category-name" name="name" autoComplete="off" maxLength={100} placeholder="Ej. Comida demo…" value={name}
              onChange={e => { setName(e.target.value); feedback.updateError('name') }} aria-invalid={!!feedback.errors.name}
              aria-describedby={feedback.errors.name ? 'category-name-error' : undefined} />
            <FieldError id="category-name" message={feedback.errors.name} single={single} />
          </div>
          <button type="submit">{editing ? 'Guardar nombre de categoría' : 'Crear categoría'}</button>
          {editing && !archiveConfirm && <button type="button" className="secondary" onClick={() => setArchiveConfirm(true)}>Archivar categoría</button>}
          {editing && archiveConfirm && <div className="message warning" role="alert">
            ¿Archivar {name}? Se conservará el historial, pero no podrás usarla en nuevos gastos ni reactivarla en este tramo.
            <button type="button" onClick={e => categorySubmit(e, true)}>Confirmar archivo de categoría</button>
            <button type="button" className="secondary" onClick={() => setArchiveConfirm(false)}>Cancelar archivo</button>
          </div>}
          <p className="field-help">Archivar es definitivo en este tramo. Conserva gastos y límites; impide nuevos usos.</p>
        </fieldset>
      </form>
    </details>
    {report && report.rows.some(r => r.versions.length > 0) && <details>
      <summary>Historial de límites del mes</summary>
      {report.rows.filter(r => r.versions.length > 0).map(row => <div key={row.category_id}>
        <h3>{row.name}</h3><ol>{row.versions.map(v => <li key={v.id}>{formatMoney(v.amount_minor, report.currency)} <small>Registrado: {v.created_at}</small></li>)}</ol>
      </div>)}
    </details>}
  </section>
}
