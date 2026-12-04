import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import TokenWindowsEditor from '../TokenWindowsEditor.vue'
import { emptyWindow, validateTokenWindows, tokenWindowErrors, parseWeekdays, windowToAPI, windowToForm, type TokenWindowForm } from '@/utils/tokenPriceWindows'
import { tokenPricingIntervals } from '@/components/modelPlaza/plazaPricing'
const root = defineComponent({ components: { TokenWindowsEditor }, setup() { return { windows: ref<TokenWindowForm[]>([]) } }, template: '<TokenWindowsEditor :windows="windows" @update="windows = $event" />' })
describe('Shanghai token pricing', () => {
  it('starts empty and round trips four clock inputs, six prices, and explicit zero', async () => {
    const wrapper = mount(root, { global: { plugins: [createI18n({legacy:false,missingWarn:false,fallbackWarn:false})] } })
    expect(wrapper.find('[role=group]').exists()).toBe(false)
    await wrapper.get('button').trigger('click')
    const clocks = wrapper.findAll('input[inputmode="numeric"]'); expect(clocks).toHaveLength(4)
    for (const [i,v] of ['23','30','2','15'].entries()) { await clocks[i].setValue(v); await clocks[i].trigger('blur') }
    const weekdays = wrapper.get('label input[type=text]')
    await weekdays.setValue('1,5,5')
    expect(wrapper.get('[role=group]').attributes('aria-invalid')).toBe('true')
    expect(wrapper.text()).toContain('invalidWeekdays')
    await weekdays.setValue('7，1, 5')
    expect(wrapper.findAll('input[type="number"]')).toHaveLength(6)
    await wrapper.get('[data-price="input_price"]').setValue('0')
    expect(wrapper.vm.windows[0]).toMatchObject({ start:'23:30', end:'02:15', input_price:'0' })
    const card = {...emptyWindow(),input_price:2,output_price:4,time_windows:wrapper.vm.windows}
    expect(validateTokenWindows(card)).toBeNull()
    expect(wrapper.get('[role=group]').attributes('aria-invalid')).toBeUndefined()
    expect(windowToAPI(wrapper.vm.windows[0], v => v === null ? null : Number(v))).toMatchObject({weekdays:[1,5,7], input_price:0})
    expect(validateTokenWindows({...card,time_windows:[...card.time_windows,{...card.time_windows[0],start:'01:00',end:'06:00'}]})).toBe('overlappingWindows')
    expect(validateTokenWindows({...card, time_windows:[{...card.time_windows[0], start:'24:00'}]})).toBe('invalidWindow')
    expect(validateTokenWindows({...card,output_price:null})).toBe('fallbackRequired')
    await wrapper.get('[role=group] button').trigger('click'); expect(wrapper.vm.windows).toHaveLength(0)
  })
  it.each(['',' ','0','8','1,5,1','1,','1,,2','01','2.0','1 2','1;7','week','1e0','<b>1</b>'])('does not serialize an invalid weekday draft (%j) as daily', text => {
    expect(parseWeekdays(text)).toBeNull()
    expect(() => windowToAPI({...emptyWindow(), weekdayText:text}, Number)).toThrow('invalidWeekdays')
  })
  it('finds both owners of a minute, not disjoint weekdays or adjacent endpoints', () => {
    const w = {...emptyWindow(), start:'23:00', end:'02:00', input_price:0, weekdayText:'7'}
    const overlap = {...w, start:'01:59', end:'02:00', weekdayText:'7,1'}
    const monday = {...w, weekdayText:'1'}
    expect(tokenWindowErrors([w, monday])).toEqual([null, null])
    expect(tokenWindowErrors([w, {...w, start:'02:00', end:'03:00'}])).toEqual([null, null])
    expect(tokenWindowErrors([w, monday, overlap])).toEqual(Array(3).fill('overlappingWindows'))
    expect(tokenWindowErrors([w, {...w, weekdayText:'2', input_price:-1}])).toEqual([null, 'invalidPrice'])
  })
  it('keeps legacy daily schedules and explicit zero through form/API conversion', () => {
    const api = windowToAPI({...emptyWindow(), start:'12:00',end:'13:00',weekdayText:'1,5,7',input_price:0}, v => v == null ? null : Number(v))
    expect(windowToForm(api, v => v).weekdayText).toBe('1,5,7')
    expect(windowToForm({...api, weekdays:undefined}, v => v).weekdayText).toBe('1,2,3,4,5,6,7')
    expect(api).not.toHaveProperty('weekdayText')
    const label = tokenPricingIntervals({...api,billing_mode:'token_peak',time_windows:[api]}, 'Fallback', k => k.split('.').pop()!)[1].tier_label
    expect(label).toContain('monday / friday / sunday')
  })
  it('shows inherited and explicitly free window prices without applying another card or multiplier', () => {
    const card = {...emptyWindow(),billing_mode:'token_peak' as const,input_price:2,output_price:4,image_output_price:6,time_windows:[{...emptyWindow(),start:'22:00',end:'03:00',input_price:0,image_output_price:1}]}
    const rows=tokenPricingIntervals(card, 'Fallback', key => key)
    expect(rows[0]).toMatchObject({tier_label:'Fallback',input_price:2,image_output_price:6});expect(rows[1]).toMatchObject({tier_label:'22:00–03:00 (UTC+8)',input_price:0,output_price:4,image_output_price:1})
  })
})
