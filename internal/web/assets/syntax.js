// @ts-check
// Realce de sintaxe do log. Unico arquivo que conhece o highlight.js, carregado como script
// em vendor/highlight.min.js.

// O log chega inteiro a cada segundo; o realce de cada texto e feito uma vez so
const cache = new Map();
const cacheLimit = 5000;

/**
 * Devolve o HTML com o realce de sintaxe do texto na linguagem indicada.
 * @param {string} code
 * @param {"sql" | "json"} language
 * @returns {string}
 */
export function highlight(code, language){
  const key = language + "\n" + code;
  let value = cache.get(key);
  if(value === undefined){
    if(cache.size >= cacheLimit) cache.clear();
    value = hljs.highlight(code, {language}).value;
    cache.set(key, value);
  }
  return value;
}
