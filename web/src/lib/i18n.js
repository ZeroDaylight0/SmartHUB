// Interface language. Russian is the source text; other languages are looked up
// by it, and anything not translated yet stays in Russian.
// Switching the language reloads the page, so plain strings are enough here.
import en from './lang/en.js';

const KEY = 'sh.lang';
const dicts = { en };

export const lang = (() => {
  const saved = localStorage.getItem(KEY);
  return saved === 'ru' || saved in dicts ? saved : 'ru'; // Russian unless switched in the side panel
})();

export const locale = lang === 'ru' ? 'ru-RU' : 'en-GB';

const dict = dicts[lang] || null;

/** t('Найдено: {0}', n) -> the text in the current language with {0}, {1}… filled in. */
export function t(text, ...args) {
  let s = (dict && dict[text]) ?? text;
  if (args.length) s = s.replace(/\{(\d)\}/g, (m, i) => (args[+i] ?? m));
  return s;
}

export function setLang(l) {
  localStorage.setItem(KEY, l);
  location.reload();
}

document.documentElement.lang = lang;
