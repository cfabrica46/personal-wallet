export type Settings = { timezone: string | null; today: string | null }
export type Account = { id: string; name: string; currency: string; kind: string; liquidity: string; balance_minor: string; archived: boolean }
export type FinancialEvent = { id: string; kind: string; effective_date: string; created_at: string; amount_minor: string; currency: string; category_id: string; category_name: string; cycle_id: string; cycle_name: string; counterparty_account_id: string; counterparty_name: string }
export type Cycle = { id: string; name: string; start_date: string; started_at: string; end_date: string }
export type Planning = {
  cycles: Cycle[]
  calendar: { id: string; week_start: number; weekend_start: number; weekend_end: number }
  periods: { id: string; cycle_id: string; currency: string; kind: string; start_date: string; end_date: string; calendar_id: string }[]
}
export type PeriodReport = { cycle_id: string; currency: string; kind: string; start_date: string; end_date: string; calendar_id: string; cycle_total_minor: string; rows: BudgetReport['rows'] }
export type Category = { id: string; name: string; kind: string; archived: boolean }
export type BudgetReport = { currency: string; month: string; rows: {
  category_id: string; name: string; archived: boolean; consumed_minor: string; limit_minor: string | null; remaining_minor: string | null
  versions: { id: string; amount_minor: string; created_at: string }[]
}[] }
export type Fund = { id: string; name: string; purpose: string; group: string; balance_minor: string; target_minor: string; milestone_minor: string }
export type Wallet = { currency: string; physical_minor: string; unassigned_minor: string; funds: Fund[]; history: { date: string; source: string; destination: string; kind: string; amount_minor: string }[] }
export type PlanInput = {
  kind: string; currency: string; description: string; amount_minor: string; date: string
  category_id: string; fund_id: string; account_id: string
}
export type Plan = PlanInput & {
  id: string; version_id: string; status: string; executed_minor: string; remaining_minor: string; cancelled_minor: string
  versions: (PlanInput & { id: string; action: string; created_at: string; cancelled: boolean })[]
  payments: { event_id: string; amount_minor: string; account_id: string; effective_date: string; created_at: string }[]
}
export type AccountInput = {
  name: string; currency: string; kind: string; liquidity: string
  opening: { amount_minor: string; effective_date: string }
}
export type LiquidityReport = {
  currency: string; today: string; calculated_at: string; horizon: string | null
  liquid_minor: string; reserved_physical_minor: string; protected_minor: string
  commitments_minor: string; covered_minor: string; uncovered_minor: string
  buffer_minor: string; buffer_version_id: string; available_minor: string
  accounts: { id: string; name: string; liquidity: string; balance_minor: string }[]
  funds: Fund[]
  commitments: { id: string; description: string; date: string; fund_id: string; remaining_minor: string; covered_minor: string; uncovered_minor: string; included: boolean; overdue: boolean }[]
  expected_incomes: { id: string; description: string; date: string; remaining_minor: string; overdue: boolean }[]
  buffer_versions: { id: string; amount_minor: string; created_at: string }[]
}

export class ApiError extends Error {
  constructor(message: string, public status: number, public code?: string, public field?: string) {
    super(message)
  }
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(`/api${path}`, options)
  const data = await response.json()
  if (!response.ok) {
    throw new ApiError(data.error?.message || 'No se pudo completar la operación.', response.status, data.error?.code, data.error?.field)
  }
  return data
}
