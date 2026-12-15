// Run from the project root with Node.js 22 or newer.
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import vm from 'node:vm'
const read = file => readFileSync('web/'+file, 'utf8')
const context = vm.createContext({
  document:{documentElement:{dataset:{}},addEventListener(){}},
  navigator:{languages:['de-CH']},
  localStorage:{getItem:()=>null}
})
const [translations,i18n]=vm.runInContext(read('translations.js')+'\n'+read('i18n.js')+'\n;[translations,i18n]',context)
assert.equal(i18n.locale,'de-CH')
assert.equal(context.document.documentElement.lang,'de')
for (const [tags,expected] of [
  [['es-MX'],'es'], [['zz','fr-CH'],'fr'], [['pt-BR'],'pt'], [['ar-EG'],'ar'], [['no-NO'],'nb'],
  [['zh-HK'],'zh-Hant'], [['zh-TW'],'zh-Hant'], [['zh-CN'],'zh-Hans'],
  [['zh-Hans-TW'],'zh-Hans'], [['bad_tag','xx'],'en'], [[], 'en'], [['en-GB','de'],'en']
]) assert.equal(i18n.resolve(tags),expected)
const markers = s => s.match(/\{\w+\}/g)?.sort() || []
const keys=Object.keys(translations.en).sort()
for(const [id,dict] of Object.entries(translations)){
  assert.equal(Intl.getCanonicalLocales(id)[0],id)
  assert.deepEqual(Object.keys(dict).sort(),keys)
  for(const key of keys){
    assert.ok(dict[key]?.trim()&&!/[\u0000-\u001f\ufffd]/.test(dict[key]),id+' '+key)
    assert.deepEqual(markers(dict[key]),markers(translations.en[key]),id+' '+key)
  }
}
for(const [,key] of read('index.html').matchAll(/data-(?:i18n|label|placeholder)="([^"]+)"/g)) assert.ok(keys.includes(key),key)
for(const [,key] of (read('app.js')+read('theme.js')).matchAll(/\b(?:t|empty)\('([\w-]+)'/g)) assert.ok(keys.includes(key),key)
console.log(Object.keys(translations).length+' locales, '+keys.length+' messages each. Locale resolution, coverage and placeholders OK.')
