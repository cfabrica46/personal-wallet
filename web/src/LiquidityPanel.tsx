import { useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type LiquidityReport } from './api'
import { FieldError, RequestError, SelectField, useFeedback } from './forms'
import { decimalToMinor, formatMoney } from './money.mjs'

type Attempt = { key: string; body: { currency: string; amount_minor: string; version_id: string } }
const storageKey = 'wallet.pending-liquidity-buffer'
const fields = {
  currency: { id: 'liquidity-currency', label: 'Moneda de liquidez' },
  amount_minor: { id: 'liquidity-buffer', label: 'Nuevo buffer' },
}
function pending(): Attempt | null {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { return null }
}
function decimal(value: string) {
  const n = BigInt(value)
  return `${n / 100n}.${(n % 100n).toString().padStart(2, '0')}`
}
const timestamp = new Intl.DateTimeFormat('es-PE', { dateStyle: 'medium', timeStyle: 'medium', timeZone: 'UTC' })

export function LiquidityPanel({ revision, locked, onBusy }: {
  revision: number; locked: boolean; onBusy: (busy: boolean) => void
}) {
  const [attempt, setAttempt] = useState(pending)
  const [currency, setCurrency] = useState(attempt?.body.currency || 'PEN')
  const [amount, setAmount] = useState(attempt ? decimal(attempt.body.amount_minor) : '')
  const [report, setReport] = useState<LiquidityReport | null>(null)
  const [queryError, setQueryError] = useState('')
  const [readWarning, setReadWarning] = useState(false)
  const [success, setSuccess] = useState('')
  const [busy, setBusy] = useState(false)
  const [reload, setReload] = useState(0)
  const feedback = useFeedback(fields, 'liquidity-errors', 'liquidity-request-error', busy)
  const path = `/liquidity?${new URLSearchParams({ currency })}`
  useEffect(() => {
    const controller = new AbortController()
    setReport(null); setQueryError('')
    api<LiquidityReport>(path, { signal: controller.signal }).then(value => {
      if (!controller.signal.aborted) setReport(value)
    }).catch(error => {
      if (!controller.signal.aborted) setQueryError(error instanceof ApiError ? error.message : 'No se pudo consultar la liquidez. Reintenta la consulta.')
    })
    return () => controller.abort()
  }, [path, revision, reload])
  useEffect(() => {
    if (!amount && !attempt) return
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = '' }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [amount, attempt])
  function working(value: boolean) { setBusy(value); onBusy(value) }
  async function readAfterWrite() {
    try {
      const value = await api<LiquidityReport>(path)
      setReport(value); setReadWarning(false); setQueryError('')
    } catch {
      setReport(null); setReadWarning(true); feedback.focus('liquidity-read-warning')
    }
  }
  async function send(value: Attempt) {
    feedback.clear(); setSuccess(''); working(true)
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(value)); setAttempt(value)
      await api<{ id: string }>('/liquidity/buffer', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': value.key }, body: JSON.stringify(value.body),
      })
      sessionStorage.removeItem(storageKey); setAttempt(null); setAmount('')
      setSuccess('Buffer guardado. No se movió dinero.')
      await readAfterWrite()
    } catch (error) {
      if (error instanceof ApiError && [400, 404, 409, 422].includes(error.status)) {
        sessionStorage.removeItem(storageKey); setAttempt(null)
      }
      feedback.failed(error, 'No se pudo confirmar el envío. Conservamos los datos y la key para reintentar sin duplicarlo.')
    } finally { working(false) }
  }
  function save(event: FormEvent) {
    event.preventDefault(); feedback.clear()
    let units: string
    try { units = decimalToMinor(amount) }
    catch (error) { feedback.invalid({ amount_minor: (error as Error).message }); return }
    if (!report) { feedback.failed(new Error(), 'Actualiza la liquidez antes de guardar el buffer.'); return }
    void send({ key: crypto.randomUUID(), body: { currency, amount_minor: units, version_id: report.buffer_version_id } })
  }
  const money = (value: string) => formatMoney(value, report?.currency || currency)
  const disabled = locked || busy || !!attempt || readWarning
  return <section className="card wallet liquidity" aria-labelledby="liquidity-title" aria-busy={busy}>
    <h2 id="liquidity-title">Liquidez y capacidad de gasto</h2>
    <p className="muted">Estimación conservadora: protege todos tus fondos, incluido Sobrante. No garantiza un pago ni cambia tus saldos.</p>
    <fieldset disabled={disabled}>
      <legend className="sr-only">Consulta de liquidez</legend>
      <SelectField field="currency" fields={fields} value={currency} single onChange={value => {
        if (amount && !window.confirm('Hay un buffer sin guardar. ¿Descartar el borrador y cambiar de moneda?')) return
        setCurrency(value); setAmount(''); setSuccess(''); feedback.clear()
      }}><option>PEN</option><option>USD</option></SelectField>
    </fieldset>
    <button type="button" className="secondary" disabled={locked || busy} onClick={() => {
      if (readWarning) { working(true); void readAfterWrite().finally(() => working(false)) }
      else setReload(v => v + 1)
    }}>{readWarning ? 'Reintentar consulta de liquidez' : 'Actualizar liquidez'}</button>
    {readWarning && <div id="liquidity-read-warning" className="message warning" role="alert" tabIndex={-1}>El buffer fue guardado, pero falló la consulta. Reintenta solo la consulta; no vuelvas a guardarlo.</div>}
    {queryError && <div className="message error" role="alert">{queryError}</div>}
    {!report && !queryError && !readWarning && <p role="status">Consultando liquidez…</p>}
    {report && <>
      <p>Calculado: <time dateTime={report.calculated_at}>{timestamp.format(new Date(report.calculated_at))} UTC</time>. Día financiero: {report.today}.</p>
      <p>{report.horizon ? <>Horizonte hasta <strong>{report.horizon}</strong>, inclusive.</> : 'Sin próximo ingreso esperado: se incluyen todos los compromisos abiertos.'} Los vencidos están incluidos; los ingresos esperados no se suman al saldo.</p>
      <dl className="liquidity-breakdown" aria-label="Desglose de liquidez">
        <div><dt>Dinero en cuentas líquidas</dt><dd>{money(report.liquid_minor)}</dd></div>
        <div><dt>Menos fondos protegidos</dt><dd>{money(report.protected_minor)}</dd></div>
        <div><dt>Compromisos incluidos</dt><dd>{money(report.commitments_minor)}</dd></div>
        <div><dt>Cobertura de sus fondos, contada una vez</dt><dd>{money(report.covered_minor)}</dd></div>
        <div><dt>Menos obligaciones sin cobertura</dt><dd>{money(report.uncovered_minor)}</dd></div>
        <div><dt>Menos buffer</dt><dd>{money(report.buffer_minor)}</dd></div>
        <div className="liquidity-result"><dt>{BigInt(report.available_minor) < 0n ? 'Déficit estimado' : 'Disponible estimado'}</dt><dd>{money(report.available_minor)}</dd></div>
      </dl>
      <p className="field-help">Disponible = líquido − fondos protegidos − obligaciones sin cobertura − buffer.</p>
      <p className="message warning">Cuentas físicas reservadas excluidas: {money(report.reserved_physical_minor)}. No sabemos en qué banco está cada fondo; protegerlos completos puede subestimar tu capacidad. Cobertura de propósito no significa solvencia física.</p>
      <div className="table-scroll" role="region" aria-label="Cobertura de compromisos" tabIndex={0}>
        <table><caption>Compromisos abiertos, por vencimiento y orden de creación</caption>
          <thead><tr><th scope="col">Compromiso</th><th scope="col">Pendiente</th><th scope="col">Cubierto</th><th scope="col">Sin cobertura</th></tr></thead>
          <tbody>{report.commitments.map(c => <tr key={c.id}>
            <th scope="row">{c.description}<small>{c.date}{c.overdue && ' · Vencido'}{!c.included && ' · Fuera del horizonte'}</small>
              <small>{c.fund_id ? report.funds.find(f => f.id === c.fund_id)?.name : 'Sin fondo previsto'}</small></th>
            <td>{money(c.remaining_minor)}</td><td>{c.included ? money(c.covered_minor) : 'No incluido'}</td><td>{c.included ? money(c.uncovered_minor) : 'No incluido'}</td>
          </tr>)}</tbody>
        </table>
      </div>
      {report.commitments.length === 0 && <p>No hay compromisos abiertos en esta moneda.</p>}
      <details><summary>Dinero registrado y restricciones</summary>
        <ul aria-label="Cuentas en liquidez">{report.accounts.map(a => <li key={a.id}>{a.name}: {money(a.balance_minor)} · {a.liquidity === 'liquid' ? 'Líquida' : 'Reservada, excluida'}</li>)}</ul>
        <ul aria-label="Fondos protegidos">{report.funds.map(f => <li key={f.id}>{f.name}: {money(f.balance_minor)}</li>)}</ul>
      </details>
      <details><summary>Ingresos esperados del horizonte</summary>
        {report.expected_incomes.length === 0 ? <p>No hay ingresos esperados abiertos.</p> :
          <ul aria-label="Esperados de liquidez">{report.expected_incomes.map(e => <li key={e.id}>
            {e.description}: {money(e.remaining_minor)} · {e.date}{e.overdue && <strong> · Atrasado: no fija horizonte</strong>}
          </li>)}</ul>}
      </details>
    </>}
    <form onSubmit={save} noValidate>
      <h3>Configurar buffer</h3>
      <p id="liquidity-buffer-help" className="field-help">Margen adicional por moneda; no reserva dinero. Para quitarlo, guarda 0. El valor actual aparece en el desglose.</p>
      <fieldset disabled={disabled || !report}>
        <legend className="sr-only">Nuevo buffer de liquidez</legend>
        <div className="form-field"><label htmlFor="liquidity-buffer">Nuevo buffer ({currency})</label>
          <input id="liquidity-buffer" name="amount_minor" inputMode="decimal" autoComplete="off" placeholder="Ej. 50.00…" value={amount}
            onChange={e => { setAmount(e.target.value); feedback.updateError('amount_minor') }}
            aria-invalid={!!feedback.errors.amount_minor} aria-describedby={`liquidity-buffer-help${feedback.errors.amount_minor ? ' liquidity-buffer-error' : ''}`} />
          <FieldError id="liquidity-buffer" message={feedback.errors.amount_minor} single />
        </div>
        <button type="submit">Guardar buffer</button>
      </fieldset>
      <RequestError id="liquidity-request-error" message={feedback.requestError} />
      {attempt && <button type="button" disabled={locked || busy} onClick={() => void send(attempt)}>Reintentar buffer pendiente</button>}
      {success && <p role="status" className="message success">{success}</p>}
    </form>
    {report && <details><summary>Historial del buffer</summary>
      {report.buffer_versions.length === 0 ? <p>Sin configuración guardada; buffer inicial cero.</p> :
        <ul aria-label="Versiones del buffer">{report.buffer_versions.map(v => <li key={v.id}>{money(v.amount_minor)} · <time dateTime={v.created_at}>{timestamp.format(new Date(v.created_at))} UTC</time></li>)}</ul>}
    </details>}
  </section>
}
