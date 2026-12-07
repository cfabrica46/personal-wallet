export type Settings = { timezone: string | null; today: string | null }
export type Account = { id: string; name: string; currency: string; kind: string; liquidity: string; balance_minor: string }
export type FinancialEvent = { id: string; kind: string; effective_date: string; created_at: string; amount_minor: string; currency: string }
export type AccountInput = {
  name: string; currency: string; kind: string; liquidity: string
  opening: { amount_minor: string; effective_date: string }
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
