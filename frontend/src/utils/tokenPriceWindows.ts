export const tokenFields = {
  input_price: 'inputPrice', output_price: 'outputPrice', cache_write_price: 'cacheWritePrice',
  cache_read_price: 'cacheReadPrice', image_input_price: 'imageInputPrice', image_output_price: 'imageTokenPrice'
} as const
export type TokenField = keyof typeof tokenFields
export const tokenFieldKeys = Object.keys(tokenFields) as TokenField[]
export type TokenPrices<T> = Record<TokenField, T>
export type TokenWindow<T = number | null> = { start: string; end: string; weekdays?: number[] } & TokenPrices<T>

export function mapTokenPrices<T, U>(values: TokenPrices<T>, convert: (value: T) => U): TokenPrices<U> {
  return Object.fromEntries(tokenFieldKeys.map(key => [key, convert(values[key])])) as TokenPrices<U>
}
const emptyPrices: TokenPrices<null> = { input_price: null, output_price: null, cache_read_price: null, cache_write_price: null, image_input_price: null, image_output_price: null }
// Keep the editable text (including invalid/partially typed values) out of the API model.
type FormPrice = number | string | null
export type TokenWindowForm = Omit<TokenWindow<FormPrice>, 'weekdays'> & { weekdayText: string }
const daily = [1, 2, 3, 4, 5, 6, 7]
export const emptyWindow = (): TokenWindowForm => ({ start: '', end: '', weekdayText: '', ...emptyPrices })

export function parseWeekdays(text: string): number[] | null {
  if (text.length > 64) return null
  const tokens = text.split(/[,，]/).map(s => s.trim())
  if (tokens.length > 7 || !tokens.every(s => /^[1-7]$/.test(s)) || new Set(tokens).size !== tokens.length) return null
  return tokens.map(Number).sort((a, b) => a - b)
}

export function windowToForm(w: TokenWindow, convert: (price: number | null) => FormPrice): TokenWindowForm {
  return { start: w.start, end: w.end, weekdayText: (w.weekdays === undefined ? daily : w.weekdays).join(','), ...mapTokenPrices(w, convert) }
}

export function windowToAPI(w: TokenWindowForm, convert: (price: FormPrice) => number | null): TokenWindow {
  const weekdays = parseWeekdays(w.weekdayText)
  // Never convert a bad draft to an omitted (= daily) schedule, even if a future caller skips validation.
  if (!weekdays) throw new Error('invalidWeekdays')
  return { start: w.start, end: w.end, weekdays, ...mapTokenPrices(w, convert) }
}

const weekdayKeys = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']
export function windowLabel(w: Pick<TokenWindow, 'start' | 'end' | 'weekdays'>, t: (key: string) => string): string {
  const clock = `${w.start}–${w.end} (UTC+8)`
  if (!w.weekdays || w.weekdays.length === 7) return clock
  return `${clock} · ${[...w.weekdays].sort((a, b) => a - b).map(d => t(`admin.accounts.dayOfWeek.${weekdayKeys[d - 1]}`)).join(' / ')}`
}

const set = (value: unknown) => value != null && value !== ''
const minute = (s: string) => /^(?:[01]\d|2[0-3]):[0-5]\d$/.test(s) ? Number(s.slice(0, 2)) * 60 + Number(s.slice(3)) : -1

// Shanghai civil weekday AND minute. An overnight clock range never grants
// a rate on an unselected day. Record owners so both conflicting rows are marked.
export function tokenWindowErrors(windows: TokenWindowForm[]): (string | null)[] {
  if (!windows.length) return []
  const owner = new Int32Array(7 * 1440)
  const errors = windows.map((): string | null => null)
  for (const [i, w] of windows.entries()) {
    const a = minute(w.start), b = minute(w.end)
    const days = parseWeekdays(w.weekdayText)
    if (a < 0 || b < 0 || a === b) { errors[i] = 'invalidWindow'; continue }
    if (!days) { errors[i] = 'invalidWeekdays'; continue }
    const prices = tokenFieldKeys.map(k => w[k]).filter(set)
    if (!prices.length) errors[i] = 'windowPriceRequired'
    else if (prices.some(v => !Number.isFinite(Number(v)) || Number(v) < 0 || Number(v) > 1e9)) errors[i] = 'invalidPrice'
    for (const day of days) {
      const offset = (day - 1) * 1440
      for (let m = a; m !== b; m = (m + 1) % 1440) {
        const previous = owner[offset + m]
        if (previous) errors[i] = errors[previous - 1] = 'overlappingWindows'
        else owner[offset + m] = i + 1
      }
    }
  }
  return errors
}

export function validateTokenWindows(card: TokenPrices<FormPrice> & { time_windows?: TokenWindowForm[] }): string | null {
  if (!set(card.input_price) || !set(card.output_price)) return 'fallbackRequired'
  return tokenWindowErrors(card.time_windows || []).find(Boolean) ?? null
}
