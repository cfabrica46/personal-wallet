// No Number/parseFloat for financial amounts, including display.
export function decimalToMinor(value) {
  if (!/^[0-9]+(?:\.[0-9]{1,2})?$/.test(value)) {
    throw new Error('Usa punto decimal, hasta dos decimales y sin separadores de miles. Ejemplo: 2500.00')
  }
  const [whole, fraction = ''] = value.split('.')
  const units = BigInt(whole) * 100n + BigInt(fraction.padEnd(2, '0'))
  if (units > 9223372036854775807n) throw new Error('El importe excede la representación admitida.')
  return units.toString()
}

export function formatMoney(units, currency) {
  const n = BigInt(units)
  const abs = n < 0n ? -n : n
  const whole = (abs / 100n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `${currency === 'PEN' ? 'S/' : 'US$'} ${n < 0n ? '-' : ''}${whole}.${(abs % 100n).toString().padStart(2, '0')}`
}
